package config

import (
	"net"
	"strconv"
)

// validateMetricsConfig keeps metrics off the public port.
func validateMetricsConfig(cfg MetricsConfig, publicAddress string) error {
	if cfg.Listen == "" {
		return nil
	}
	_, port, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return invalidKeyError("METRICS_LISTEN", "must be host:port")
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return invalidKeyError("METRICS_LISTEN", "must use a port from 1 to 65535")
	}
	if _, publicPort, err := net.SplitHostPort(publicAddress); err == nil && port == publicPort {
		return invalidKeyError("METRICS_LISTEN", "must not use the HTTP_ADDRESS port")
	}
	return nil
}
