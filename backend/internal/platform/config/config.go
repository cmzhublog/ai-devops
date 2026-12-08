package config

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Address     string
	DatabaseURL string
	Certificate string
	PrivateKey  string
	Origins     []string
	UnixSocket  string
}

func Load() (Config, error) {
	c := Config{Address: os.Getenv("API_ADDRESS"), DatabaseURL: os.Getenv("DATABASE_URL"), Certificate: os.Getenv("TLS_CERT_FILE"), PrivateKey: os.Getenv("TLS_KEY_FILE")}
	if path := os.Getenv("DATABASE_URL_FILE"); path != "" {
		if c.DatabaseURL != "" {
			return Config{}, errors.New("configure either DATABASE_URL or DATABASE_URL_FILE")
		}
		value, err := os.ReadFile(path)
		if err != nil {
			return Config{}, errors.New("cannot read DATABASE_URL_FILE")
		}
		c.DatabaseURL = strings.TrimSpace(string(value))
	}
	c.UnixSocket = os.Getenv("API_UNIX_SOCKET")
	if c.UnixSocket != "" && !filepath.IsAbs(c.UnixSocket) {
		return Config{}, errors.New("API_UNIX_SOCKET must be an absolute path")
	}
	if c.UnixSocket != "" && (c.Certificate != "" || c.PrivateKey != "") {
		return Config{}, errors.New("configure either gateway Unix socket or direct TLS, not both")
	}
	if c.Address == "" {
		c.Address = "127.0.0.1:8443"
	}
	if c.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	databaseURL, err := url.Parse(c.DatabaseURL)
	if err != nil || (databaseURL.Scheme != "postgres" && databaseURL.Scheme != "postgresql") || databaseURL.Query().Get("sslmode") != "verify-full" {
		return Config{}, errors.New("DATABASE_URL must use a PostgreSQL URL with sslmode=verify-full")
	}
	for _, raw := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return Config{}, errors.New("ALLOWED_ORIGINS must contain exact HTTPS origins")
		}
		c.Origins = append(c.Origins, raw)
	}
	return c, nil
}
