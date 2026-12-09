package agents

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net/url"
	"os"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
)

type Issuer struct {
	ca     *x509.Certificate
	signer crypto.Signer
	roots  *x509.CertPool
}

func LoadIssuer(certificate, key string) (*Issuer, error) {
	certPEM, err := os.ReadFile(certificate)
	if err != nil {
		return nil, errors.New("cannot read agent CA certificate")
	}
	keyPEM, err := os.ReadFile(key)
	if err != nil {
		return nil, errors.New("cannot read agent CA private key")
	}
	return NewIssuer(certPEM, keyPEM)
}
func NewIssuer(certPEM, keyPEM []byte) (*Issuer, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, errors.New("invalid agent CA certificate")
	}
	ca, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !ca.IsCA || ca.KeyUsage&x509.KeyUsageCertSign == 0 {
		return nil, errors.New("invalid signing CA")
	}
	block, _ = pem.Decode(keyPEM)
	if block == nil {
		return nil, errors.New("invalid agent CA private key")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("agent CA key must use PKCS8")
	}
	signer, ok := key.(crypto.Signer)
	if !ok {
		return nil, errors.New("agent CA cannot sign")
	}
	public, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil {
		return nil, err
	}
	expected, err := x509.MarshalPKIXPublicKey(ca.PublicKey)
	if err != nil {
		return nil, err
	}
	if agentproto.Digest(public) != agentproto.Digest(expected) {
		return nil, errors.New("agent CA key does not match certificate")
	}
	if time.Now().Before(ca.NotBefore) || !time.Now().Before(ca.NotAfter) {
		return nil, errors.New("agent CA expired or not yet valid")
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	return &Issuer{ca: ca, signer: signer, roots: roots}, nil
}
func ParseCSR(raw string) (*x509.CertificateRequest, error) {
	block, rest := pem.Decode([]byte(raw))
	if block == nil || len(rest) != 0 || block.Type != "CERTIFICATE REQUEST" {
		return nil, errors.New("invalid CSR")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, err
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, err
	}
	if _, ok := csr.PublicKey.(ed25519.PublicKey); !ok {
		return nil, errors.New("machine keys must be Ed25519")
	}
	return csr, nil
}
func (i *Issuer) Sign(csr *x509.CertificateRequest, agent string) (string, *x509.Certificate, error) {
	now := time.Now().UTC()
	until := now.Add(24 * time.Hour)
	if i.ca.NotAfter.Before(until) {
		return "", nil, errors.New("agent CA must remain valid for a full machine certificate lifetime")
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", nil, err
	}
	if serial.Sign() == 0 {
		serial = big.NewInt(1)
	}
	uri := &url.URL{Scheme: "urn", Opaque: "ai-devops:agent:" + agent}
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: agent}, NotBefore: now.Add(-time.Minute), NotAfter: until, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, URIs: []*url.URL{uri}, BasicConstraintsValid: true}
	raw, err := x509.CreateCertificate(rand.Reader, template, i.ca, csr.PublicKey, i.signer)
	if err != nil {
		return "", nil, err
	}
	cert, err := x509.ParseCertificate(raw)
	if err != nil {
		return "", nil, err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})), cert, nil
}
func (i *Issuer) Verify(cert *x509.Certificate) error {
	_, err := cert.Verify(x509.VerifyOptions{Roots: i.roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
	return err
}
