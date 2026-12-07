package diagnostics

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"unicode"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// KubeLogs reads logs with one user's credentials: a GET of the pod's log
// subresource with tailLines set, nothing else. cfg is the user's own
// configuration, and the caller wipes it when the request is done.
func KubeLogs(cfg *rest.Config) LogSource {
	return func(ctx context.Context, namespace, pod, container string, lines int) (io.ReadCloser, error) {
		cs, err := kubernetes.NewForConfig(cfg)
		if err != nil {
			return nil, err
		}
		n := int64(lines)
		return cs.CoreV1().Pods(namespace).GetLogs(pod, &corev1.PodLogOptions{Container: container, TailLines: &n}).Stream(ctx)
	}
}

// maxLine is the most of one log line that is kept.
const maxLine = 64 << 10

// tail is the end of a stream: the last lines lines, in at most maxBytes. It
// holds no more than maxBytes whatever the stream's length. byteCut says lines
// were dropped for the byte limit, lineCut that a line was shortened.
type tail struct {
	body    []byte
	byteCut bool
	lineCut bool
}

func readTail(r io.Reader, lines int, maxBytes int64) (tail, error) {
	br := bufio.NewReaderSize(r, 32<<10)
	var (
		kept [][]byte
		head int
		size int64
		out  tail
		cur  []byte
		skip bool
	)
	push := func(line []byte) {
		kept = append(kept, line)
		size += int64(len(line)) + 1
		for len(kept)-head > lines || size > maxBytes && len(kept)-head > 0 {
			if len(kept)-head <= lines {
				out.byteCut = true
			}
			size -= int64(len(kept[head])) + 1
			kept[head] = nil
			head++
		}
		if head > 1024 && head > len(kept)/2 {
			kept = append([][]byte(nil), kept[head:]...)
			head = 0
		}
	}
	var rerr error
	for {
		frag, isPrefix, err := br.ReadLine()
		if err != nil {
			if err != io.EOF {
				rerr = err
			}
			if len(cur) > 0 || skip {
				push(cur)
			}
			break
		}
		if !skip {
			cur = append(cur, frag...)
			if len(cur) > maxLine {
				cur, skip, out.lineCut = cur[:maxLine], true, true
			}
		}
		if !isPrefix {
			push(cur)
			cur, skip = nil, false
		}
	}
	var buf bytes.Buffer
	for _, l := range kept[head:] {
		buf.Write(l)
		buf.WriteByte('\n')
	}
	out.body = buf.Bytes()
	return out, rerr
}

// plain makes a sentence out of the cluster's error text: one line, no control
// characters, not long.
func plain(err error) string {
	var b []rune
	for _, r := range err.Error() {
		if unicode.IsControl(r) {
			r = ' '
		}
		b = append(b, r)
		if len(b) >= 300 {
			b = append(b, '…')
			break
		}
	}
	return string(b)
}

// logRefusal is the reason a log could not be read: the user's rights, or the
// cluster's own words.
func logRefusal(err error, ns string) string {
	if apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err) {
		return "your rights do not allow reading pods/log in namespace " + ns + " (verb get)"
	}
	return "the log could not be read: " + plain(err)
}
