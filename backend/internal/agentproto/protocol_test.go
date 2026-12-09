package agentproto

import (
	"math"
	"testing"
	"time"
)

func TestTelemetryBoundsAndIdentityFraming(t *testing.T) {
	now := time.Now()
	sample := Telemetry{Protocol: 1, BootID: "boot", Sequence: 1, CollectedAt: now, Samples: []Sample{{Name: "host_cpu_usage_ratio", Value: .5}}, Errors: []string{}}
	if err := ValidateTelemetry(sample, now); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []Sample{{Name: "unknown", Value: 1}, {Name: "host_cpu_usage_ratio", Value: 2}, {Name: "host_cpu_usage_ratio", Value: math.NaN()}, {Name: "host_cpu_usage_ratio", Value: .5, Device: "foreign-asset"}} {
		bad := sample
		bad.Samples = []Sample{invalid}
		if err := ValidateTelemetry(bad, now); err == nil {
			t.Fatal("invalid sample accepted", invalid)
		}
	}
	sample.Samples = append(sample.Samples, sample.Samples[0])
	if ValidateTelemetry(sample, now) == nil {
		t.Fatal("duplicate metric accepted")
	}
	source := Source{Kind: "machine_id", Digest: Digest([]byte("derived-id"))}
	if Fingerprint("a", source, "bc", "") == Fingerprint("ab", source, "c", "") {
		t.Fatal("ambiguous identity framing")
	}
}
