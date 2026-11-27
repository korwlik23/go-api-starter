package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

var (
	generatedS3ObjectKeyPattern = regexp.MustCompile(`^[0-9a-f]{32}\.blob$`)
	s3BucketPattern             = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
)

type S3Config struct {
	Endpoint     string
	Region       string
	Bucket       string
	AccessKey    string
	SecretKey    string
	UsePathStyle bool
}

type S3Provider struct {
	client *s3.Client
	bucket string
	newKey func() (string, error)
}

func NewS3Provider(configuration S3Config) (*S3Provider, error) {
	configuration.Endpoint = strings.TrimSpace(configuration.Endpoint)
	configuration.Region = strings.TrimSpace(configuration.Region)
	configuration.Bucket = strings.TrimSpace(configuration.Bucket)
	configuration.AccessKey = strings.TrimSpace(configuration.AccessKey)
	if configuration.Region == "" || !s3BucketPattern.MatchString(configuration.Bucket) ||
		strings.Contains(configuration.Bucket, "..") || net.ParseIP(configuration.Bucket) != nil ||
		configuration.AccessKey == "" || strings.TrimSpace(configuration.SecretKey) == "" {
		return nil, ErrInvalidProvider
	}
	if configuration.Endpoint != "" && !validS3Endpoint(configuration.Endpoint) {
		return nil, ErrInvalidProvider
	}
	awsConfiguration := aws.Config{
		Region: configuration.Region,
		Credentials: credentials.NewStaticCredentialsProvider(
			configuration.AccessKey,
			configuration.SecretKey,
			"",
		),
	}
	client := s3.NewFromConfig(awsConfiguration, func(options *s3.Options) {
		options.UsePathStyle = configuration.UsePathStyle
		if configuration.Endpoint != "" {
			options.BaseEndpoint = aws.String(configuration.Endpoint)
		}
	})
	return &S3Provider{client: client, bucket: configuration.Bucket, newKey: randomObjectKey}, nil
}

func (provider *S3Provider) Put(ctx context.Context, request PutRequest) (ObjectInfo, error) {
	if err := ValidateContext(ctx); err != nil {
		return ObjectInfo{}, err
	}
	if err := ValidatePutRequest(request); err != nil {
		return ObjectInfo{}, err
	}
	if provider == nil || provider.client == nil || provider.bucket == "" || provider.newKey == nil {
		return ObjectInfo{}, ErrInvalidProvider
	}
	body, size, err := spoolS3Upload(ctx, request.Body, request.Size)
	if err != nil {
		return ObjectInfo{}, err
	}
	defer removeS3Upload(body)
	for attempt := 0; attempt < 3; attempt++ {
		key, err := provider.newKey()
		if err != nil {
			return ObjectInfo{}, errors.New("storage: could not generate object key")
		}
		if attempt > 0 {
			if _, err := body.Seek(0, io.SeekStart); err != nil {
				return ObjectInfo{}, errors.New("storage: could not rewind S3 upload")
			}
		}
		condition := "*"
		input := &s3.PutObjectInput{
			Bucket: aws.String(provider.bucket), Key: aws.String(key),
			Body: body, IfNoneMatch: &condition,
			ContentLength: aws.Int64(size),
		}
		_, putErr := provider.client.PutObject(ctx, input)
		if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ObjectInfo{}, ctx.Err()
		}
		if s3StatusCode(putErr) == http.StatusPreconditionFailed {
			continue
		}
		if putErr != nil {
			return ObjectInfo{}, fmt.Errorf("storage: S3 put failed: %w", putErr)
		}
		return ObjectInfo{Key: key, Size: size, ModTime: time.Now().UTC()}, nil
	}
	return ObjectInfo{}, ErrObjectExists
}

func (provider *S3Provider) Stat(ctx context.Context, key string) (ObjectInfo, error) {
	if err := ValidateContext(ctx); err != nil {
		return ObjectInfo{}, err
	}
	key, err := provider.validatedKey(key)
	if err != nil {
		return ObjectInfo{}, err
	}
	output, err := provider.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(provider.bucket), Key: aws.String(key),
	})
	if err != nil {
		if s3StatusCode(err) == 404 {
			return ObjectInfo{}, ErrObjectNotFound
		}
		return ObjectInfo{}, fmt.Errorf("storage: S3 stat failed: %w", err)
	}
	return s3ObjectInfo(key, output.ContentLength, output.LastModified), nil
}

