// Package extension contains provider-independent, statically registered contracts.
package extension

import (
	"context"
	"errors"
)

var ErrCredentialsUnavailable = errors.New("cloud credentials unavailable")

type DiscoveryScope struct {
	AccountID           string
	AccountCode         string
	CredentialReference string
	Region              string
	TypeCode            string
}
type DiscoveredResource struct {
	ExternalID string
	Name       string
	Attributes map[string]any
}
type DiscoveryPage struct {
	Resources []DiscoveredResource
	More      bool
}
type CloudConnector interface {
	Discover(context.Context, DiscoveryScope, int32) (DiscoveryPage, error)
}
type CloudRegistry map[string]CloudConnector

// CloudCredentials is transient signing material and must never be serialized or logged.
type CloudCredentials struct {
	ID     string `json:"-"`
	Secret string `json:"-"`
	Token  string `json:"-"`
}
type CredentialResolver func(context.Context, DiscoveryScope) (CloudCredentials, error)
