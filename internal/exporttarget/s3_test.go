package exporttarget_test

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/exporttarget"
	"github.com/neil1taylor/virtlens/internal/s3fake"
)

const (
	accessKey = "AKIDEXAMPLE0000"
	secretKey = "s3cr3t-HMAC-key-never-in-a-log"
)

func newS3(t *testing.T, srv *s3fake.Server, prefix string) *exporttarget.S3 {
	t.Helper()
	s, err := exporttarget.NewS3(exporttarget.S3Options{
		Endpoint: srv.URL, Region: "us-east-1", Bucket: "reports", Prefix: prefix,
		AccessKey: accessKey, SecretKey: secretKey, CAPEM: srv.CAPEM(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestS3PutStoresTheObjectUnderThePrefix(t *testing.T) {
	srv := s3fake.New(t, "reports", accessKey)
	s := newS3(t, srv, "virtlens/lab")
	if err := s.Put(context.Background(), "virtlens-lab-20261120-1405.xlsx", strings.NewReader("workbook bytes")); err != nil {
		t.Fatal(err)
	}
	got, ok := srv.Object("virtlens/lab/virtlens-lab-20261120-1405.xlsx")
	if !ok || string(got) != "workbook bytes" {
		t.Fatalf("%q %v; keys %v", got, ok, srv.Keys())
	}
}

func TestS3WithNoPrefixStoresAtTheRoot(t *testing.T) {
	srv := s3fake.New(t, "reports", accessKey)
	s := newS3(t, srv, "")
	if err := s.Put(context.Background(), "virtlens-lab-20261120-1405.xlsx", strings.NewReader("x")); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(srv.Keys(), []string{"virtlens-lab-20261120-1405.xlsx"}) {
		t.Fatalf("%v", srv.Keys())
	}
}

func TestS3ListsOnlyUnderThePrefixAndDeleteRemovesOne(t *testing.T) {
	srv := s3fake.New(t, "reports", accessKey)
	srv.Put("virtlens/a.xlsx", []byte("1"))
	srv.Put("virtlens/sub/b.xlsx", []byte("2"))
	srv.Put("virtlensX/c.xlsx", []byte("3"))
	srv.Put("other/d.xlsx", []byte("4"))
	s := newS3(t, srv, "virtlens")
	got, err := s.List(context.Background())
	if err != nil || !reflect.DeepEqual(got, []string{"a.xlsx"}) {
		t.Fatalf("%v %v: a deeper or sibling prefix was listed", got, err)
	}
	if err := s.Delete(context.Background(), "a.xlsx"); err != nil {
		t.Fatal(err)
	}
	if _, ok := srv.Object("virtlens/a.xlsx"); ok {
		t.Fatal("not deleted")
	}
	if len(srv.Keys()) != 3 {
		t.Fatalf("%v", srv.Keys())
	}
}

func TestTheSecretKeyIsNeverSentAndNeverInAnError(t *testing.T) {
	srv := s3fake.New(t, "reports", accessKey)
	s := newS3(t, srv, "p")
	ctx := context.Background()
	_ = s.Put(ctx, "virtlens-lab-20261120-1405.xlsx", strings.NewReader("x"))
	_, _ = s.List(ctx)
	_ = s.Delete(ctx, "virtlens-lab-20261120-1405.xlsx")
	for _, r := range srv.Requests() {
		if all := fmt.Sprint(r.Header, r.Path, r.Query, string(r.Body)); strings.Contains(all, secretKey) {
			t.Fatalf("the secret key was sent in the clear: %s %s", r.Method, r.Path)
		}
	}
	if len(srv.Requests()) == 0 {
		t.Fatal("nothing was sent")
	}
	srv.FailUploads()
	err := s.Put(ctx, "virtlens-lab-20261121-1405.xlsx", strings.NewReader("x"))
	if err == nil || strings.Contains(err.Error(), secretKey) || strings.Contains(err.Error(), accessKey) {
		t.Fatalf("want an error without credentials, got %v", err)
	}
}

func TestAWrongAccessKeyFailsWithAPlainMessage(t *testing.T) {
	srv := s3fake.New(t, "reports", "someone-else")
	s := newS3(t, srv, "")
	err := s.Put(context.Background(), "virtlens-lab-20261120-1405.xlsx", bytes.NewReader([]byte("x")))
	if err == nil || strings.Contains(err.Error(), secretKey) {
		t.Fatalf("%v", err)
	}
	if _, ok := srv.Object("virtlens-lab-20261120-1405.xlsx"); ok {
		t.Fatal("stored despite refusal")
	}
}

func TestTLSIsVerified(t *testing.T) {
	srv := s3fake.New(t, "reports", accessKey)
	s, err := exporttarget.NewS3(exporttarget.S3Options{
		Endpoint: srv.URL, Region: "us-east-1", Bucket: "reports", AccessKey: accessKey, SecretKey: secretKey,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(context.Background(), "virtlens-lab-20261120-1405.xlsx", strings.NewReader("x")); err == nil {
		t.Fatal("an endpoint with an untrusted certificate was accepted")
	}
	if len(srv.Keys()) != 0 {
		t.Fatalf("%v", srv.Keys())
	}
}

func TestPlainHTTPAndBadOptionsAreRefused(t *testing.T) {
	base := exporttarget.S3Options{Endpoint: "https://s3.example.com", Bucket: "b", AccessKey: "a", SecretKey: "s"}
	for name, mod := range map[string]func(*exporttarget.S3Options){
		"http":        func(o *exporttarget.S3Options) { o.Endpoint = "http://s3.example.com" },
		"no endpoint": func(o *exporttarget.S3Options) { o.Endpoint = "" },
		"no scheme":   func(o *exporttarget.S3Options) { o.Endpoint = "s3.example.com" },
		"no bucket":   func(o *exporttarget.S3Options) { o.Bucket = "" },
		"no key":      func(o *exporttarget.S3Options) { o.AccessKey = "" },
		"no secret":   func(o *exporttarget.S3Options) { o.SecretKey = "" },
		"bad ca":      func(o *exporttarget.S3Options) { o.CAPEM = []byte("not pem") },
	} {
		o := base
		mod(&o)
		if _, err := exporttarget.NewS3(o); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := exporttarget.NewS3(base); err != nil {
		t.Fatal(err)
	}
}

func TestPublishToS3KeepsTheNewestAndSkipsForeignObjects(t *testing.T) {
	srv := s3fake.New(t, "reports", accessKey)
	for _, k := range []string{"p/virtlens-lab-20261101-0100.xlsx", "p/virtlens-lab-20261102-0100.xlsx", "p/notes.xlsx", "q/virtlens-lab-20200101-0100.xlsx"} {
		srv.Put(k, []byte("old"))
	}
	s := newS3(t, srv, "p")
	deleted, err := exporttarget.Publish(context.Background(), s, "virtlens-lab-20261103-0100.xlsx", []byte("new"), 2)
	if err != nil || !reflect.DeepEqual(deleted, []string{"virtlens-lab-20261101-0100.xlsx"}) {
		t.Fatalf("%v %v", deleted, err)
	}
	want := []string{"p/notes.xlsx", "p/virtlens-lab-20261102-0100.xlsx", "p/virtlens-lab-20261103-0100.xlsx", "q/virtlens-lab-20200101-0100.xlsx"}
	if !reflect.DeepEqual(srv.Keys(), want) {
		t.Fatalf("%v", srv.Keys())
	}
}

func TestAFailedUploadDeletesNothing(t *testing.T) {
	srv := s3fake.New(t, "reports", accessKey)
	srv.Put("virtlens-lab-20261101-0100.xlsx", []byte("old"))
	srv.FailUploads()
	s := newS3(t, srv, "")
	if _, err := exporttarget.Publish(context.Background(), s, "virtlens-lab-20261102-0100.xlsx", []byte("new"), 1); err == nil {
		t.Fatal("expected failure")
	}
	if len(srv.Keys()) != 1 {
		t.Fatalf("%v", srv.Keys())
	}
}

func TestAnOverlongListingStoresTheNewFileDeletesNothingAndWarns(t *testing.T) {
	srv := s3fake.New(t, "reports", accessKey)
	for _, k := range []string{"virtlens-lab-20261101-0100.xlsx", "virtlens-lab-20261102-0100.xlsx", "virtlens-lab-20261103-0100.xlsx", "virtlens-lab-20261104-0100.xlsx"} {
		srv.Put(k, []byte("old"))
	}
	s, err := exporttarget.NewS3(exporttarget.S3Options{
		Endpoint: srv.URL, Region: "us-east-1", Bucket: "reports", AccessKey: accessKey, SecretKey: secretKey, CAPEM: srv.CAPEM(), MaxList: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	var warnings []string
	deleted, err := exporttarget.PublishWith(context.Background(), s, "virtlens-lab-20261105-0100.xlsx", []byte("new"), 1, func(m string) { warnings = append(warnings, m) })
	if err != nil || len(deleted) != 0 {
		t.Fatalf("%v %v", deleted, err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "3") {
		t.Fatalf("%v", warnings)
	}
	if _, ok := srv.Object("virtlens-lab-20261105-0100.xlsx"); !ok || len(srv.Keys()) != 5 {
		t.Fatalf("%v", srv.Keys())
	}
}
