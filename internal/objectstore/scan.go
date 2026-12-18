package objectstore

import (
	"context"
	"errors"
	"net/url"
	"path"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

var (
	ErrCredentials = errors.New("S3 credentials unavailable")
	ErrListing     = errors.New("incomplete S3 listing")
)

// Run walks one listing page at a time. Only return success after an
// explicit final page, so publication can never mistake an interrupted
// listing for a mass deletion.
func Run(ctx context.Context, c config.S3Connection, l library.Library, scope scanner.Scope, progress *scanner.Progress, emit func(scanner.Record) error) (scanner.Summary, error) {
	var totals scanner.Summary
	root := *l.S3
	api, err := client(c, root)
	if err != nil {
		return totals, err
	}
	req := &s3.ListObjectsV2Input{Bucket: &root.Bucket, Prefix: &root.Prefix, EncodingType: types.EncodingTypeUrl}
	// Remember one exponentially spaced token to detect pagination cycles
	// without a set that grows with the number of pages.
	var checkpoint string
	for n := 1; ; n++ {
		page, err := api.ListObjectsV2(ctx, req)
		if err != nil || !validPage(page, root) {
			return totals, ErrListing
		}
		records, err := entries(page, l, scope)
		if err != nil {
			return totals, err
		}
		inspectPage(ctx, api, root.Bucket, c.SinglePartETagMD5, scope.Workers, records, progress)
		for _, record := range records {
			if err := ctx.Err(); err != nil {
				return totals, err
			}
			if record.File == nil {
				totals.Excluded++
			} else {
				if record.Error != "" {
					totals.Errors++
				}
				if record.File.MD5 != "" {
					totals.Checksums++
				}
				totals.Files++
				totals.Bytes += record.File.Size
			}
			if err = emit(record); err != nil {
				return totals, err
			}
		}
		if !*page.IsTruncated {
			return totals, nil
		}
		next := aws.ToString(page.NextContinuationToken)
		if next == "" || next == checkpoint || next == aws.ToString(req.ContinuationToken) {
			return totals, ErrListing
		}
		if n&(n-1) == 0 {
			checkpoint = next
		}
		req.ContinuationToken = page.NextContinuationToken
	}
}

func validPage(p *s3.ListObjectsV2Output, root library.S3Root) bool {
	if p.IsTruncated == nil || len(p.Contents) > 1000 || len(p.CommonPrefixes) != 0 || p.Name != nil && *p.Name != root.Bucket {
		return false
	}
	if p.KeyCount != nil && int(*p.KeyCount) != len(p.Contents) {
		return false
	}
	if !*p.IsTruncated && aws.ToString(p.NextContinuationToken) != "" {
		return false
	}
	if p.EncodingType != "" && p.EncodingType != types.EncodingTypeUrl {
		return false
	}
	if p.Prefix != nil {
		prefix := *p.Prefix
		if p.EncodingType == types.EncodingTypeUrl {
			decoded, err := url.QueryUnescape(prefix)
			if err != nil {
				return false
			}
			prefix = decoded
		}
		if prefix != root.Prefix {
			return false
		}
	}
	return true
}

func entries(page *s3.ListObjectsV2Output, l library.Library, scope scanner.Scope) ([]scanner.Record, error) {
	records := make([]scanner.Record, 0, len(page.Contents))
	for _, item := range page.Contents {
		key := aws.ToString(item.Key)
		if page.EncodingType == types.EncodingTypeUrl {
			decoded, err := url.QueryUnescape(key)
			if err != nil {
				return nil, ErrListing
			}
			key = decoded
		}
		if !strings.HasPrefix(key, l.S3.Prefix) || !utf8.ValidString(key) || strings.ContainsRune(key, 0) || item.Size == nil || *item.Size < 0 || item.LastModified == nil {
			return nil, ErrListing
		}
		if strings.HasSuffix(key, "/") && *item.Size == 0 {
			continue
		}
		rel := strings.TrimPrefix(key, l.S3.Prefix)
		// Reject keys the filesystem-style explorer cannot represent losslessly.
		if rel == "" || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel) || path.Clean(rel) != rel {
			return nil, ErrListing
		}
		if scope.Excluded(rel, l.Exclusions) {
			records = append(records, scanner.Record{Path: rel, Type: "excluded", Reason: "scope"})
			continue
		}
		obj := &scanner.Object{
			Key: key, ETag: aws.ToString(item.ETag), StorageClass: string(item.StorageClass),
			LastModified: item.LastModified.UTC(), Checksum: "unknown",
		}
		records = append(records, scanner.Record{Path: rel, Type: "entry", File: &scanner.File{
			Name: path.Base(rel), Extension: path.Ext(rel), Size: uint64(*item.Size), Modified: obj.LastModified, Object: obj,
		}})
	}
	return records, nil
}

// Workers only mutate their assigned entries. SQLite staging remains serial
// and no worker survives a page boundary or a cancelled scan.
func inspectPage(ctx context.Context, api metadataAPI, bucket string, trustETag bool, workers int, records []scanner.Record, progress *scanner.Progress) {
	var group sync.WaitGroup
	workers = min(max(1, workers), len(records))
	for start := range workers {
		group.Go(func() {
			for i := start; i < len(records) && ctx.Err() == nil; i += workers {
				r := &records[i]
				if r.File == nil {
					continue
				}
				if err := inspect(ctx, api, bucket, r.File, trustETag); err != nil {
					if ctx.Err() != nil {
						return
					}
					r.Error = "S3 metadata unavailable or inconsistent"
					r.Retryable = true
					r.Scope = "file"
					progress.Errors.Add(1)
				}
				progress.Files.Add(1)
			}
		})
	}
	group.Wait()
}
