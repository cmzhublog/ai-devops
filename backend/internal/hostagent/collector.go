package hostagent

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
)

var safeDevice = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:@-]{0,79}$`)

type cpuTimes struct{ total, idle, wait uint64 }
type Collector struct {
	config   Config
	previous *cpuTimes
}

func NewCollector(config Config) *Collector { return &Collector{config: config} }
func number(raw string) (float64, bool) {
	value, err := strconv.ParseFloat(raw, 64)
	return value, err == nil && value >= 0
}
func parseCPU(raw string) (cpuTimes, bool) {
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "cpu" {
			continue
		}
		out := cpuTimes{}
		for index := 1; index < len(fields) && index <= 8; index++ {
			value, err := strconv.ParseUint(fields[index], 10, 64)
			if err != nil {
				return cpuTimes{}, false
			}
			out.total += value
			if index == 4 {
				out.idle = value
			}
			if index == 5 {
				out.wait = value
			}
		}
		return out, true
	}
	return cpuTimes{}, false
}
func (c *Collector) addCPU(raw string, out *[]agentproto.Sample) bool {
	current, ok := parseCPU(raw)
	if !ok {
		return false
	}
	old := c.previous
	c.previous = &current
	if old == nil || current.total <= old.total || current.idle < old.idle || current.wait < old.wait {
		return true
	}
	total, idle, wait := current.total-old.total, current.idle-old.idle, current.wait-old.wait
	if idle > total || wait > total-idle {
		return true
	}
	*out = append(*out, agentproto.Sample{Name: "host_cpu_usage_ratio", Value: float64(total-idle-wait) / float64(total)}, agentproto.Sample{Name: "host_cpu_iowait_ratio", Value: float64(wait) / float64(total)})
	return true
}
func parseMemory(raw string) []agentproto.Sample {
	values := map[string]float64{}
	for _, line := range strings.Split(raw, "\n") {
		parts := strings.Fields(line)
		if len(parts) >= 2 {
			if value, ok := number(parts[1]); ok {
				values[strings.TrimSuffix(parts[0], ":")] = value * 1024
			}
		}
	}
	out := []agentproto.Sample{}
	for key, name := range map[string]string{"MemTotal": "host_memory_total_bytes", "MemAvailable": "host_memory_available_bytes", "SwapTotal": "host_swap_total_bytes"} {
		if value, ok := values[key]; ok {
			out = append(out, agentproto.Sample{Name: name, Value: value})
		}
	}
	total, totalOK := values["SwapTotal"]
	free, freeOK := values["SwapFree"]
	if totalOK && freeOK && total >= free {
		out = append(out, agentproto.Sample{Name: "host_swap_used_bytes", Value: total - free})
	}
	return out
}
func (c *Collector) Collect(ctx context.Context) ([]agentproto.Sample, []string) {
	return c.collect(ctx)
}
