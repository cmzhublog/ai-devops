package config

import "testing"

func TestRejectsPlaintextAndWildcardConfiguration(t *testing.T) {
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
