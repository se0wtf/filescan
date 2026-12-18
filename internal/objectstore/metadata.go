package objectstore

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/se0wtf/filescan/internal/scanner"
)

func decodeMD5(value string) string {
	raw, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil || len(raw) != 16 {
		return ""
	}
	return hex.EncodeToString(raw)
}

// Preserve rclone's fractional Unix seconds without a float round trip.
func mtime(raw string) (time.Time, bool) {
	seconds, fraction, dot := strings.Cut(raw, ".")
	sec, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil || dot && fraction == "" || len(fraction) > 9 || strings.Trim(fraction, "0123456789") != "" {
		return time.Time{}, false
	}
	ns, _ := strconv.ParseInt(fraction+strings.Repeat("0", 9-len(fraction)), 10, 64)
	t := time.Unix(sec, ns).UTC()
	return t, t.Year() >= 1 && t.Year() <= 9999
}

func httpStatus(err error) int {
	var status interface{ HTTPStatusCode() int }
	if errors.As(err, &status) {
		return status.HTTPStatusCode()
	}
	return 0
}

// A provider contract must cover every single-part upload in the bucket.
// Otherwise even a quoted, 32-digit ETag is just a validator.
func inspect(ctx context.Context, api metadataAPI, bucket string, f *scanner.File, trustETag bool) error {
	o := f.Object
	if trustETag && len(o.ETag) == 34 && o.ETag[0] == '"' && o.ETag[33] == '"' {
		if raw, err := hex.DecodeString(o.ETag[1:33]); err == nil {
			f.MD5 = hex.EncodeToString(raw)
			o.Checksum = "provider_etag"
			return nil
		}
	}
	if o.ETag == "" {
		return nil
	}
	req := &s3.HeadObjectInput{Bucket: &bucket, Key: &o.Key, IfMatch: &o.ETag, ChecksumMode: types.ChecksumModeEnabled}
	h, err := api.HeadObject(ctx, req)
	if code := httpStatus(err); code == 400 || code == 501 {
		req.ChecksumMode = ""
		h, err = api.HeadObject(ctx, req)
	}
	if err != nil {
		return err
	}
	if aws.ToString(h.ETag) != o.ETag || h.ContentLength == nil || *h.ContentLength != int64(f.Size) {
		return errors.New("S3 object changed")
	}
	if t, ok := mtime(h.Metadata["mtime"]); ok {
		f.Modified = t
		o.RcloneTime = true
	}
	fromMeta := decodeMD5(h.Metadata["md5chksum"])
	if h.ChecksumType == types.ChecksumTypeFullObject {
		if full := decodeMD5(aws.ToString(h.ChecksumMD5)); full != "" {
			if fromMeta != "" && fromMeta != full {
				return errors.New("conflicting S3 metadata")
			}
			f.MD5 = full
			o.Checksum = "s3_full_object"
			return nil
		}
	}
	if fromMeta != "" {
		f.MD5 = fromMeta
		o.Checksum = "rclone"
	}
	return nil
}
