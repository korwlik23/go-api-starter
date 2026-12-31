package config

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func environmentValue(lookup LookupFunc, key string) (Environment, error) {
	value, err := stringValue(lookup, key)
	return Environment(value), err
}

func stringValue(lookup LookupFunc, key string) (string, error) {
	value, ok := lookup(key)
	if !ok {
		return "", missingKeyError(key)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("config: %s must not be empty", key)
	}
	return value, nil
}

func optionalStringValue(lookup LookupFunc, key string) (string, error) {
	value, ok := lookup(key)
	if !ok {
		return "", nil
	}
	return strings.TrimSpace(value), nil
}

func defaultStringValue(lookup LookupFunc, key, fallback string) (string, error) {
	value, ok := lookup(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	return strings.TrimSpace(value), nil
}

func optionalRawValue(lookup LookupFunc, key string) (string, error) {
	value, ok := lookup(key)
	if !ok {
		return "", nil
	}
	return value, nil
}

func defaultIntValue(lookup LookupFunc, key string, fallback int) (int, error) {
	value, ok := lookup(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, parseErr := strconv.Atoi(strings.TrimSpace(value))
	if parseErr != nil {
		return 0, invalidKeyError(key, "must be an integer")
	}
	return parsed, nil
}

func rawValue(lookup LookupFunc, key string) (string, error) {
	value, ok := lookup(key)
	if !ok {
		return "", missingKeyError(key)
	}
	return value, nil
}

func boolValue(lookup LookupFunc, key string) (bool, error) {
	value, err := stringValue(lookup, key)
	if err != nil {
		return false, err
	}
	parsed, parseErr := strconv.ParseBool(value)
	if parseErr != nil {
		return false, invalidKeyError(key, "must be a boolean")
	}
	return parsed, nil
}

func defaultBoolValue(lookup LookupFunc, key string, fallback bool) (bool, error) {
	value, ok := lookup(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, parseErr := strconv.ParseBool(strings.TrimSpace(value))
	if parseErr != nil {
		return false, invalidKeyError(key, "must be a boolean")
	}
	return parsed, nil
}

func intValue(lookup LookupFunc, key string) (int, error) {
	value, err := stringValue(lookup, key)
	if err != nil {
		return 0, err
	}
	parsed, parseErr := strconv.Atoi(value)
	if parseErr != nil {
		return 0, invalidKeyError(key, "must be an integer")
	}
	return parsed, nil
}

func uint64Value(lookup LookupFunc, key string) (uint64, error) {
	value, err := stringValue(lookup, key)
	if err != nil {
		return 0, err
	}
	parsed, parseErr := strconv.ParseUint(value, 10, 64)
	if parseErr != nil {
		return 0, invalidKeyError(key, "must be a non-negative integer")
	}
	return parsed, nil
}

func int64Value(lookup LookupFunc, key string) (int64, error) {
	value, err := stringValue(lookup, key)
	if err != nil {
		return 0, err
	}
	parsed, parseErr := strconv.ParseInt(value, 10, 64)
	if parseErr != nil {
		return 0, invalidKeyError(key, "must be an integer")
	}
	return parsed, nil
}

func durationValue(lookup LookupFunc, key string) (time.Duration, error) {
	value, err := stringValue(lookup, key)
	if err != nil {
		return 0, err
	}
	parsed, parseErr := time.ParseDuration(value)
	if parseErr != nil {
		return 0, invalidKeyError(key, "must be a duration")
	}
	return parsed, nil
}

func listValue(lookup LookupFunc, key string) ([]string, error) {
	value, ok := lookup(key)
	if !ok {
		return nil, missingKeyError(key)
	}

	items := make([]string, 0)
	for item := range strings.SplitSeq(value, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			items = append(items, item)
		}
	}
	return items, nil
}

// optionalListValue reads a comma list whose absence means "none".
// defaultInt64Value uses fallback when the key is missing or empty.
func defaultInt64Value(lookup LookupFunc, key string, fallback int64) (int64, error) {
	value, err := optionalStringValue(lookup, key)
	if err != nil || value == "" {
		return fallback, err
	}
	return int64Value(lookup, key)
}

func optionalListValue(lookup LookupFunc, key string) ([]string, error) {
	if _, ok := lookup(key); !ok {
		return []string{}, nil
	}
	return listValue(lookup, key)
}

func originListValue(lookup LookupFunc, key string) ([]url.URL, error) {
	values, err := listValue(lookup, key)
	if err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("config: %s must not be empty", key)
	}

	origins := make([]url.URL, 0, len(values))
	for _, value := range values {
		origin, parseErr := parseOrigin(value)
		if parseErr != nil {
			return nil, invalidKeyError(key, "must contain valid origins")
		}
		origins = append(origins, origin)
	}
	return origins, nil
}

func originValue(lookup LookupFunc, key string) (url.URL, error) {
	value, err := stringValue(lookup, key)
	if err != nil {
		return url.URL{}, err
	}
	origin, parseErr := parseOrigin(value)
	if parseErr != nil {
		return url.URL{}, invalidKeyError(key, "must be a valid origin")
	}
	return origin, nil
}

func parseOrigin(value string) (url.URL, error) {
	parsed, err := url.Parse(value)
	if err != nil ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" ||
		parsed.User != nil ||
		parsed.Path != "" ||
		parsed.RawQuery != "" ||
		parsed.Fragment != "" {
		return url.URL{}, fmt.Errorf("invalid origin")
	}
	return *parsed, nil
}

func rateLimitValue(lookup LookupFunc, capacityKey, windowKey string) (RateLimitConfig, error) {
	capacity, err := intValue(lookup, capacityKey)
	if err != nil {
		return RateLimitConfig{}, err
	}
	window, err := durationValue(lookup, windowKey)
	if err != nil {
		return RateLimitConfig{}, err
	}
	return RateLimitConfig{Capacity: capacity, Window: window}, nil
}

func missingKeyError(key string) error {
	return fmt.Errorf("config: %s is required", key)
}

func invalidKeyError(key, reason string) error {
	return fmt.Errorf("config: %s %s", key, reason)
}
