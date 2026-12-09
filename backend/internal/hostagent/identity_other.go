//go:build !linux

package hostagent

import (
	"context"
	"errors"
	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
)

func lockState(string) (func() error, error) {
	return nil, errors.New("agent runtime currently supports Linux only")
}
func source(context.Context, state, string) (agentproto.Source, error) {
	return agentproto.Source{}, errors.New("linux identity required")
}
func bootID() (string, error) { return "", errors.New("linux boot identity required") }
