package httpapi

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGatewayTrustRequiresUnixTransport(t *testing.T) {
	spoofed := httptest.NewRequest(http.MethodGet, "http://localhost/api/v1/health", nil)
	spoofed.Header.Set("X-Forwarded-Proto", "https")
	if secureRequest(spoofed) {
		t.Fatal("TCP forwarding headers must not establish HTTPS trust")
	}
	directory, err := os.MkdirTemp("/tmp", "devops-gateway-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(directory); err != nil {
			t.Error(err)
		}
	})
	path := filepath.Join(directory, "api.sock")
	listener, err := ListenGatewaySocket(path)
	if err != nil {
		t.Fatal(err)
	}
	if replacement, err := ListenGatewaySocket(path); err == nil {
		if err := replacement.Close(); err != nil {
			t.Error(err)
		}
		t.Fatal("active socket must not be replaced")
	}
	server := &http.Server{ConnContext: GatewayConnContext, ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !secureRequest(r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	})}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("server shutdown: %v", err)
		}
	})
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: time.Second}
	for _, test := range []struct {
		proto  string
		status int
	}{{"", 403}, {"http", 403}, {"https", 200}} {
		req, err := http.NewRequest(http.MethodGet, "http://gateway/", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Forwarded-Proto", test.proto)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, res.Body); err != nil {
			t.Fatal(err)
		}
		if err := res.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != test.status {
			t.Fatalf("proto=%q got %d", test.proto, res.StatusCode)
		}
	}
}

func TestSocketPathDoesNotReplaceFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-socket")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if listener, err := ListenGatewaySocket(path); err == nil {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
		t.Fatal("regular file must be preserved")
	}
	contents, err := os.ReadFile(path)
	if err != nil || string(contents) != "keep" {
		t.Fatal("socket initialization changed a regular file")
	}
}
