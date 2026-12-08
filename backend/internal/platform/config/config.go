package config

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	Address     string
	DatabaseURL string
	Certificate string
	PrivateKey  string
	Origins     []string
}

func Load() (Config, error) {
	c := Config{Address: os.Getenv("API_ADDRESS"), DatabaseURL: os.Getenv("DATABASE_URL"), Certificate: os.Getenv("TLS_CERT_FILE"), PrivateKey: os.Getenv("TLS_KEY_FILE")}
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
