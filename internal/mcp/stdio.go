package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
)

// Serve reads newline-delimited messages from in and writes one line per answer
// to out until in ends, then waits for the calls still running. Nothing but
// messages is written to out. The server runs for one person on one machine, so
// every read is made as the single user the API handler was built for; the
// credentials are in that handler, not in the messages.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	var (
		wmu      sync.Mutex
		mu       sync.Mutex
		cancels  = map[string]context.CancelFunc{}
		gone     = map[string]bool{}
		wg       sync.WaitGroup
		failedAt error
	)
	write := func(b []byte) {
		wmu.Lock()
		defer wmu.Unlock()
		if _, err := out.Write(append(b, '\n')); err != nil && failedAt == nil {
			failedAt = err
		}
	}
	c := caller{key: "stdio", header: http.Header{}, host: "127.0.0.1", remote: "127.0.0.1:0"}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64<<10), MaxMessageBytes)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var peek struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				RequestID json.RawMessage `json:"requestId"`
			} `json:"params"`
		}
		if json.Unmarshal(line, &peek) == nil && peek.Method == "notifications/cancelled" && len(peek.ID) == 0 {
			mu.Lock()
			if cancel, ok := cancels[string(peek.Params.RequestID)]; ok {
				gone[string(peek.Params.RequestID)] = true
				cancel()
			}
			mu.Unlock()
			continue
		}
		msg := append([]byte(nil), line...)
		id := string(peek.ID)
		callCtx, cancel := context.WithCancel(ctx)
		if id != "" {
			mu.Lock()
			cancels[id] = cancel
			mu.Unlock()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer cancel()
			r := s.handle(callCtx, msg, c, nil)
			mu.Lock()
			cancelled := gone[id]
			delete(cancels, id)
			delete(gone, id)
			mu.Unlock()
			if r.body != nil && !cancelled {
				write(r.body)
			}
		}()
	}
	if err := sc.Err(); err != nil {
		write(failure(nil, 0, errInvalidRequest, "A message is longer than 1 MiB, or could not be read. The connection is closed.", nil).body)
	}
	wg.Wait()
	return failedAt
}
