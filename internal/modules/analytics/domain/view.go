// Package domain decides which page views count and how they are named.
package domain

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	ConsentGranted = "granted"
	// OtherPages collects views once a day has too many different addresses, so
	// invented addresses cannot fill the database.
	OtherPages = "*"

	maximumPathLength = 512
)

var (
	ErrConsentRequired = errors.New("analytics: consent is required")
	ErrInvalidView     = errors.New("analytics: invalid page view")
	ErrInvalidRange    = errors.New("analytics: invalid report range")
)

// automated covers crawlers that say what they are. Others are counted; the
// numbers are an indication, not an audit.
var automated = regexp.MustCompile(`(?i)bot\b|bot/|crawl|spider|slurp|headless|preview|monitor|uptime|lighthouse|facebookexternalhit|curl/|wget/|python-|go-http-client|okhttp|axios/|node-fetch`)

func IsAutomated(userAgent string) bool {
	return strings.TrimSpace(userAgent) == "" || automated.MatchString(userAgent)
}

// NormalizePath gives every page one name: no query or fragment, which may hold
// personal data, and no closing slash.
func NormalizePath(raw string) (string, error) {
	path, _, _ := strings.Cut(raw, "#")
	path, _, _ = strings.Cut(path, "?")
	if len(path) > 1 {
		path = "/" + strings.Trim(path, "/")
	}
	if !strings.HasPrefix(raw, "/") || !utf8.ValidString(path) || utf8.RuneCountInString(path) > maximumPathLength ||
		strings.ContainsFunc(path, func(r rune) bool { return unicode.IsControl(r) || r == '\\' }) {
		return "", ErrInvalidView
	}
	return path, nil
}
