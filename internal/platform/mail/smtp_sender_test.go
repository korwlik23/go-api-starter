package mail

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSMTPSenderSendsMessageThroughLocalSMTPServer(t *testing.T) {
	server := newFakeSMTPServer(t, false)
	t.Cleanup(server.close)

	sender, err := NewSMTPSender(SMTPConfig{
		Host: "127.0.0.1", Port: server.port(), Username: "mailer",
		Password: "smtp-password-never-log", From: "Starter <no-reply@example.test>",
		TLSMode: TLSModeNone,
	})
	require.NoError(t, err)

	err = sender.Send(context.Background(), Message{
		To: "owner@example.test", Subject: "Verify your email", Text: "opaque-body-token",
	})
	require.NoError(t, err)
	server.wait()

	require.Equal(t, "\x00mailer\x00smtp-password-never-log", server.authPayload)
	require.Contains(t, server.message, "From: Starter <no-reply@example.test>")
	require.Contains(t, server.message, "To: owner@example.test")
	require.Contains(t, server.message, "Subject: Verify your email")
	require.Contains(t, server.message, "opaque-body-token")
}

func TestSMTPSenderSendsMessageWithoutSMTPAuth(t *testing.T) {
	server := newFakeSMTPServer(t, false)
	t.Cleanup(server.close)
	sender, err := NewSMTPSender(SMTPConfig{
		Host: "127.0.0.1", Port: server.port(), From: "no-reply@example.test", TLSMode: TLSModeNone,
	})
	require.NoError(t, err)
	require.NoError(t, sender.Send(context.Background(), Message{
		To: "owner@example.test", Subject: "Verify", Text: "body",
	}))
	server.wait()
	require.Contains(t, server.message, "Subject: Verify")
}

func TestSMTPSenderUsesSTARTTLSBeforeAuthenticating(t *testing.T) {
	server := newTLSFakeSMTPServer(t, fakeSMTPOptions{advertiseStartTLS: true})
	t.Cleanup(server.close)
	sender := newTLSFakeSender(t, server, TLSModeStartTLS)

	err := sender.Send(context.Background(), Message{
		To: "owner@example.test", Subject: "Verify", Text: "opaque-body-token",
	})
	require.NoError(t, err)
	server.wait()
	require.Equal(t, "\x00mailer\x00smtp-password-never-log", server.authPayload)
	require.Contains(t, server.message, "opaque-body-token")
}

func TestSMTPSenderUsesImplicitTLSBeforeAuthenticating(t *testing.T) {
	server := newTLSFakeSMTPServer(t, fakeSMTPOptions{implicitTLS: true})
	t.Cleanup(server.close)
	sender := newTLSFakeSender(t, server, TLSModeImplicit)

	require.NoError(t, sender.Send(context.Background(), Message{
		To: "owner@example.test", Subject: "Verify", Text: "opaque-body-token",
	}))
	server.wait()
	require.Equal(t, "\x00mailer\x00smtp-password-never-log", server.authPayload)
	require.Contains(t, server.message, "opaque-body-token")
}

func TestSMTPSenderRefusesSTARTTLSWhenServerDoesNotAdvertiseIt(t *testing.T) {
	server := newFakeSMTPServer(t, false)
	t.Cleanup(server.close)
	sender, err := NewSMTPSender(SMTPConfig{
		Host: "127.0.0.1", Port: server.port(), Username: "mailer",
		Password: "smtp-password-never-log", From: "no-reply@example.test", TLSMode: TLSModeStartTLS,
	})
	require.NoError(t, err)

	err = sender.Send(context.Background(), Message{
		To: "owner@example.test", Subject: "Verify", Text: "opaque-body-token",
	})
	require.ErrorIs(t, err, ErrSMTPDelivery)
	server.wait()
	require.Empty(t, server.authPayload)
	require.Empty(t, server.message)
}

func TestSMTPSenderRejectsPlaintextToRemoteHost(t *testing.T) {
	_, err := NewSMTPSender(SMTPConfig{
		Host: "smtp.example.test", Port: 25, From: "no-reply@example.test", TLSMode: TLSModeNone,
	})
	require.ErrorIs(t, err, ErrInvalidSender)
}

func TestSMTPSenderRejectsHeaderInjection(t *testing.T) {
	server := newFakeSMTPServer(t, false)
	t.Cleanup(server.close)
	sender, err := NewSMTPSender(SMTPConfig{
		Host: "127.0.0.1", Port: server.port(), From: "no-reply@example.test", TLSMode: TLSModeNone,
	})
	require.NoError(t, err)

	err = sender.Send(context.Background(), Message{
		To: "owner@example.test", Subject: "Verify\r\nBcc: attacker@example.test", Text: "body",
	})
	require.ErrorIs(t, err, ErrInvalidMessage)
}

func TestSMTPSenderDoesNotExposeCredentialsOrBodyWhenDeliveryFails(t *testing.T) {
	server := newFakeSMTPServer(t, true)
	t.Cleanup(server.close)
	sender, err := NewSMTPSender(SMTPConfig{
		Host: "127.0.0.1", Port: server.port(), Username: "mailer",
		Password: "smtp-password-never-log", From: "no-reply@example.test", TLSMode: TLSModeNone,
	})
	require.NoError(t, err)

	err = sender.Send(context.Background(), Message{
		To: "owner@example.test", Subject: "Verify", Text: "opaque-body-token",
	})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "smtp-password-never-log")
	require.NotContains(t, err.Error(), "opaque-body-token")
	server.wait()
}

