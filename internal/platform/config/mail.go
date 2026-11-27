package config

import (
	"net/mail"
	"net/netip"
	"strings"
)

func validateMailConfig(config MailConfig) error {
	driver := strings.TrimSpace(config.Driver)
	if driver == "" {
		driver = "local"
	}
	switch driver {
	case "local":
		return nil
	case "smtp":
		return validateSMTPMailConfig(config.SMTP)
	default:
		return invalidKeyError("MAIL_DRIVER", "must be local or smtp")
	}
}

func validateSMTPMailConfig(config SMTPMailConfig) error {
	host := strings.TrimSpace(config.Host)
	if host == "" || strings.ContainsAny(host, "\r\n\x00/\\ ") || !validSMTPHostname(host) {
		return invalidKeyError("MAIL_SMTP_HOST", "must be a hostname or IP address")
	}
	if config.Port < 1 || config.Port > 65535 {
		return invalidKeyError("MAIL_SMTP_PORT", "must be between 1 and 65535")
	}
	if (strings.TrimSpace(config.Username) == "") != (config.Password == "") {
		return invalidKeyError("MAIL_SMTP_USERNAME and MAIL_SMTP_PASSWORD", "must be set together")
	}
	from, err := mail.ParseAddress(strings.TrimSpace(config.From))
	if err != nil || from.Address == "" || strings.ContainsAny(config.From, "\r\n\x00") {
		return invalidKeyError("MAIL_FROM", "must be a valid email address")
	}
	switch config.TLSMode {
	case "starttls", "implicit":
	case "none":
		if !isLoopbackMailHost(host) {
			return invalidKeyError("MAIL_TLS_MODE", "none requires a loopback SMTP host")
		}
	default:
		return invalidKeyError("MAIL_TLS_MODE", "must be starttls, implicit, or none")
	}
	return nil
}

func validSMTPHostname(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	if len(host) > 253 || strings.HasSuffix(host, ".") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, character := range label {
			if (character < 'a' || character > 'z') &&
				(character < 'A' || character > 'Z') &&
				(character < '0' || character > '9') && character != '-' {
				return false
			}
		}
	}
	return true
}

func isLoopbackMailHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	address, err := netip.ParseAddr(host)
	return err == nil && address.IsLoopback()
}
