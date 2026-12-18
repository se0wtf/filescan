package objectstore_test

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/objectstore"
	"github.com/se0wtf/filescan/internal/scanner"
)

// Only the seeder gets a writable client. Audit requests at the service,
// including those sent on automatic retries and after any redirect.
func TestS3RequestAudit(t *testing.T) {
	ctx := t.Context()
	reader, writer := rand.Text(), rand.Text()
	t.Setenv("AUDIT_ID", reader)
	t.Setenv("AUDIT_SECRET", rand.Text())
	backend := gofakes3.New(s3mem.New()).Server()
	var seeded atomic.Bool
	var lists, heads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := writer
		if seeded.Load() {
			id = reader
			switch {
			case r.Method == "GET" && strings.TrimSuffix(r.URL.Path, "/") == "/backups" && r.URL.Query().Get("list-type") == "2" && r.URL.Query().Get("prefix") == "photos/":
				lists.Add(1)
			case r.Method == "HEAD" && r.URL.Path == "/backups/photos/trip.jpg":
				heads.Add(1)
			default:
				t.Error("forbidden request from FileScan")
				w.WriteHeader(403)
				return
			}
		}
		if !strings.Contains(r.Header.Get("Authorization"), "Credential="+id+"/") || r.Header.Get("Range") != "" {
			t.Error("wrong identity or range request")
			w.WriteHeader(403)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	defer server.Close()

	secret := rand.Text()
	seed := s3.New(s3.Options{BaseEndpoint: &server.URL, Region: "us-east-1", UsePathStyle: true,
		Credentials: aws.CredentialsProviderFunc(func(_ context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: writer, SecretAccessKey: secret}, nil
		})})
	bucket, key := "backups", "photos/trip.jpg"
	if _, err := seed.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &bucket}); err != nil {
		t.Fatal("bucket creation failed")
	}
	data := bytes.Repeat([]byte("photo"), 1<<20)
	last := []byte("end")
	sum := md5.Sum(append(data, last...))
	started, err := seed.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{Bucket: &bucket, Key: &key,
		Metadata: map[string]string{"md5chksum": base64.StdEncoding.EncodeToString(sum[:])}})
	if err != nil {
		t.Fatal("multipart setup failed")
	}
	var parts []types.CompletedPart
	for i, payload := range [][]byte{data, last} {
		number := int32(i + 1)
		part, err := seed.UploadPart(ctx, &s3.UploadPartInput{Bucket: &bucket, Key: &key, UploadId: started.UploadId, PartNumber: &number, Body: bytes.NewReader(payload)})
		if err != nil {
			t.Fatal("part upload failed")
		}
		parts = append(parts, types.CompletedPart{ETag: part.ETag, PartNumber: &number})
	}
	if _, err = seed.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{Bucket: &bucket, Key: &key, UploadId: started.UploadId, MultipartUpload: &types.CompletedMultipartUpload{Parts: parts}}); err != nil {
		t.Fatal("multipart completion failed")
	}
	seeded.Store(true)

	c := config.S3Connection{Endpoint: server.URL, Region: "us-east-1", AccessKeyEnv: "AUDIT_ID", SecretKeyEnv: "AUDIT_SECRET"}
	l := library.Library{Kind: "s3", S3: &library.S3Root{Endpoint: c.Endpoint, Bucket: bucket, Prefix: "photos/"}}
	var record scanner.Record
	totals, err := objectstore.Run(ctx, c, l, scanner.Scope{Mode: "metadata"}, &scanner.Progress{}, func(r scanner.Record) error { record = r; return nil })
	if err != nil || totals.Files != 1 || totals.Errors != 0 || totals.BytesRead != 0 || lists.Load() != 1 || heads.Load() != 1 {
		t.Fatalf("scan %v, totals %+v, lists %d, heads %d", err, totals, lists.Load(), heads.Load())
	}
	if record.Path != "trip.jpg" || record.File.MD5 != hex.EncodeToString(sum[:]) || record.File.BLAKE3 != "" {
		t.Fatal("unexpected object evidence")
	}
}
