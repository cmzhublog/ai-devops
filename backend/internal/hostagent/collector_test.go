package hostagent

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
)

func TestCPUFirstSampleResetAndMemorySemantics(t *testing.T) {
	collector := NewCollector(Config{})
	samples := []agentproto.Sample{}
	if !collector.addCPU("cpu 10 0 10 80 0 0 0 0 9 0\n", &samples) || len(samples) != 0 {
		t.Fatal("first CPU sample fabricated usage")
	}
	if !collector.addCPU("cpu 20 0 20 140 20 0 0 0 18 0\n", &samples) || len(samples) != 2 || samples[0].Value != 0.2 || samples[1].Value != 0.2 {
		t.Fatal("CPU denominator, guest or iowait incorrect", samples)
	}
	before := len(samples)
	collector.addCPU("cpu 1 0 1 2 0 0 0 0\n", &samples)
	if len(samples) != before {
		t.Fatal("counter reset fabricated usage")
	}
	memory := parseMemory("MemTotal: 1000 kB\nMemFree: 1 kB\nMemAvailable: 300 kB\nSwapTotal: 50 kB\nSwapFree: 20 kB\n")
	found := map[string]float64{}
	for _, sample := range memory {
		found[sample.Name] = sample.Value
	}
	if found["host_memory_available_bytes"] != 300*1024 || found["host_swap_used_bytes"] != 30*1024 {
		t.Fatal("memory availability confused with free memory", found)
	}
}
func TestPrivateStateAndBoundedSpool(t *testing.T) {
	directory := t.TempDir()
	config := Config{StateDir: directory}
	if err := os.Mkdir(filepath.Join(directory, "spool"), 0700); err != nil {
		t.Fatal(err)
	}
	state := state{}
	path := filepath.Join(directory, "identity.json")
	if err := atomicJSON(path, state); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private state exposed", err)
	}
	for index := 0; index < 130; index++ {
		file := filepath.Join(directory, "spool", time.Unix(int64(index), 0).Format("20060102150405")+".json")
		if err := atomicJSON(file, agentproto.Telemetry{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := trimSpool(config, &state, path); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(directory, "spool"))
	if err != nil || len(entries) != 128 || state.Dropped != 2 {
		t.Fatal("spool cap deleted wrong count", len(entries), state.Dropped, err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	var decoded struct{}
	if err := readJSON(path, &decoded, true); err == nil {
		t.Fatal("read public identity state")
	}
}