func (provider *S3Provider) Open(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error) {
	if err := ValidateContext(ctx); err != nil {
		return nil, ObjectInfo{}, err
	}
	key, err := provider.validatedKey(key)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	output, err := provider.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(provider.bucket), Key: aws.String(key),
	})
	if err != nil {
		if s3StatusCode(err) == 404 {
			return nil, ObjectInfo{}, ErrObjectNotFound
		}
		return nil, ObjectInfo{}, fmt.Errorf("storage: S3 open failed: %w", err)
	}
	return output.Body, s3ObjectInfo(key, output.ContentLength, output.LastModified), nil
}

func (provider *S3Provider) Delete(ctx context.Context, key string) error {
	if err := ValidateContext(ctx); err != nil {
		return err
	}
	key, err := provider.validatedKey(key)
	if err != nil {
		return err
	}
	return provider.deleteKey(ctx, key)
}

func (provider *S3Provider) Check(ctx context.Context) error {
	if err := ValidateContext(ctx); err != nil {
		return err
	}
	if provider == nil || provider.client == nil || provider.bucket == "" {
		return ErrInvalidProvider
	}
	_, err := provider.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(provider.bucket)})
	if err != nil {
		if contextErr := ctx.Err(); contextErr != nil {
			return contextErr
		}
		return errors.New("storage: S3 readiness check failed")
	}
	return nil
}

func (provider *S3Provider) validatedKey(key string) (string, error) {
	if provider == nil || provider.client == nil || provider.bucket == "" {
		return "", ErrInvalidProvider
	}
	key = NormalizeKey(key)
	if !generatedS3ObjectKeyPattern.MatchString(key) {
		return "", ErrInvalidKey
	}
	return key, nil
}

func (provider *S3Provider) deleteKey(ctx context.Context, key string) error {
	_, err := provider.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(provider.bucket), Key: aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("storage: S3 delete failed: %w", err)
	}
	return nil
}

func s3ObjectInfo(key string, size *int64, modified *time.Time) ObjectInfo {
	info := ObjectInfo{Key: key}
	if size != nil {
		info.Size = *size
	}
	if modified != nil {
		info.ModTime = modified.UTC()
	}
	return info
}

func s3StatusCode(err error) int {
	var responseError *smithyhttp.ResponseError
	if errors.As(err, &responseError) {
		return responseError.HTTPStatusCode()
	}
	return 0
}

func validS3Endpoint(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" ||
		parsed.Path != "" && parsed.Path != "/" {
		return false
	}
	if parsed.Scheme == "https" {
		return true
	}
	if parsed.Scheme != "http" {
		return false
	}
	host := parsed.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	address := net.ParseIP(host)
	return address != nil && address.IsLoopback()
}

func spoolS3Upload(ctx context.Context, source io.Reader, expectedSize int64) (*os.File, int64, error) {
	file, err := os.CreateTemp("", "go-api-s3-upload-*")
	if err != nil {
		return nil, 0, errors.New("storage: could not prepare S3 upload")
	}
	remove := func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}
	if err := file.Chmod(0600); err != nil {
		remove()
		return nil, 0, errors.New("storage: could not protect S3 upload")
	}
	written, err := io.Copy(file, contextReader{ctx: ctx, reader: source})
	if err != nil {
		remove()
		if contextErr := ctx.Err(); contextErr != nil {
			return nil, 0, contextErr
		}
		return nil, 0, errors.New("storage: could not prepare S3 upload")
	}
	if expectedSize >= 0 && written != expectedSize {
		remove()
		return nil, 0, ErrSizeMismatch
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		remove()
		return nil, 0, errors.New("storage: could not prepare S3 upload")
	}
	return file, written, nil
}

func removeS3Upload(file *os.File) {
	if file == nil {
		return
	}
	_ = file.Close()
	_ = os.Remove(file.Name())
}

var _ ObjectStore = (*S3Provider)(nil)
