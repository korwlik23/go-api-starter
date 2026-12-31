package outbound

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBlockedAddressCoversInternalRanges(t *testing.T) {
	t.Parallel()

	blocked := []string{
		"127.0.0.1", "127.8.9.10", "::1",
		"10.0.0.1", "172.16.5.4", "192.168.1.1",
		"169.254.169.254", "fe80::1",
		"0.0.0.0", "0.1.2.3", "::",
		"100.64.0.1", "192.0.0.8", "198.18.0.1", "240.0.0.1", "255.255.255.255",
		"224.0.0.1", "ff02::1",
		"fc00::1", "fd12:3456::1",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1",
		"64:ff9b::a00:1", "2001:db8::1", "192.0.2.1", "198.51.100.1", "203.0.113.1",
	}
	for _, address := range blocked {
		require.True(t, BlockedAddress(netip.MustParseAddr(address)), address)
	}
	allowed := []string{"1.1.1.1", "8.8.8.8", "104.16.0.1", "2606:4700::1111", "::ffff:1.1.1.1"}
	for _, address := range allowed {
		require.False(t, BlockedAddress(netip.MustParseAddr(address)), address)
	}
}

func TestClientRefusesInternalTargetsAfterResolution(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	port := server.URL[strings.LastIndex(server.URL, ":"):]

	client, err := New(Options{})
	require.NoError(t, err)
	for _, target := range []string{server.URL, "http://localhost" + port} {
		_, err := client.Get(context.Background(), target)
		require.ErrorIs(t, err, ErrBlockedAddress, target)
	}
}

func TestClientRefusesNonHTTPSchemes(t *testing.T) {
	t.Parallel()

	client, err := New(Options{})
	require.NoError(t, err)
	for _, target := range []string{"file:///etc/passwd", "gopher://example.com", "ftp://example.com"} {
		_, err := client.Get(context.Background(), target)
		require.ErrorIs(t, err, ErrUnsupportedScheme, target)
	}
}

func TestClientLimitsRedirects(t *testing.T) {
	t.Parallel()

	hops := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hops++
		http.Redirect(w, r, server.URL+"/next", http.StatusFound)
	}))
	defer server.Close()

	client := loopbackClient(t, Options{})
	_, err := client.Get(context.Background(), server.URL)
	require.ErrorIs(t, err, ErrTooManyRedirects)
	require.Equal(t, defaultMaxRedirects+1, hops)
}

func TestClientRefusesRedirectToOtherScheme(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
	}))
	defer server.Close()

	_, err := loopbackClient(t, Options{}).Get(context.Background(), server.URL)
	require.ErrorIs(t, err, ErrUnsupportedScheme)
}

func TestClientCapsResponseBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", 64))
	}))
	defer server.Close()

	response, err := loopbackClient(t, Options{MaxBodyBytes: 16}).Get(context.Background(), server.URL)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, strings.Repeat("x", 16), string(response.Body))
	require.True(t, response.Truncated)
}

func TestClientTimesOut(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
	}))
	defer server.Close()
	defer close(release)

	_, err := loopbackClient(t, Options{Timeout: 50 * time.Millisecond}).Get(context.Background(), server.URL)
	require.Error(t, err)
	var timeout interface{ Timeout() bool }
	require.True(t, errors.As(err, &timeout) && timeout.Timeout(), err.Error())
}

func TestClientSendsBodyAndHeaders(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Echo", r.Header.Get("X-Signature"))
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write(raw)
	}))
	defer server.Close()

	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL, strings.NewReader(`{"a":1}`))
	require.NoError(t, err)
	request.Header.Set("X-Signature", "sig")
	response, err := loopbackClient(t, Options{}).Do(request)
	require.NoError(t, err)
	require.Equal(t, http.StatusAccepted, response.StatusCode)
	require.Equal(t, "sig", response.Header.Get("X-Echo"))
	require.JSONEq(t, `{"a":1}`, string(response.Body))
}

// loopbackClient lets tests reach httptest servers; production code cannot set allowAddress.
func loopbackClient(t *testing.T, options Options) *Client {
	t.Helper()

	client, err := New(options)
	require.NoError(t, err)
	client.allowAddress = func(address netip.Addr) bool { return address.IsLoopback() }
	client.http = client.buildHTTPClient()
	return client
}

func TestClientCanLeaveRedirectsUnfollowed(t *testing.T) {
	t.Parallel()

	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, "/next", http.StatusTemporaryRedirect)
	}))
	defer server.Close()

	response, err := loopbackClient(t, Options{RefuseRedirects: true}).Get(context.Background(), server.URL)
	require.NoError(t, err)
	require.Equal(t, http.StatusTemporaryRedirect, response.StatusCode)
	require.Equal(t, 1, hits)
}
