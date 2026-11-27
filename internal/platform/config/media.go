package config

import (
	"net"
	"net/url"
	"regexp"
	"strings"
)

var s3BucketNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

func validateMediaConfig(configuration MediaConfig) error {
	driver := strings.TrimSpace(configuration.StorageDriver)
	if driver == "" {
		driver = "local"
	}
	switch driver {
	case "local":
		return nil
	case "s3":
		return validateS3StorageConfig(configuration.S3)
	default:
		return invalidKeyError("MEDIA_STORAGE_DRIVER", "must be local or s3")
	}
}

func validateS3StorageConfig(configuration S3StorageConfig) error {
	if strings.TrimSpace(configuration.Region) == "" {
		return invalidKeyError("MEDIA_S3_REGION", "is required for the s3 driver")
	}
	if !s3BucketNamePattern.MatchString(configuration.Bucket) ||
		strings.Contains(configuration.Bucket, "..") || net.ParseIP(configuration.Bucket) != nil {
		return invalidKeyError("MEDIA_S3_BUCKET", "must be a valid S3 bucket name")
	}
	if strings.TrimSpace(configuration.AccessKey) == "" || strings.TrimSpace(configuration.SecretKey) == "" {
		return invalidKeyError("MEDIA_S3_ACCESS_KEY and MEDIA_S3_SECRET_KEY", "are required for the s3 driver")
	}
	if configuration.Endpoint != "" && !validS3EndpointURL(configuration.Endpoint) {
		return invalidKeyError("MEDIA_S3_ENDPOINT", "must be HTTPS or an HTTP loopback endpoint")
	}
	return nil
}

func validS3EndpointURL(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery ||
		parsed.Fragment != "" || parsed.Path != "" && parsed.Path != "/" {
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
