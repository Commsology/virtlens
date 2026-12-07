// Package s3fake is a small S3-compatible server over TLS for tests. It keeps
// objects in memory and records every request so a test can check what was sent.
package s3fake

import (
	"crypto/x509"
	"encoding/pem"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
)

// Request is one request the server received, with its body.
type Request struct {
	Method, Path, Query string
	Header              http.Header
	Body                []byte
}

// Server is the fake. It answers only for its one bucket, in path style, and
// only to requests signed with the access key it was given.
type Server struct {
	*httptest.Server
	bucket, accessKey string

	mu       sync.Mutex
	objects  map[string][]byte
	requests []Request
	failPut  bool
}

// New starts a server for bucket that accepts requests signed with accessKey.
func New(t *testing.T, bucket, accessKey string) *Server {
	t.Helper()
	s := &Server{bucket: bucket, accessKey: accessKey, objects: map[string][]byte{}}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// CAPEM is the certificate a client must trust to talk to the server.
func (s *Server) CAPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
}

// CertPool trusts the server's certificate.
func (s *Server) CertPool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AppendCertsFromPEM(s.CAPEM())
	return p
}

// Put stores an object as if it had been uploaded.
func (s *Server) Put(key string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = data
}

// Object returns an object and whether it exists.
func (s *Server) Object(key string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.objects[key]
	return b, ok
}

// Keys lists the object keys, sorted.
func (s *Server) Keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var keys []string
	for k := range s.objects {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Requests returns everything received so far.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// FailUploads makes every upload answer 500.
func (s *Server) FailUploads() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failPut = true
}

func deny(w http.ResponseWriter, code int, c, msg string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(code)
	_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>`+c+`</Code><Message>`+msg+`</Message></Error>`)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.requests = append(s.requests, Request{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Clone(), body})
	failPut := s.failPut
	s.mu.Unlock()

	if !strings.Contains(r.Header.Get("Authorization"), "Credential="+s.accessKey+"/") {
		deny(w, http.StatusForbidden, "InvalidAccessKeyId", "unknown access key")
		return
	}
	bucketPath := "/" + s.bucket
	path := r.URL.Path
	if path == bucketPath+"/" {
		path = bucketPath
	}
	switch {
	case path == bucketPath && r.Method == http.MethodGet && r.URL.Query().Has("location"):
		w.Header().Set("Content-Type", "application/xml")
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><LocationConstraint xmlns="http://s3.amazonaws.com/doc/2006-03-01/">us-east-1</LocationConstraint>`)
	case path == bucketPath && r.Method == http.MethodGet:
		s.list(w, r.URL.Query().Get("prefix"))
	case strings.HasPrefix(r.URL.Path, bucketPath+"/") && r.Method == http.MethodPut:
		if failPut {
			deny(w, http.StatusInternalServerError, "InternalError", "upload failed")
			return
		}
		s.Put(strings.TrimPrefix(r.URL.Path, bucketPath+"/"), body)
		w.Header().Set("ETag", `"fake"`)
	case strings.HasPrefix(r.URL.Path, bucketPath+"/") && r.Method == http.MethodDelete:
		s.mu.Lock()
		delete(s.objects, strings.TrimPrefix(r.URL.Path, bucketPath+"/"))
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		deny(w, http.StatusNotFound, "NoSuchBucket", "no such bucket")
	}
}

func (s *Server) list(w http.ResponseWriter, prefix string) {
	type content struct {
		Key  string
		Size int
	}
	var out struct {
		XMLName     xml.Name `xml:"ListBucketResult"`
		Name        string
		Prefix      string
		KeyCount    int
		IsTruncated bool
		Contents    []content
	}
	out.Name, out.Prefix = s.bucket, prefix
	for _, k := range s.Keys() {
		if strings.HasPrefix(k, prefix) {
			b, _ := s.Object(k)
			out.Contents = append(out.Contents, content{k, len(b)})
		}
	}
	out.KeyCount = len(out.Contents)
	w.Header().Set("Content-Type", "application/xml")
	_, _ = io.WriteString(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(out)
}