type fakeSMTPServer struct {
	listener    net.Listener
	waitGroup   sync.WaitGroup
	finished    chan struct{}
	portValue   int
	rejectData  bool
	options     fakeSMTPOptions
	rootCAs     *x509.CertPool
	certificate tls.Certificate
	authPayload string
	message     string
}

type fakeSMTPOptions struct {
	rejectData        bool
	advertiseStartTLS bool
	implicitTLS       bool
}

func newFakeSMTPServer(t *testing.T, rejectData bool) *fakeSMTPServer {
	return newTLSFakeSMTPServer(t, fakeSMTPOptions{rejectData: rejectData})
}

func newTLSFakeSMTPServer(t *testing.T, options fakeSMTPOptions) *fakeSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	certificate, rootCAs := fakeSMTPCertificate(t)
	server := &fakeSMTPServer{
		listener: listener, finished: make(chan struct{}), rejectData: options.rejectData,
		options: options, certificate: certificate, rootCAs: rootCAs,
		portValue: listener.Addr().(*net.TCPAddr).Port,
	}
	server.waitGroup.Add(1)
	go server.serve()
	return server
}

func newTLSFakeSender(t *testing.T, server *fakeSMTPServer, mode TLSMode) *SMTPSender {
	t.Helper()
	sender, err := NewSMTPSender(SMTPConfig{
		Host: "127.0.0.1", Port: server.port(), Username: "mailer",
		Password: "smtp-password-never-log", From: "no-reply@example.test", TLSMode: mode,
	})
	require.NoError(t, err)
	sender.tlsConfig.RootCAs = server.rootCAs
	return sender
}

func fakeSMTPCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	require.NoError(t, err)
	privateKeyDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	require.NoError(t, err)
	certificatePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER})
	privateKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateKeyDER})
	certificate, err := tls.X509KeyPair(certificatePEM, privateKeyPEM)
	require.NoError(t, err)
	rootCAs := x509.NewCertPool()
	require.True(t, rootCAs.AppendCertsFromPEM(certificatePEM))
	return certificate, rootCAs
}

func (server *fakeSMTPServer) port() int { return server.portValue }

func (server *fakeSMTPServer) wait() {
	<-server.finished
	server.waitGroup.Wait()
}

func (server *fakeSMTPServer) close() {
	_ = server.listener.Close()
	server.waitGroup.Wait()
}

func (server *fakeSMTPServer) serve() {
	defer server.waitGroup.Done()
	defer close(server.finished)
	connection, err := server.listener.Accept()
	if err != nil {
		return
	}
	defer connection.Close()
	if server.options.implicitTLS {
		secureConnection := tls.Server(connection, &tls.Config{Certificates: []tls.Certificate{server.certificate}})
		if err := secureConnection.Handshake(); err != nil {
			return
		}
		connection = secureConnection
	}
	reader := bufio.NewReader(connection)
	writer := bufio.NewWriter(connection)
	if !server.reply(writer, "220 local SMTP ready") {
		return
	}
	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		command, argument, _ := strings.Cut(line, " ")
		switch strings.ToUpper(command) {
		case "EHLO":
			response := "250-local.test\r\n"
			if server.options.advertiseStartTLS {
				response += "250-STARTTLS\r\n"
			}
			response += "250-AUTH PLAIN\r\n250 OK\r\n"
			if _, err := fmt.Fprint(writer, response); err != nil {
				return
			}
			if writer.Flush() != nil {
				return
			}
		case "STARTTLS":
			if !server.options.advertiseStartTLS || !server.reply(writer, "220 begin TLS") {
				return
			}
			secureConnection := tls.Server(connection, &tls.Config{Certificates: []tls.Certificate{server.certificate}})
			if err := secureConnection.Handshake(); err != nil {
				return
			}
			connection = secureConnection
			reader = bufio.NewReader(connection)
			writer = bufio.NewWriter(connection)
		case "HELO":
			if !server.reply(writer, "250 local.test") {
				return
			}
		case "AUTH":
			parts := strings.Fields(argument)
			if len(parts) == 2 && strings.EqualFold(parts[0], "PLAIN") {
				decoded, decodeErr := base64.StdEncoding.DecodeString(parts[1])
				if decodeErr != nil {
					return
				}
				server.authPayload = string(decoded)
			}
			if !server.reply(writer, "235 authenticated") {
				return
			}
		case "MAIL", "RCPT":
			if !server.reply(writer, "250 accepted") {
				return
			}
		case "DATA":
			if !server.reply(writer, "354 send message") {
				return
			}
			var message strings.Builder
			for {
				dataLine, dataErr := reader.ReadString('\n')
				if dataErr != nil {
					return
				}
				if strings.TrimRight(dataLine, "\r\n") == "." {
					break
				}
				message.WriteString(dataLine)
			}
			server.message = message.String()
			if server.rejectData {
				if !server.reply(writer, "550 delivery rejected") {
					return
				}
				continue
			}
			if !server.reply(writer, "250 queued") {
				return
			}
		case "QUIT":
			_ = server.reply(writer, "221 bye")
			return
		default:
			if !server.reply(writer, "500 unsupported command") {
				return
			}
		}
	}
}

func (server *fakeSMTPServer) reply(writer *bufio.Writer, response string) bool {
	if _, err := fmt.Fprintf(writer, "%s\r\n", response); err != nil {
		return false
	}
	return writer.Flush() == nil
}
