package app

import (
	"path/filepath"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/mail"
	"github.com/stretchr/testify/require"
)

func TestBuildMailSenderSelectsConfiguredDriver(t *testing.T) {
	local, err := buildMailSender(config.MailConfig{
		Driver: "local", LocalRoot: filepath.Join(t.TempDir(), "mail"),
	})
	require.NoError(t, err)
	require.IsType(t, (*mail.FileSender)(nil), local)

	smtp, err := buildMailSender(config.MailConfig{
		Driver: "smtp",
		SMTP: config.SMTPMailConfig{
			Host: "localhost", Port: 1025, From: "no-reply@example.test", TLSMode: "none",
		},
	})
	require.NoError(t, err)
	require.IsType(t, (*mail.SMTPSender)(nil), smtp)
}

func TestBuildMailSenderRejectsInvalidConfiguration(t *testing.T) {
	_, err := buildMailSender(config.MailConfig{Driver: "smtp"})
	require.Error(t, err)

	_, err = buildMailSender(config.MailConfig{Driver: "unknown"})
	require.Error(t, err)
}
