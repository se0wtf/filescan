// Package objectstore indexes S3 metadata. Only these two S3 operations are
// available to the walker. Check the actual signed requests as well, including
// retries. Never follow a redirect to an object or another endpoint.
package objectstore

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go/logging"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
)

type metadataAPI interface {
	ListObjectsV2(context.Context, *s3.ListObjectsV2Input, ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
}

type transport struct {
	endpoint, bucket, prefix string
}

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) {
	u := r.URL
	bucket := "/" + t.bucket
	list := r.Method == "GET" && (u.Path == bucket || u.Path == bucket+"/") && u.Query().Get("list-type") == "2" && u.Query().Get("prefix") == t.prefix
	head := r.Method == "HEAD" && strings.HasPrefix(u.Path, bucket+"/"+t.prefix)
	if !list && !head || u.Scheme+"://"+u.Host != t.endpoint || r.Header.Get("Range") != "" {
		return nil, errors.New("only scoped S3 metadata requests permitted")
	}
	return http.DefaultTransport.RoundTrip(r)
}

func client(c config.S3Connection, root library.S3Root) (metadataAPI, error) {
	creds := aws.Credentials{
		AccessKeyID:     os.Getenv(c.AccessKeyEnv),
		SecretAccessKey: os.Getenv(c.SecretKeyEnv),
		SessionToken:    os.Getenv(c.SessionTokenEnv),
	}
	if !creds.HasKeys() || c.SessionTokenEnv != "" && creds.SessionToken == "" {
		return nil, ErrCredentials
	}
	httpClient := &http.Client{
		Timeout:       30 * time.Second,
		Transport:     transport{c.Endpoint, root.Bucket, root.Prefix},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return s3.New(s3.Options{
		BaseEndpoint: &c.Endpoint, Region: c.Region, UsePathStyle: true,
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) { return creds, nil }),
		HTTPClient:  httpClient, Logger: logging.Nop{}, RetryMaxAttempts: 3,
	}), nil
}
