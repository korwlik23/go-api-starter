package application

import (
	"net/netip"
	"net/url"

	"github.com/korwlik23/go-api-starter/internal/platform/outbound"
)

const (
	maximumURLLength  = 2048
	maximumHostLength = 253
)

// checkTargetURL refuses what can be refused before sending. The outbound client
// checks the address again after DNS resolution, on every attempt.
func checkTargetURL(target string, allowHTTP bool) error {
	parsed, err := url.Parse(target)
	if err != nil || len(target) > maximumURLLength || parsed.Hostname() == "" ||
		len(parsed.Hostname()) > maximumHostLength ||
		parsed.User != nil || parsed.Fragment != "" {
		return ErrInvalidTarget
	}
	if parsed.Scheme != "https" && (parsed.Scheme != "http" || !allowHTTP) {
		return ErrInvalidTarget
	}
	if address, err := netip.ParseAddr(parsed.Hostname()); err == nil && outbound.BlockedAddress(address) {
		return ErrInvalidTarget
	}
	return nil
}
