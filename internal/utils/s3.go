package utils

import (
	"net/url"
	"strings"
)

// S3UsePathStyle reports whether the S3 client should use path-style
// addressing. S3-compatible services default to path-style; AWS and Tencent
// COS use virtual-hosted style, since COS rejects path-style for buckets
// created from 2024-01-01 (#3134). force_path_style always wins.
func S3UsePathStyle(endpoint string, forcePathStyle bool) bool {
	if forcePathStyle {
		return true
	}
	if strings.Contains(endpoint, "amazonaws.com") {
		return false
	}
	if u, err := url.Parse(endpoint); err == nil && strings.HasSuffix(strings.ToLower(u.Hostname()), ".myqcloud.com") {
		return false
	}
	return true
}
