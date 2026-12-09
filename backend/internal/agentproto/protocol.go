// Package agentproto defines the versioned, transport-only machine protocol.
package agentproto

import (
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const Version = 1
const AgentVersion = "0.1.0"

type Source struct {
	Kind   string `json:"kind"`
	Digest string `json:"digest"`
}
type Bundle struct {
	AssetID          string    `json:"asset_id"`
	Protocol         int       `json:"protocol"`
	EnrollmentOrigin string    `json:"enrollment_origin"`
	AgentOrigin      string    `json:"agent_origin"`
	Namespace        string    `json:"namespace"`
	Token            string    `json:"token"`
	ServerCA         string    `json:"server_ca"`
	CloudAccountID   string    `json:"cloud_account_id"`
	Region           string    `json:"region"`
	ExpiresAt        time.Time `json:"expires_at"`
}
type Enrollment struct {
	Protocol       int    `json:"protocol"`
	RequestID      string `json:"request_id"`
	AgentID        string `json:"agent_id"`
	InstallationID string `json:"installation_id"`
	Source         Source `json:"source"`
	CSR            string `json:"csr"`
	Hostname       string `json:"hostname"`
	Platform       string `json:"platform"`
	Architecture   string `json:"architecture"`
	AgentVersion   string `json:"agent_version"`
}
type Identity struct {
	AgentID       string    `json:"agent_id"`
	AssetID       string    `json:"asset_id"`
	IdentityEpoch int32     `json:"identity_epoch"`
	Certificate   string    `json:"certificate"`
	ExpiresAt     time.Time `json:"expires_at"`
}
type Heartbeat struct {
	Protocol     int    `json:"protocol"`
	Hostname     string `json:"hostname"`
	AgentVersion string `json:"agent_version"`
}
type Renewal struct {
	Protocol  int    `json:"protocol"`
	RequestID string `json:"request_id"`
	CSR       string `json:"csr"`
}
type Sample struct {
	Name   string  `json:"name"`
	Device string  `json:"device"`
	Value  float64 `json:"value"`
}
type Telemetry struct {
	Protocol    int       `json:"protocol"`
	BootID      string    `json:"boot_id"`
	Sequence    int64     `json:"sequence"`
	CollectedAt time.Time `json:"collected_at"`
	Samples     []Sample  `json:"samples"`
	Errors      []string  `json:"errors"`
	Dropped     int64     `json:"dropped"`
}

func Digest(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}
func Fingerprint(namespace string, source Source, account, region string) string {
	// JSON array framing avoids ambiguous concatenations. Raw machine-id never crosses this boundary.
	var value strings.Builder
	for _, part := range []string{"ai-devops-agent-v1", namespace, source.Kind, source.Digest, account, region} {
		value.WriteString(strconv.Itoa(len(part)))
		value.WriteByte(':')
		value.WriteString(part)
	}
	sum := sha256.Sum256([]byte(value.String()))
	return "agt_v1_" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:]))
}

var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var devicePattern = regexp.MustCompile(`^[a-zA-Z0-9_./:@ -]{0,128}$`)

func ValidDigest(value string) bool { return digestPattern.MatchString(value) }
func ValidSource(source Source) bool {
	return ValidDigest(source.Digest) && (source.Kind == "ecs" || source.Kind == "dmi" || source.Kind == "machine_id" || source.Kind == "persistent_random")
}

// Metric definitions also bound the receiver's cardinality and value range.
var Metrics = map[string]struct {
	Device bool
	Ratio  bool
}{
	"host_cpu_usage_ratio": {}, "host_cpu_logical_processors": {}, "host_load1": {}, "host_load5": {}, "host_load15": {}, "host_cpu_iowait_ratio": {},
	"host_memory_total_bytes": {}, "host_memory_available_bytes": {}, "host_swap_total_bytes": {}, "host_swap_used_bytes": {}, "host_uptime_seconds": {},
	"host_filesystem_size_bytes": {Device: true}, "host_filesystem_available_bytes": {Device: true}, "host_filesystem_files": {Device: true}, "host_filesystem_files_free": {Device: true},
	"host_network_receive_bytes_total": {Device: true}, "host_network_transmit_bytes_total": {Device: true}, "host_network_receive_errors_total": {Device: true}, "host_network_transmit_errors_total": {Device: true},
	"host_disk_read_bytes_total": {Device: true}, "host_disk_written_bytes_total": {Device: true}, "host_disk_reads_total": {Device: true}, "host_disk_writes_total": {Device: true}, "host_service_up": {Device: true},
}

func ValidateTelemetry(input Telemetry, now time.Time) error {
	if input.Samples == nil || input.Errors == nil || input.Protocol != Version || input.Sequence < 1 || input.Dropped < 0 || input.CollectedAt.Before(now.Add(-30*time.Minute)) || input.CollectedAt.After(now.Add(2*time.Minute)) || len(input.Samples) > 256 || len(input.Errors) > 16 {
		return fmt.Errorf("invalid telemetry envelope")
	}
	seen := map[string]bool{}
	for _, sample := range input.Samples {
		spec, ok := Metrics[sample.Name]
		key := sample.Name + "\x00" + sample.Device
		if !ok || !devicePattern.MatchString(sample.Device) || spec.Device != (sample.Device != "") || math.IsNaN(sample.Value) || math.IsInf(sample.Value, 0) || sample.Value < 0 || sample.Value > 1e20 || seen[key] {
			return fmt.Errorf("invalid metric sample")
		}
		if (sample.Name == "host_cpu_usage_ratio" || sample.Name == "host_cpu_iowait_ratio" || sample.Name == "host_service_up") && sample.Value > 1 {
			return fmt.Errorf("invalid ratio")
		}
		seen[key] = true
	}
	for _, item := range input.Errors {
		if !regexp.MustCompile(`^[a-z_]{1,40}$`).MatchString(item) {
			return fmt.Errorf("invalid collector status")
		}
	}
	return nil
}

func ValidDevice(value string) bool { return devicePattern.MatchString(value) }
