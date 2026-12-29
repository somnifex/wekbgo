package remotefile

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/utils"
)

type readAPI interface {
	ListObjectsV2(context.Context, *s3.ListObjectsV2Input, ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

type s3Reader struct {
	api            readAPI
	http           *http.Client
	bucket, prefix string
}

func newS3(c config) reader {
	h := datasource.NewConnectorHTTPClient(120 * time.Second)
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	cfg := aws.Config{Region: c.region, HTTPClient: h, Credentials: credentials.NewStaticCredentialsProvider(c.user, c.password, c.token)}
	api := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if c.endpoint != "" {
			o.BaseEndpoint = aws.String(c.endpoint)
			o.UsePathStyle = utils.S3UsePathStyle(c.endpoint, false)
		}
		if c.style == "path" || c.style == "virtual" {
			o.UsePathStyle = c.style == "path"
		}
	})
	return s3Reader{api, h, c.bucket, c.prefix}
}

func (r s3Reader) close() { r.http.CloseIdleConnections() }

func (r s3Reader) key(p string) string { return r.prefix + strings.TrimPrefix(p, "/") }

func (r s3Reader) stat(ctx context.Context, p string) (entry, error) {
	if strings.HasSuffix(p, "/") {
		_, _, err := r.list(ctx, p, "", 1)
		return entry{name: p, dir: true}, err
	}
	o, err := r.api.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &r.bucket, Key: aws.String(r.key(p))})
	if err != nil {
		return entry{}, errListing
	}
	return entry{p, false, aws.ToInt64(o.ContentLength), aws.ToTime(o.LastModified), aws.ToString(o.ETag)}, nil
}

func (r s3Reader) list(ctx context.Context, p, token string, n int) ([]entry, string, error) {
	if !strings.HasSuffix(p, "/") {
		return nil, "", datasource.ErrInvalidConfig
	}
	prefix := r.key(p)
	input := &s3.ListObjectsV2Input{Bucket: &r.bucket, Prefix: &prefix, Delimiter: aws.String("/"), MaxKeys: aws.Int32(int32(n))}
	if token != "" {
		input.ContinuationToken = &token
	}
	o, err := r.api.ListObjectsV2(ctx, input)
	if err != nil {
		return nil, "", errors.New("S3 listing failed: check endpoint, region, bucket and prefix permissions")
	}
	var items []entry
	for _, dir := range o.CommonPrefixes {
		k := aws.ToString(dir.Prefix)
		if !safeKey(k) || !strings.HasPrefix(k, prefix) || k == prefix || !strings.HasSuffix(k, "/") {
			return nil, "", errListing
		}
		items = append(items, entry{name: "/" + k[len(r.prefix):], dir: true})
	}
	for _, obj := range o.Contents {
		k := aws.ToString(obj.Key)
		if !safeKey(k) || !strings.HasPrefix(k, prefix) {
			return nil, "", errListing
		}
		if strings.HasSuffix(k, "/") {
			continue
		}
		items = append(items, entry{"/" + k[len(r.prefix):], false, aws.ToInt64(obj.Size), aws.ToTime(obj.LastModified), aws.ToString(obj.ETag)})
	}
	next := aws.ToString(o.NextContinuationToken)
	if aws.ToBool(o.IsTruncated) && next == "" {
		return nil, "", errListing
	}
	return items, next, nil
}

func (r s3Reader) download(ctx context.Context, e entry, limit int64) ([]byte, error) {
	in := &s3.GetObjectInput{Bucket: &r.bucket, Key: aws.String(r.key(e.name))}
	if e.tag != "" {
		in.IfMatch = &e.tag
	} else if !e.modified.IsZero() {
		in.IfUnmodifiedSince = &e.modified
	}
	o, err := r.api.GetObject(ctx, in)
	if err != nil {
		return nil, errTransfer
	}
	if e.tag != "" && o.ETag != nil && *o.ETag != e.tag {
		o.Body.Close()
		return nil, errTransfer
	}
	return readFile(o.Body, e.size, limit)
}
