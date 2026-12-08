// Package ldapdirectory provides explicit, certificate-verified LDAPS identities.
package ldapdirectory

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/go-ldap/ldap/v3"
)

type Config struct {
	URL               string `json:"url"`
	BaseDN            string `json:"base_dn"`
	BindDN            string `json:"bind_dn"`
	PasswordFile      string `json:"password_file"`
	CAFile            string `json:"ca_file"`
	UsernameAttribute string `json:"username_attribute"`
	SubjectAttribute  string `json:"subject_attribute"`
	DisplayAttribute  string `json:"display_attribute"`
}
type Client struct {
	config  Config
	address string
	tls     *tls.Config
}

func Load(path string) (*Client, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("LDAP configuration is unreadable")
	}
	defer func() { _ = file.Close() }()
	var config Config
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return nil, errors.New("LDAP configuration is invalid")
	}
	return New(config)
}
func New(config Config) (*Client, error) {
	target, err := url.Parse(config.URL)
	if err != nil || target.Scheme != "ldaps" || target.Hostname() == "" || target.User != nil || target.RawQuery != "" || target.Fragment != "" || target.Path != "" || config.BaseDN == "" || config.BindDN == "" || config.PasswordFile == "" {
		return nil, errors.New("LDAP requires an LDAPS endpoint and explicit bind configuration")
	}
	if config.UsernameAttribute == "" {
		config.UsernameAttribute = "uid"
	}
	if config.SubjectAttribute == "" {
		config.SubjectAttribute = "entryUUID"
	}
	if config.DisplayAttribute == "" {
		config.DisplayAttribute = "cn"
	}
	for _, attribute := range []string{config.UsernameAttribute, config.SubjectAttribute, config.DisplayAttribute} {
		if !regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]{0,63}$`).MatchString(attribute) {
			return nil, errors.New("LDAP attribute names are invalid")
		}
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		return nil, errors.New("cannot load LDAP system certificate roots")
	}
	if config.CAFile != "" {
		cert, err := os.ReadFile(config.CAFile)
		if err != nil || !roots.AppendCertsFromPEM(cert) {
			return nil, errors.New("LDAP CA file is invalid")
		}
	}
	port := target.Port()
	if port == "" {
		port = "636"
	}
	return &Client{config: config, address: net.JoinHostPort(target.Hostname(), port), tls: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: target.Hostname(), RootCAs: roots}}, nil
}
func (c *Client) connect(ctx context.Context) (*ldap.Conn, func(), error) {
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: c.tls}
	raw, err := dialer.DialContext(ctx, "tcp", c.address)
	if err != nil {
		return nil, nil, errors.New("LDAP TLS connection failed")
	}
	conn := ldap.NewConn(raw, true)
	conn.SetTimeout(5 * time.Second)
	conn.Start()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	closeConnection := func() { stop(); _ = conn.Close() }
	return conn, closeConnection, nil
}
func (c *Client) lookup(ctx context.Context, username string) (*ldap.Conn, func(), *ldap.Entry, error) {
	if username == "" || len(username) > 64 {
		return nil, nil, nil, errors.New("invalid directory identity")
	}
	password, err := os.ReadFile(c.config.PasswordFile)
	if err != nil || strings.TrimSpace(string(password)) == "" {
		return nil, nil, nil, errors.New("LDAP service credential is unavailable")
	}
	conn, closeConnection, err := c.connect(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := conn.Bind(c.config.BindDN, strings.TrimSuffix(strings.TrimSuffix(string(password), "\n"), "\r")); err != nil {
		closeConnection()
		return nil, nil, nil, errors.New("LDAP lookup failed")
	}
	filter := "(" + c.config.UsernameAttribute + "=" + ldap.EscapeFilter(username) + ")"
	result, err := conn.Search(ldap.NewSearchRequest(c.config.BaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 5, false, filter, []string{c.config.SubjectAttribute, c.config.DisplayAttribute}, nil))
	if err != nil || len(result.Entries) != 1 || result.Entries[0].DN == "" {
		closeConnection()
		return nil, nil, nil, errors.New("LDAP identity is missing or ambiguous")
	}
	return conn, closeConnection, result.Entries[0], nil
}
func (c *Client) Lookup(ctx context.Context, username string) (identity.DirectoryUser, error) {
	_, closeConnection, entry, err := c.lookup(ctx, username)
	if err != nil {
		return identity.DirectoryUser{}, err
	}
	defer closeConnection()
	subject := entry.GetRawAttributeValue(c.config.SubjectAttribute)
	if len(subject) == 0 {
		return identity.DirectoryUser{}, errors.New("LDAP immutable identity attribute is missing")
	}
	return identity.DirectoryUser{Subject: base64.RawURLEncoding.EncodeToString(subject), DisplayName: entry.GetAttributeValue(c.config.DisplayAttribute)}, nil
}
func (c *Client) Authenticate(ctx context.Context, username, password, expectedSubject string) error {
	if password == "" {
		return errors.New("LDAP authentication failed")
	}
	conn, closeConnection, entry, err := c.lookup(ctx, username)
	if err != nil {
		return err
	}
	defer closeConnection()
	subject := entry.GetRawAttributeValue(c.config.SubjectAttribute)
	if len(subject) == 0 || base64.RawURLEncoding.EncodeToString(subject) != expectedSubject {
		return errors.New("LDAP identity changed")
	}
	if err := conn.Bind(entry.DN, password); err != nil {
		return errors.New("LDAP authentication failed")
	}
	return nil
}
