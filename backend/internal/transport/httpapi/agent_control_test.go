package httpapi

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMachineEntryRejectsForgedHeadersAndBrowserCredentials(t *testing.T) {
	router := NewAgentControlRouter(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	plain := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "http://localhost/agent/v1/heartbeat", bytes.NewBufferString(`{}`))
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set("X-Agent-Verified", "SUCCESS")
	router.ServeHTTP(plain, request)
	if plain.Code != 403 {
		t.Fatal("TCP forwarding headers established trust", plain.Code)
	}
	server := httptest.NewTLSServer(router)
	defer server.Close()
	for _, browserHeader := range []string{"", "Origin", "Cookie"} {
		request, err := http.NewRequest(http.MethodPost, server.URL+"/agent/v1/heartbeat", bytes.NewBufferString(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Agent-Verified", "SUCCESS")
		request.Header.Set("X-Agent-Certificate", "attacker-supplied")
		if browserHeader != "" {
			request.Header.Set(browserHeader, "untrusted")
		}
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
		expected := 401
		if browserHeader != "" {
			expected = 403
		}
		if response.StatusCode != expected {
			t.Fatal("machine route accepted forged identity or browser credentials", response.StatusCode)
		}
	}
}
