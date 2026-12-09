package workflow

import (
	"strings"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
)

func validateManifest(m Manifest) error {
	fields := map[string]string{}
	if len(m.AssetIDs) < 1 || len(m.AssetIDs) > 20 {
		fields["manifest.asset_ids"] = "请选择 1–20 个交付资产"
	}
	seen := map[string]bool{}
	for _, id := range m.AssetIDs {
		if !access.ID(id) || seen[id] {
			fields["manifest.asset_ids"] = "请选择有效且不重复的交付资产"
		}
		seen[id] = true
	}
	for _, field := range []struct{ key, label, value string }{
		{"summary", "配置与交付摘要", m.Summary},
		{"runbook", "Runbook 引用", m.Runbook},
		{"monitoring", "监控说明", m.Monitoring},
		{"backup", "备份说明", m.Backup},
		{"responsibility", "使用与维护责任", m.Responsibility},
	} {
		if strings.TrimSpace(field.value) == "" {
			fields["manifest."+field.key] = "请填写" + field.label
		} else if len(field.value) > 3000 {
			fields["manifest."+field.key] = field.label + "不能超过 3000 UTF-8 字节（中文通常占 3 字节）"
		}
	}
	if len(m.KnownIssues) > 3000 {
		fields["manifest.known_issues"] = "已知问题不能超过 3000 UTF-8 字节（中文通常占 3 字节）"
	}
	if len(fields) > 0 {
		return apperror.InvalidFields(fields)
	}
	return nil
}
