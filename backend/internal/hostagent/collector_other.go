//go:build !linux

package hostagent

import (
	"context"
	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
)

func (c *Collector) collect(context.Context) ([]agentproto.Sample, []string) {
	return []agentproto.Sample{}, []string{"unsupported_platform"}
}
