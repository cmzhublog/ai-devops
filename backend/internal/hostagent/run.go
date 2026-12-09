package hostagent

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
)

func Run(ctx context.Context, config Config, log *slog.Logger) error {
	if runtime.GOOS != "linux" {
		return errors.New("agent currently supports Linux only")
	}
	if err := os.MkdirAll(config.StateDir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(config.StateDir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return errors.New("agent state directory must be private and not a symlink")
	}
	unlock, err := lockState(filepath.Join(config.StateDir, "agent.lock"))
	if err != nil {
		return err
	}
	defer func() {
		if err := unlock(); err != nil {
			log.Error("close state lock failed")
		}
	}()
	path := filepath.Join(config.StateDir, "identity.json")
	var current state
	err = readJSON(path, &current, true)
	if errors.Is(err, os.ErrNotExist) {
		var bundle agentproto.Bundle
		if err := readJSON(filepath.Join(config.StateDir, "enrollment.json"), &bundle, true); err != nil {
			return errors.New("provide a private enrollment.json bundle for first registration")
		}
		current, err = newState(bundle)
		if err != nil {
			return err
		}
		if err := atomicJSON(path, current); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if current.Bundle.Protocol != agentproto.Version || current.RandomSeed == "" {
		return errors.New("unsupported or incomplete persisted identity")
	}
	measured, err := source(ctx, current, current.Request.Source.Kind)
	if err != nil {
		return err
	}
	if current.Request.Source.Kind != "" && (measured != current.Request.Source) {
		return errors.New("machine identity changed; administrator review required")
	}
	if current.Request.AgentID == "" {
		hostname, err := os.Hostname()
		if err != nil {
			return err
		}
		current.Request.Protocol = agentproto.Version
		current.Request.AgentVersion = agentproto.AgentVersion
		current.Request.Hostname = hostname
		current.Request.Platform = runtime.GOOS
		current.Request.Architecture = runtime.GOARCH
		current.Request.Source = measured
		current.Request.AgentID = agentproto.Fingerprint(current.Bundle.Namespace, measured, current.Bundle.CloudAccountID, current.Bundle.Region)
		if err := atomicJSON(path, current); err != nil {
			return err
		}
	}
	if current.Identity.Certificate == "" {
		if err := enroll(ctx, config, &current, path, log); err != nil {
			return err
		}
	}
	if err := validateIdentity(current); err != nil {
		return err
	}
	boot, err := bootID()
	if err != nil {
		return err
	}
	if current.BootID != boot {
		current.BootID = boot
		current.Sequence = 0
	}
	if err := atomicJSON(path, current); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(config.StateDir, "spool"), 0700); err != nil {
		return err
	}
	collector := NewCollector(config)
	interval := time.Duration(config.IntervalSeconds) * time.Second
	for {
		if ctx.Err() != nil {
			return nil
		}
		cycleCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		cycleErr := cycle(cycleCtx, config, &current, collector, path)
		cancel()
		if err := cycleErr; err != nil {
			var rejected *responseError
			if errors.As(err, &rejected) && rejected.Status == 401 {
				return errors.New("machine identity rejected; administrator re-enrollment required")
			}
			log.Warn("monitoring cycle incomplete", "error", err)
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}
func validateIdentity(s state) error {
	pair, err := newClient(s, true)
	if err != nil {
		return err
	}
	pair.CloseIdleConnections()
	block, _ := pem.Decode([]byte(s.Identity.Certificate))
	if block == nil {
		return errors.New("invalid machine certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}
	if cert.Subject.CommonName != s.Request.AgentID || s.Identity.AgentID != s.Request.AgentID || s.Identity.AssetID != s.Bundle.AssetID || s.Identity.IdentityEpoch < 1 {
		return errors.New("certificate binding mismatch")
	}
	if time.Now().Before(cert.NotBefore) || !time.Now().Before(cert.NotAfter) {
		return errors.New("machine certificate expired or clock invalid; controlled recovery required")
	}
	return nil
}
func enroll(ctx context.Context, config Config, s *state, path string, log *slog.Logger) error {
	client, err := newClient(*s, false)
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	for attempt := 0; attempt < 5; attempt++ {
		// The server may recover a consumed, identical registration after a lost response.
		// It alone enforces token expiry for requests that have not committed.
		var identity agentproto.Identity
		err = post(ctx, client, s.Bundle.EnrollmentOrigin, "/agent-enrollment/v1/enroll", s.Bundle.Token, s.Request, &identity)
		if err == nil {
			s.Identity = identity
			if err := validateIdentity(*s); err != nil {
				return err
			}
			s.Bundle.Token = ""
			if err := atomicJSON(path, s); err != nil {
				return err
			}
			if err := os.Remove(filepath.Join(config.StateDir, "enrollment.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			log.Info("agent registered; administrator confirmation required", "agent_id", identity.AgentID)
			return nil
		}
		var rejected *responseError
		if errors.As(err, &rejected) && rejected.Status < 500 {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return err
}
func cycle(ctx context.Context, config Config, s *state, collector *Collector, path string) error {
	hostname, err := os.Hostname()
	if err != nil {
		return err
	}
	// Collect before connecting so short outages still have a bounded local backlog.
	samples, issues := collector.Collect(ctx)
	s.Sequence++
	batch := agentproto.Telemetry{Protocol: agentproto.Version, BootID: s.BootID, Sequence: s.Sequence, CollectedAt: time.Now().UTC(), Samples: samples, Errors: issues, Dropped: s.Dropped}
	if err := agentproto.ValidateTelemetry(batch, time.Now()); err != nil {
		return err
	}
	if err := atomicJSON(path, s); err != nil {
		return err
	}
	batchPath := filepath.Join(config.StateDir, "spool", s.BootID+"-"+fmt.Sprintf("%020d", s.Sequence)+".json")
	if err := atomicJSON(batchPath, batch); err != nil {
		return err
	}
	if err := trimSpool(config, s, path); err != nil {
		return err
	}
	client, err := newClient(*s, true)
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	if time.Until(s.Identity.ExpiresAt) < 8*time.Hour {
		if s.RenewalID == "" {
			s.RenewalID, err = randomID()
			if err != nil {
				return err
			}
			if err := atomicJSON(path, s); err != nil {
				return err
			}
		}
		var identity agentproto.Identity
		if err := post(ctx, client, s.Bundle.AgentOrigin, "/agent/v1/certificates:renew", "", agentproto.Renewal{Protocol: agentproto.Version, RequestID: s.RenewalID, CSR: s.Request.CSR}, &identity); err != nil {
			return err
		}
		s.Identity = identity
		s.RenewalID = ""
		if err := validateIdentity(*s); err != nil {
			return err
		}
		if err := atomicJSON(path, s); err != nil {
			return err
		}
		client.CloseIdleConnections()
		client, err = newClient(*s, true)
		if err != nil {
			return err
		}
		defer client.CloseIdleConnections()
	}

	var heartbeat struct {
		Status string `json:"status"`
	}
	if err := post(ctx, client, s.Bundle.AgentOrigin, "/agent/v1/heartbeat", "", agentproto.Heartbeat{Protocol: agentproto.Version, Hostname: hostname, AgentVersion: agentproto.AgentVersion}, &heartbeat); err != nil {
		return err
	}
	if heartbeat.Status != "ACTIVE" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(config.StateDir, "spool"))
	if err != nil {
		return err
	}
	for index, entry := range entries {
		if index >= 60 {
			break
		}
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		file := filepath.Join(config.StateDir, "spool", entry.Name())
		var queued agentproto.Telemetry
		if err := readJSON(file, &queued, true); err != nil {
			return err
		}
		var ack struct {
			Persisted bool  `json:"persisted"`
			Sequence  int64 `json:"sequence"`
		}
		if err := post(ctx, client, s.Bundle.AgentOrigin, "/agent/v1/metrics:push", "", queued, &ack); err != nil {
			return err
		}
		if !ack.Persisted || ack.Sequence != queued.Sequence {
			return errors.New("monitoring persistence was not acknowledged")
		}
		if err := os.Remove(file); err != nil {
			return err
		}
	}
	return nil
}
func trimSpool(config Config, s *state, path string) error {
	directory := filepath.Join(config.StateDir, "spool")
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	type queuedFile struct {
		name     string
		size     int64
		modified time.Time
	}
	files := make([]queuedFile, 0, len(entries))
	total := int64(0)
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("unexpected object in monitoring spool")
		}
		files = append(files, queuedFile{name: entry.Name(), size: info.Size(), modified: info.ModTime()})
		total += info.Size()
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modified.Before(files[j].modified) })
	remaining := len(entries)
	for _, file := range files {
		if time.Since(file.modified) <= 30*time.Minute && total <= 20<<20 && remaining <= 128 {
			continue
		}
		if err := os.Remove(filepath.Join(directory, file.name)); err != nil {
			return err
		}
		total -= file.size
		remaining--
		s.Dropped++
	}
	return atomicJSON(path, s)
}
