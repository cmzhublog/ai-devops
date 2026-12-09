package config

import "testing"

func TestRejectsPlaintextAndWildcardConfiguration(t *testing.T) {
	t.Setenv("API_UNIX_SOCKET", "")
	t.Setenv("DATABASE_URL_FILE", "")
	t.Setenv("DATABASE_URL", "postgres://localhost/devops?sslmode=disable")
	t.Setenv("ALLOWED_ORIGINS", "https://localhost:5173")
	if _, err := Load(); err == nil {
		t.Fatal("database TLS verification cannot be disabled")
	}
	t.Setenv("DATABASE_URL", "postgres://localhost/devops?sslmode=verify-full")
	for _, origin := range []string{"*", "http://localhost:5173", "https://localhost/path", "https://user@localhost"} {
		t.Setenv("ALLOWED_ORIGINS", origin)
		if _, err := Load(); err == nil {
			t.Fatal("invalid origin accepted")
		}
	}
	t.Setenv("ALLOWED_ORIGINS", "https://localhost:5173")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
}

func TestGatewayModeIsExplicit(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/devops?sslmode=verify-full")
	t.Setenv("DATABASE_URL_FILE", "")
	t.Setenv("ALLOWED_ORIGINS", "https://localhost:9443")
	t.Setenv("TLS_CERT_FILE", "")
	t.Setenv("TLS_KEY_FILE", "")
	t.Setenv("API_UNIX_SOCKET", "relative.sock")
	if _, err := Load(); err == nil {
		t.Fatal("relative socket must be rejected")
	}
	t.Setenv("API_UNIX_SOCKET", "/run/api/api.sock")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TLS_KEY_FILE", "/unexpected.key")
	if _, err := Load(); err == nil {
		t.Fatal("ambiguous TLS and gateway configuration must be rejected")
	}
}

func TestAgentOriginsMustBothUseHTTPS(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/devops?sslmode=verify-full")
	t.Setenv("DATABASE_URL_FILE", "")
	t.Setenv("ALLOWED_ORIGINS", "https://localhost:9443")
	t.Setenv("TLS_CERT_FILE", "")
	t.Setenv("TLS_KEY_FILE", "")
	t.Setenv("API_UNIX_SOCKET", "")
	t.Setenv("AGENT_SERVER_CA_FILE", "")
	t.Setenv("AGENT_ENROLLMENT_ORIGIN", "https://localhost:9444")
	for _, origin := range []string{"", "http://localhost:9445", "https://user@localhost", "https://localhost/agent"} {
		t.Setenv("AGENT_PUBLIC_ORIGIN", origin)
		if _, err := Load(); err == nil {
			t.Fatal("invalid machine endpoint accepted", origin)
		}
	}
	t.Setenv("AGENT_PUBLIC_ORIGIN", "https://localhost:9445")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
}
