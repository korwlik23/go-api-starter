package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/netip"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type TLSMode string

const (
	TLSModeStartTLS TLSMode = "starttls"
	TLSModeImplicit TLSMode = "implicit"
	TLSModeNone     TLSMode = "none"

	smtpTimeout = 10 * time.Second
)

var ErrSMTPDelivery = errors.New("mail: SMTP delivery failed")

type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	TLSMode  TLSMode
}

type SMTPSender struct {
	config    SMTPConfig
	tlsConfig *tls.Config
}

func NewSMTPSender(config SMTPConfig) (*SMTPSender, error) {
	config.Host = normalizeSMTPHost(strings.TrimSpace(config.Host))
	config.Username = strings.TrimSpace(config.Username)
	if config.Host == "" || strings.ContainsAny(config.Host, "\r\n\x00/\\ ") ||
		config.Port < 1 || config.Port > 65535 ||
		(config.Username == "") != (config.Password == "") {
		return nil, ErrInvalidSender
	}
	from, err := mail.ParseAddress(strings.TrimSpace(config.From))
	if err != nil || strings.ContainsAny(config.From, "\r\n\x00") {
		return nil, ErrInvalidSender
	}
	config.From = from.String()
	switch config.TLSMode {
	case TLSModeStartTLS, TLSModeImplicit:
	case TLSModeNone:
		if !isLoopbackSMTPHost(config.Host) {
			return nil, ErrInvalidSender
		}
	default:
		return nil, ErrInvalidSender
	}
	return &SMTPSender{
		config: config,
		tlsConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: config.Host,
		},
	}, nil
}

func (sender *SMTPSender) Send(ctx context.Context, message Message) error {
	if sender == nil || ctx == nil {
		return ErrInvalidSender
	}
	if err := message.Validate(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	from, err := mail.ParseAddress(sender.config.From)
	if err != nil {
		return ErrInvalidSender
	}
	to, err := mail.ParseAddress(message.To)
	if err != nil {
		return ErrInvalidMessage
	}
	connection, err := sender.dial(ctx)
	if err != nil {
		return ErrSMTPDelivery
	}
	stopClose := context.AfterFunc(ctx, func() { _ = connection.Close() })
	defer stopClose()
	defer connection.Close()

	deadline := time.Now().Add(smtpTimeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return ErrSMTPDelivery
	}
	client, err := smtp.NewClient(connection, sender.config.Host)
	if err != nil {
		return ErrSMTPDelivery
	}
	defer client.Close()
	if sender.config.TLSMode == TLSModeStartTLS {
		if supported, _ := client.Extension("STARTTLS"); !supported {
			return ErrSMTPDelivery
		}
		if err := client.StartTLS(sender.tlsConfig.Clone()); err != nil {
			return ErrSMTPDelivery
		}
	}
	if sender.config.Username != "" {
		auth := smtp.PlainAuth(
			"",
			sender.config.Username,
			sender.config.Password,
			sender.config.Host,
		)
		if err := client.Auth(auth); err != nil {
			return ErrSMTPDelivery
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return ErrSMTPDelivery
	}
	if err := client.Rcpt(to.Address); err != nil {
		return ErrSMTPDelivery
	}
	data, err := client.Data()
	if err != nil {
		return ErrSMTPDelivery
	}
	if _, err := data.Write(smtpMessage(from, to, message)); err != nil {
		_ = data.Close()
		return ErrSMTPDelivery
	}
	if err := data.Close(); err != nil {
		return ErrSMTPDelivery
	}
	if err := client.Quit(); err != nil {
		return ErrSMTPDelivery
	}
	return nil
}

func (sender *SMTPSender) dial(ctx context.Context) (net.Conn, error) {
	address := net.JoinHostPort(sender.config.Host, strconv.Itoa(sender.config.Port))
	dialer := &net.Dialer{Timeout: smtpTimeout}
	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	if sender.config.TLSMode != TLSModeImplicit {
		return connection, nil
	}
	tlsConnection := tls.Client(connection, sender.tlsConfig.Clone())
	if err := tlsConnection.HandshakeContext(ctx); err != nil {
		_ = connection.Close()
		return nil, err
	}
	return tlsConnection, nil
}

func smtpMessage(from, to *mail.Address, message Message) []byte {
	return []byte(fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n"+
			"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n"+
			"Content-Transfer-Encoding: 8bit\r\n\r\n%s\r\n",
		formatAddressHeader(from),
		to.Address,
		mime.QEncoding.Encode("UTF-8", message.Subject),
		time.Now().UTC().Format(time.RFC1123Z),
		message.Text,
	))
}

func formatAddressHeader(address *mail.Address) string {
	if address.Name == "" {
		return "<" + address.Address + ">"
	}
	return mime.QEncoding.Encode("UTF-8", address.Name) + " <" + address.Address + ">"
}

func normalizeSMTPHost(host string) string {
	if strings.EqualFold(host, "localhost") {
		return "localhost"
	}
	if address, err := netip.ParseAddr(host); err == nil {
		return address.String()
	}
	return host
}

func isLoopbackSMTPHost(host string) bool {
	if host == "localhost" {
		return true
	}
	if address, err := netip.ParseAddr(host); err == nil {
		return address.IsLoopback()
	}
	return false
}
