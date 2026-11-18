// Package s3store implements single-object, conditional private S3 writes.
package s3store

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

type Store struct {
	client *s3.Client
	bucket string
}

func New(endpoint, region, bucket, access, secret string) *Store {
	cfg := aws.Config{Region: region, Credentials: credentials.NewStaticCredentialsProvider(access, secret, ""), HTTPClient: &http.Client{Timeout: 30 * time.Second}, RetryMaxAttempts: 1, RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired, ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired}
	c := s3.NewFromConfig(cfg, func(o *s3.Options) { o.BaseEndpoint = aws.String(endpoint); o.UsePathStyle = true })
	return &Store{c, bucket}
}
func (s *Store) PutCreate(ctx context.Context, key string, r io.Reader, size int64) error {
	_, e := s.client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), Body: r, ContentLength: aws.Int64(size), IfNoneMatch: aws.String("*"), ContentType: aws.String("application/octet-stream")})
	return e
}
func (s *Store) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	o, e := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if e != nil {
		return nil, e
	}
	return o.Body, nil
}
func (s *Store) Exists(ctx context.Context, key string) (bool, error) {
	_, e := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	var a smithy.APIError
	if errors.As(e, &a) && (a.ErrorCode() == "NotFound" || a.ErrorCode() == "NoSuchKey") {
		return false, nil
	}
	return e == nil, e
}
func (s *Store) Delete(ctx context.Context, key string) error {
	_, e := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	return e
}
