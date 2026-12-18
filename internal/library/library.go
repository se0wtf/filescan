package library

import (
	"fmt"
	"path"
	"strings"
)

type Library struct {
	S3         *S3Root  `json:"s3,omitempty"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Kind       string   `json:"type"`
	Root       Root     `json:"root"`
	Exclusions []string `json:"exclude,omitempty"`
}

func ValidatePatterns(patterns []string) error {
	for _, p := range patterns {
		_, err := path.Match(p, "")
		if p == "" || strings.HasPrefix(p, "/") || err != nil {
			return fmt.Errorf("invalid exclusion %q", p)
		}
	}
	return nil
}
