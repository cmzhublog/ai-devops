// Package hostagent implements the outbound-only Linux monitoring client.
package hostagent

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
)

type Config struct {
	StateDir        string   `json:"state_dir"`
	IntervalSeconds int      `json:"interval_seconds"`
	Filesystems     []string `json:"filesystems"`
	Interfaces      []string `json:"interfaces"`
	Disks           []string `json:"disks"`
	Services        []string `json:"services"`
}
type state struct {
	Bundle     agentproto.Bundle     `json:"bundle"`
	Request    agentproto.Enrollment `json:"request"`
	Identity   agentproto.Identity   `json:"identity"`
	PrivateKey string                `json:"private_key"`
	RandomSeed string                `json:"random_seed"`
	BootID     string                `json:"boot_id"`
	Sequence   int64                 `json:"sequence"`
	Dropped    int64                 `json:"dropped"`
	RenewalID  string                `json:"renewal_id"`
}

func LoadConfig(path string) (Config, error) {
	var config Config
	if err := readJSON(path, &config, false); err != nil {
		return config, err
	}
	if !filepath.IsAbs(config.StateDir) || filepath.Clean(config.StateDir) == "/" {
		return config, errors.New("state_dir must be a dedicated absolute directory")
	}
	if config.IntervalSeconds == 0 {
		config.IntervalSeconds = 30
	}
	if config.IntervalSeconds < 15 || config.IntervalSeconds > 300 {
		return config, errors.New("monitoring interval must be 15-300 seconds")
	}
	if len(config.Filesystems) == 0 {
		config.Filesystems = []string{"/"}
	}
	if len(config.Filesystems) > 16 || len(config.Interfaces) > 16 || len(config.Disks) > 16 || len(config.Services) > 8 {
		return config, errors.New("collector configuration exceeds limit")
	}
	for _, path := range config.Filesystems {
		if !filepath.IsAbs(path) || !agentproto.ValidDevice(path) {
			return config, errors.New("filesystem paths must be absolute")
		}
	}
	for _, names := range [][]string{config.Interfaces, config.Disks, config.Services} {
		for _, name := range names {
			if !safeDevice.MatchString(name) {
				return config, errors.New("invalid device or service name")
			}
		}
	}
	return config, nil
}
func readJSON(path string, target any, private bool) (result error) {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return errors.New("configuration must be a bounded regular file")
	}
	if private && info.Mode().Perm()&0077 != 0 {
		return errors.New("private configuration permissions must be 0600")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, file.Close()) }()
	decoder := json.NewDecoder(io.LimitReader(file, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return errors.New("invalid JSON configuration")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing JSON configuration")
	}
	return nil
}
func atomicJSON(path string, value any) (result error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".pending-")
	if err != nil {
		return err
	}
	name := file.Name()
	defer func() {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			result = errors.Join(result, err)
		}
	}()
	if err := file.Chmod(0600); err != nil {
		return errors.Join(err, file.Close())
	}
	if _, err := file.Write(raw); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Sync(); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
func randomID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[:4], raw[4:6], raw[6:8], raw[8:10], raw[10:]), nil
}
func newState(bundle agentproto.Bundle) (state, error) {
	s := state{Bundle: bundle}
	var err error
	s.Request.RequestID, err = randomID()
	if err != nil {
		return s, err
	}
	s.Request.InstallationID, err = randomID()
	if err != nil {
		return s, err
	}
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		return s, err
	}
	s.RandomSeed = hex.EncodeToString(seed)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return s, err
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return s, err
	}
	s.PrivateKey = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw}))
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return s, err
	}
	s.Request.CSR = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}))
	return s, nil
}
