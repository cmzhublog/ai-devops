//go:build linux

package hostagent

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
)

func readPseudo(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, 128<<10))
	closeErr := file.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return "", err
	}
	if len(raw) >= 128<<10 {
		return "", errors.New("collector source exceeds limit")
	}
	return string(raw), nil
}
func devices(configured []string, sysPath string, exclude func(string) bool) []string {
	if len(configured) > 0 {
		return configured
	}
	entries, err := os.ReadDir(sysPath)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, entry := range entries {
		name := entry.Name()
		if safeDevice.MatchString(name) && !exclude(name) {
			out = append(out, name)
		}
		if len(out) >= 8 {
			break
		}
	}
	return out
}
func (c *Collector) collect(ctx context.Context) ([]agentproto.Sample, []string) {
	out := []agentproto.Sample{}
	issues := []string{}
	if raw, err := readPseudo("/proc/stat"); err != nil || !c.addCPU(raw, &out) {
		issues = append(issues, "cpu_unavailable")
	} else {
		count := 0
		for _, line := range strings.Split(raw, "\n") {
			fields := strings.Fields(line)
			if len(fields) > 0 && strings.HasPrefix(fields[0], "cpu") && fields[0] != "cpu" {
				if _, err := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu")); err == nil {
					count++
				}
			}
		}
		if count > 0 {
			out = append(out, agentproto.Sample{Name: "host_cpu_logical_processors", Value: float64(count)})
		}
	}
	if raw, err := readPseudo("/proc/loadavg"); err == nil {
		fields := strings.Fields(raw)
		if len(fields) >= 3 {
			for index, name := range []string{"host_load1", "host_load5", "host_load15"} {
				if value, ok := number(fields[index]); ok {
					out = append(out, agentproto.Sample{Name: name, Value: value})
				}
			}
		}
	} else {
		issues = append(issues, "load_unavailable")
	}

	if raw, err := readPseudo("/proc/meminfo"); err == nil {
		memory := parseMemory(raw)
		out = append(out, memory...)
		if len(memory) < 4 {
			issues = append(issues, "memory_partial")
		}
	} else {
		issues = append(issues, "memory_unavailable")
	}
	if raw, err := readPseudo("/proc/uptime"); err == nil {
		fields := strings.Fields(raw)
		if len(fields) > 0 {
			if value, ok := number(fields[0]); ok {
				out = append(out, agentproto.Sample{Name: "host_uptime_seconds", Value: value})
			}
		}
	}
	for _, path := range c.config.Filesystems {
		if ctx.Err() != nil {
			issues = append(issues, "collection_cancelled")
			break
		}
		var stat syscall.Statfs_t
		if err := syscall.Statfs(path, &stat); err != nil {
			issues = append(issues, "filesystem_unavailable")
			continue
		}
		// Kernel pseudo filesystems are not useful capacity targets.
		if stat.Type == 0x9fa0 || stat.Type == 0x62656572 || stat.Type == 0x63677270 || stat.Type == 0x65735546 {
			continue
		}
		blockSize := float64(stat.Bsize)
		for name, value := range map[string]float64{"host_filesystem_size_bytes": float64(stat.Blocks) * blockSize, "host_filesystem_available_bytes": float64(stat.Bavail) * blockSize, "host_filesystem_files": float64(stat.Files), "host_filesystem_files_free": float64(stat.Ffree)} {
			out = append(out, agentproto.Sample{Name: name, Device: path, Value: value})
		}
	}
	interfaces := devices(c.config.Interfaces, "/sys/class/net", func(name string) bool {
		return name == "lo" || strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "br-")
	})
	if raw, err := readPseudo("/proc/net/dev"); err == nil {
		wanted := map[string]bool{}
		for _, name := range interfaces {
			wanted[name] = true
		}
		for _, line := range strings.Split(raw, "\n") {
			name, counters, ok := strings.Cut(line, ":")
			name = strings.TrimSpace(name)
			if !ok || !wanted[name] {
				continue
			}
			fields := strings.Fields(counters)
			if len(fields) < 16 {
				continue
			}
			for index, metric := range map[int]string{0: "host_network_receive_bytes_total", 2: "host_network_receive_errors_total", 8: "host_network_transmit_bytes_total", 10: "host_network_transmit_errors_total"} {
				if value, ok := number(fields[index]); ok {
					out = append(out, agentproto.Sample{Name: metric, Device: name, Value: value})
				}
			}
		}
	} else {
		issues = append(issues, "network_unavailable")
	}
	disks := devices(c.config.Disks, "/sys/block", func(name string) bool { return strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") })
	for _, device := range disks {
		raw, err := readPseudo("/sys/block/" + device + "/stat")
		if err != nil {
			issues = append(issues, "disk_unavailable")
			continue
		}
		fields := strings.Fields(raw)
		if len(fields) < 7 {
			continue
		}
		for index, metric := range map[int]string{0: "host_disk_reads_total", 2: "host_disk_read_bytes_total", 4: "host_disk_writes_total", 6: "host_disk_written_bytes_total"} {
			if value, ok := number(fields[index]); ok {
				if index == 2 || index == 6 {
					value *= 512
				}
				out = append(out, agentproto.Sample{Name: metric, Device: device, Value: value})
			}
		}
	}
	for _, service := range c.config.Services {
		serviceCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		// Fixed executable and argument vector; never shell input or process environment enumeration.
		command := exec.CommandContext(serviceCtx, "/usr/bin/systemctl", "show", "--property=ActiveState", "--value", "--", service)
		command.Env = []string{"PATH=/usr/sbin:/usr/bin", "LANG=C", "LC_ALL=C"}
		value, err := command.Output()
		cancel()
		if err != nil {
			issues = append(issues, "service_unavailable")
			continue
		}
		up := float64(0)
		if strings.TrimSpace(string(value)) == "active" {
			up = 1
		}
		out = append(out, agentproto.Sample{Name: "host_service_up", Device: service, Value: up})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].Device < out[j].Device
		}
		return out[i].Name < out[j].Name
	})
	unique := map[string]bool{}
	statuses := []string{}
	for _, issue := range issues {
		if !unique[issue] {
			unique[issue] = true
			statuses = append(statuses, issue)
		}
	}
	if len(out) > 256 {
		out = out[:256]
		statuses = append(statuses, "sample_limit")
	}
	return out, statuses
}
