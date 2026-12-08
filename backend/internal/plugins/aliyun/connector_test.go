package aliyun

import (
	"context"
	"errors"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/extension"
)

func TestReadOnlyNormalizationAndIncompletePages(t *testing.T) {
	connector := Registry("")["ecs"].(*Connector)
	result, err := connector.normalize(map[string]any{"TotalCount": float64(1), "Instances": map[string]any{"Instance": []any{map[string]any{"InstanceId": "i-test", "InstanceName": "server", "Cpu": float64(4), "Memory": float64(8192), "Password": "must-not-be-copied", "VpcAttributes": map[string]any{"VpcId": "vpc-test"}}}}}, "cn-hangzhou", 1)
	if err != nil || result.More || len(result.Resources) != 1 {
		t.Fatal(err)
	}
	attributes := result.Resources[0].Attributes
	if attributes["cpu"] != float64(4) || attributes["vpc_id"] != "vpc-test" {
		t.Fatal("technical normalization failed")
	}
	if _, exists := attributes["Password"]; exists {
		t.Fatal("provider secret copied")
	}
	if _, err := connector.normalize(map[string]any{"TotalCount": float64(200), "Instances": map[string]any{"Instance": []any{}}}, "cn-hangzhou", 1); err == nil {
		t.Fatal("partial page accepted as a full snapshot")
	}
	if _, err := connector.Discover(context.Background(), extension.DiscoveryScope{CredentialReference: "not-configured", Region: "cn-hangzhou"}, 1); !errors.Is(err, extension.ErrCredentialsUnavailable) {
		t.Fatal("missing credentials did not fail closed", err)
	}
	if _, err := connector.credentials("../../etc/passwd"); err == nil {
		t.Fatal("credential path traversal accepted")
	}
}
