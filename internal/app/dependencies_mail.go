package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/mail"
)

func buildMailSender(configuration config.MailConfig) (mail.Sender, error) {
	driver := strings.TrimSpace(configuration.Driver)
	if driver == "" {
		driver = "local"
	}
	switch driver {
	case "local":
		root, err := filepath.Abs(configuration.LocalRoot)
		if err != nil {
			return nil, fmt.Errorf("mail: resolve local root")
		}
		sender, err := mail.NewFileSender(root)
		if err != nil {
			return nil, fmt.Errorf("mail: configure local sender")
		}
		return sender, nil
	case "smtp":
		sender, err := mail.NewSMTPSender(mail.SMTPConfig{
			Host: configuration.SMTP.Host, Port: configuration.SMTP.Port,
			Username: configuration.SMTP.Username, Password: configuration.SMTP.Password,
			From: configuration.SMTP.From, TLSMode: mail.TLSMode(configuration.SMTP.TLSMode),
		})
		if err != nil {
			return nil, fmt.Errorf("mail: configure SMTP sender")
		}
		return sender, nil
	default:
		return nil, fmt.Errorf("mail: unsupported driver")
	}
}
