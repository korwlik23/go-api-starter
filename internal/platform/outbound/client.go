package outbound

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

const (
	defaultTimeout      = 10 * time.Second
	defaultMaxBodyBytes = 64 << 10
	defaultMaxRedirects = 3
)

var (
	ErrBlockedAddress    = errors.New("outbound: destination address is not allowed")
	ErrUnsupportedScheme = errors.New("outbound: only http and https URLs are allowed")
	ErrTooManyRedirects  = errors.New("outbound: too many redirects")
	ErrInvalidOptions    = errors.New("outbound: invalid options")
)

type Options struct {
	// Timeout bounds the whole exchange including redirects. Default 10s.
	Timeout time.Duration
	// MaxBodyBytes is how much of the response body is kept. Default 64 KiB.
	MaxBodyBytes int64
	// MaxRedirects is how many redirects are followed. Default 3.
	MaxRedirects int
	// RefuseRedirects returns a redirect as the response instead of following it.
	RefuseRedirects bool
}

// Response is a fully read, size-capped response, so callers never hold an
// open connection to a third party.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	// Truncated is true when the body was longer than MaxBodyBytes.
	Truncated bool
}

type Client struct {
	options      Options
	allowAddress func(netip.Addr) bool // tests only: exempts addresses from BlockedAddress
	http         *http.Client
}

func New(options Options) (*Client, error) {
	if options.Timeout < 0 || options.MaxBodyBytes < 0 || options.MaxRedirects < 0 {
		return nil, ErrInvalidOptions
	}
	if options.Timeout == 0 {
		options.Timeout = defaultTimeout
	}
	if options.MaxBodyBytes == 0 {
		options.MaxBodyBytes = defaultMaxBodyBytes
	}
	if options.MaxRedirects == 0 {
		options.MaxRedirects = defaultMaxRedirects
	}
	client := &Client{options: options}
	client.http = client.buildHTTPClient()
	return client, nil
}

func (client *Client) Get(ctx context.Context, target string) (Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return Response{}, err
	}
	return client.Do(request)
}

func (client *Client) Do(request *http.Request) (Response, error) {
	if err := checkScheme(request); err != nil {
		return Response{}, err
	}
	response, err := client.http.Do(request)
	if err != nil {
		return Response{}, unwrapURLError(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, client.options.MaxBodyBytes+1))
	if err != nil {
		return Response{}, err
	}
	truncated := int64(len(body)) > client.options.MaxBodyBytes
	if truncated {
		body = body[:client.options.MaxBodyBytes]
	}
	return Response{
		StatusCode: response.StatusCode,
		Header:     response.Header,
		Body:       body,
		Truncated:  truncated,
	}, nil
}

func (client *Client) buildHTTPClient() *http.Client {
	dialer := &net.Dialer{
		Timeout: client.options.Timeout,
		Control: func(_ string, address string, _ syscall.RawConn) error {
			addrPort, err := netip.ParseAddrPort(address)
			if err != nil {
				return ErrBlockedAddress
			}
			ip := addrPort.Addr().Unmap()
			if client.allowAddress != nil && client.allowAddress(ip) {
				return nil
			}
			if BlockedAddress(ip) {
				return fmt.Errorf("%w: %s", ErrBlockedAddress, ip)
			}
			return nil
		},
	}
	transport := &http.Transport{
		// No Proxy: an environment proxy would dial on our behalf and skip the address check.
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   client.options.Timeout,
		ResponseHeaderTimeout: client.options.Timeout,
	}
	return &http.Client{
		Timeout:   client.options.Timeout,
		Transport: transport,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if client.options.RefuseRedirects {
				return http.ErrUseLastResponse
			}
			if len(via) > client.options.MaxRedirects {
				return ErrTooManyRedirects
			}
			return checkScheme(request)
		},
	}
}

func checkScheme(request *http.Request) error {
	if request == nil || request.URL == nil {
		return ErrUnsupportedScheme
	}
	if request.URL.Scheme != "http" && request.URL.Scheme != "https" {
		return ErrUnsupportedScheme
	}
	return nil
}

// unwrapURLError keeps sentinel errors reachable with errors.Is while
// preserving timeouts for errors.As.
func unwrapURLError(err error) error {
	for _, sentinel := range []error{ErrBlockedAddress, ErrUnsupportedScheme, ErrTooManyRedirects} {
		if errors.Is(err, sentinel) {
			return fmt.Errorf("%w: %v", sentinel, err)
		}
	}
	return err
}
