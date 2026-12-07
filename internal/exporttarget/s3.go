package exporttarget

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// S3Options say where an S3-compatible bucket is and how to sign in to it.
type S3Options struct {
	Endpoint  string // https URL of the service
	Region    string // empty lets the service say
	Bucket    string
	Prefix    string // key prefix, with or without slashes at the ends
	AccessKey string
	SecretKey string
	MaxList   int    // most objects one listing reads (0: 10000)
	CAPEM     []byte // extra certificate authority to trust, besides the system's
}

// S3 keeps files as objects under a prefix.
type S3 struct {
	client         *minio.Client
	bucket, prefix string // prefix is empty or ends in "/"
	secrets        []string
	maxList        int
}

// DefaultMaxList is the most objects one listing reads before retention gives up.
const DefaultMaxList = 10000

const xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// NewS3 returns a target. It refuses an endpoint that is not https, and always
// checks the server's certificate against the system's authorities and CAPEM.
func NewS3(o S3Options) (*S3, error) {
	u, err := url.Parse(o.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("the S3 endpoint must be an https address with a host and no path, for example https://s3.eu-de.cloud-object-storage.appdomain.cloud")
	}
	switch {
	case o.Bucket == "":
		return nil, errors.New("the S3 bucket name is empty")
	case o.AccessKey == "" || o.SecretKey == "":
		return nil, errors.New("the S3 access key and secret key must both be set")
	}
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if len(o.CAPEM) > 0 && !pool.AppendCertsFromPEM(o.CAPEM) {
		return nil, errors.New("the S3 CA file holds no PEM certificate")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	client, err := minio.New(u.Host, &minio.Options{
		Creds:     credentials.NewStaticV4(o.AccessKey, o.SecretKey, ""),
		Secure:    true,
		Region:    o.Region,
		Transport: tr,
		// A scheduled job should ride out a short outage, but not spend minutes
		// retrying a certificate or credential that will never work.
		MaxRetries: 3,
	})
	if err != nil {
		return nil, fmt.Errorf("cannot set up the S3 client: %w", err)
	}
	prefix := strings.Trim(o.Prefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	maxList := o.MaxList
	if maxList <= 0 {
		maxList = DefaultMaxList
	}
	return &S3{client: client, bucket: o.Bucket, prefix: prefix, maxList: maxList, secrets: []string{o.SecretKey, o.AccessKey}}, nil
}

// scrub removes the credentials from an error, whatever the library put in it.
func (s *S3) scrub(op string, err error) error {
	msg := err.Error()
	if resp := minio.ToErrorResponse(err); resp.Code != "" {
		msg = resp.Code + ": " + resp.Message
	}
	for _, secret := range s.secrets {
		msg = strings.ReplaceAll(msg, secret, "***")
	}
	return fmt.Errorf("S3 %s in bucket %s failed: %s", op, s.bucket, msg)
}

// Put uploads the whole of data as one object. Up to about 16 MiB that is one
// PUT; a larger file goes as a multipart upload. Either way it is all or
// nothing: the object is visible only once the service has every byte, and an
// upload that fails part-way leaves no object.
func (s *S3) Put(ctx context.Context, name string, data io.Reader) error {
	if err := plainName(name); err != nil {
		return err
	}
	b, err := io.ReadAll(data)
	if err != nil {
		return fmt.Errorf("reading %s: %w", name, err)
	}
	_, err = s.client.PutObject(ctx, s.bucket, s.prefix+name, bytes.NewReader(b), int64(len(b)),
		minio.PutObjectOptions{ContentType: xlsxContentType})
	if err != nil {
		return s.scrub("upload", err)
	}
	return nil
}

// List names the objects directly under the prefix. It reads at most the
// limit; beyond that it returns ErrTooManyObjects, so retention deletes nothing
// from a bucket it cannot see whole.
func (s *S3) List(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var names []string
	for obj := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: s.prefix}) {
		if obj.Err != nil {
			return nil, s.scrub("listing", obj.Err)
		}
		if name := strings.TrimPrefix(obj.Key, s.prefix); name != "" && !strings.Contains(name, "/") {
			if len(names) == s.maxList {
				return nil, fmt.Errorf("more than %d objects under the prefix: %w", s.maxList, ErrTooManyObjects)
			}
			names = append(names, name)
		}
	}
	return names, nil
}

// Delete removes one object.
func (s *S3) Delete(ctx context.Context, name string) error {
	if err := plainName(name); err != nil {
		return err
	}
	if err := s.client.RemoveObject(ctx, s.bucket, s.prefix+name, minio.RemoveObjectOptions{}); err != nil {
		return s.scrub("delete", err)
	}
	return nil
}
