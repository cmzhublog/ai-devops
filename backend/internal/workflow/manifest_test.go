package workflow

import (
	"errors"
	"strings"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
)

func TestManifestValidation(t *testing.T) {
	valid := Manifest{AssetIDs: []string{"00000000-0000-4000-8000-000000000001"}, Summary: strings.Repeat("中", 1000), Runbook: "操作手册", Monitoring: "监控", Backup: "备份", Responsibility: "责任人"}
	if err := validateManifest(valid); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		manifest Manifest
		field    string
		count    int
	}{
		{"empty", Manifest{}, "manifest.summary", 6},
		{"blank", func() Manifest { m := valid; m.Runbook = " \n\t"; return m }(), "manifest.runbook", 1},
		{"utf8 limit", func() Manifest { m := valid; m.Summary += "中"; return m }(), "manifest.summary", 1},
		{"optional limit", func() Manifest { m := valid; m.KnownIssues = strings.Repeat("中", 1001); return m }(), "manifest.known_issues", 1},
		{"duplicate", func() Manifest {
			m := valid
			m.AssetIDs = append(append([]string{}, m.AssetIDs...), m.AssetIDs[0])
			return m
		}(), "manifest.asset_ids", 1},
		{"invalid id", func() Manifest { m := valid; m.AssetIDs = []string{"wrong"}; return m }(), "manifest.asset_ids", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateManifest(tc.manifest)
			var validation *apperror.ValidationError
			if !errors.Is(err, apperror.ErrInvalid) || !errors.As(err, &validation) {
				t.Fatalf("expected validation error, got %v", err)
			}
			if len(validation.Fields) != tc.count || validation.Fields[tc.field] == "" {
				t.Fatalf("unexpected fields: %v", validation.Fields)
			}
		})
	}
}
