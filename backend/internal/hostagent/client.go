package hostagent

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type responseError struct {
	Status int
	Code   string
}

func (e *responseError) Error() string {
	return fmt.Sprintf("control request rejected (%d %s)", e.Status, e.Code)
}
func newClient(s state, machine bool) (*http.Client, error) {
	for _, raw := range []string{s.Bundle.EnrollmentOrigin, s.Bundle.AgentOrigin} {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return nil, errors.New("control endpoints must be exact HTTPS origins")
		}
	}
	config := &tls.Config{MinVersion: tls.VersionTLS12}
	if s.Bundle.ServerCA != "" {
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM([]byte(s.Bundle.ServerCA)) {
			return nil, errors.New("invalid server trust CA")
		}
		config.RootCAs = roots
	}
	if machine {
		certificate, err := tls.X509KeyPair([]byte(s.Identity.Certificate), []byte(s.PrivateKey))
		if err != nil {
			return nil, errors.New("invalid local machine certificate")
		}
		config.Certificates = []tls.Certificate{certificate}
	}
	transport := &http.Transport{TLSClientConfig: config, Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 10 * time.Second, MaxConnsPerHost: 2, IdleConnTimeout: 60 * time.Second}
	return &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("control redirects are forbidden") }}, nil
}
func post(ctx context.Context, client *http.Client, endpoint, path, token string, input, output any) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(request)
	if err != nil {
		return errors.New("control connection failed; check HTTPS, network and trust configuration")
	}
	payload, readErr := io.ReadAll(io.LimitReader(response.Body, 256<<10))
	closeErr := response.Body.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var body struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(payload, &body); err != nil {
			body.Code = "CONTROL_REJECTED"
		}
		return &responseError{Status: response.StatusCode, Code: body.Code}
	}
	if output != nil {
		if err := json.Unmarshal(payload, output); err != nil {
			return errors.New("invalid control response")
		}
	}
	return nil
}
