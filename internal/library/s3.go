package library

import (
	"errors"
	"net"
	"path"
	"regexp"
	"strings"
)

type S3Root struct {
	Connection string `json:"connection"`
	Bucket     string `json:"bucket"`
	Prefix     string `json:"prefix"`
	Endpoint   string `json:"-"`
}

var bucketName = regexp.MustCompile("^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$")

func (r *S3Root) Normalize() error {
	if !bucketName.MatchString(r.Bucket) || strings.Contains(r.Bucket, "..") || net.ParseIP(r.Bucket) != nil {
		return errors.New("invalid S3 bucket")
	}
	if r.Prefix != "" {
		p := strings.TrimSuffix(r.Prefix, "/")
		if p == "" || p == "." || p == ".." || strings.HasPrefix(p, "../") || path.IsAbs(p) || path.Clean(p) != p || len(p) >= 1024 || strings.ContainsAny(p, "\x00\r\n") {
			return errors.New("invalid S3 prefix")
		}
		r.Prefix = p + "/"
	}
	return nil
}
