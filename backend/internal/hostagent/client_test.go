package hostagent

import (
	"context"
	"encoding/pem"
	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTransportRequiresTrustAndRejectsRedirects(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://untrusted.invalid", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	s := state{Bundle: agentproto.Bundle{EnrollmentOrigin: server.URL, AgentOrigin: server.URL}}
	client, err := newClient(s, false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()
	if err := post(context.Background(), client, server.URL, "/enroll", "private-token", struct{}{}, nil); err == nil {
		t.Fatal("untrusted server was accepted")
	}
	s.Bundle.ServerCA = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	trusted, err := newClient(s, false)
	if err != nil {
		t.Fatal(err)
	}
	defer trusted.CloseIdleConnections()
	if err := post(context.Background(), trusted, server.URL, "/enroll", "private-token", struct{}{}, nil); err == nil {
		t.Fatal("redirect forwarded a registration credential")
	}
	s.Bundle.AgentOrigin = "http://localhost"
	if _, err := newClient(s, false); err == nil {
		t.Fatal("HTTP machine endpoint accepted")
	}
}
