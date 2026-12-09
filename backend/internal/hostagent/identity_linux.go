//go:build linux

package hostagent

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
)

func lockState(path string) (func() error, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, errors.Join(errors.New("agent state already in use"), file.Close())
	}
	return file.Close, nil
}
func source(ctx context.Context, s state, pinned string) (agentproto.Source, error) {
	if s.Bundle.CloudAccountID != "" {
		instance, err := ecsInstanceID(ctx)
		if err != nil {
			return agentproto.Source{}, err
		}
		return agentproto.Source{Kind: "ecs", Digest: agentproto.Digest([]byte(instance))}, nil
	}
	if pinned == "" || pinned == "dmi" {
		raw, err := os.ReadFile("/sys/class/dmi/id/product_uuid")
		if err == nil {
			value := strings.ToLower(strings.TrimSpace(string(raw)))
			clean := strings.ReplaceAll(value, "-", "")
			decoded, err := hex.DecodeString(clean)
			if err == nil && len(decoded) == 16 && strings.Trim(clean, "0") != "" && strings.Trim(clean, "f") != "" {
				return agentproto.Source{Kind: "dmi", Digest: agentproto.Digest([]byte(value))}, nil
			}
		}
		if pinned == "dmi" {
			return agentproto.Source{}, errors.New("pinned hardware identity is unavailable")
		}
	}
	if pinned == "" || pinned == "machine_id" {
		raw, err := os.ReadFile("/etc/machine-id")
		if err == nil {
			value := strings.TrimSpace(string(raw))
			decoded, err := hex.DecodeString(value)
			if err == nil && len(decoded) == 16 && strings.Trim(value, "0") != "" {
				mac := hmac.New(sha256.New, decoded)
				if _, err := mac.Write([]byte("ai-devops-agent-machine-id-v1")); err != nil {
					return agentproto.Source{}, err
				}
				return agentproto.Source{Kind: "machine_id", Digest: hex.EncodeToString(mac.Sum(nil))}, nil
			}
		}
		if pinned == "machine_id" {
			return agentproto.Source{}, errors.New("pinned OS identity is unavailable")
		}
	}
	if pinned != "" && pinned != "persistent_random" {
		return agentproto.Source{}, errors.New("unknown pinned identity source")
	}
	return agentproto.Source{Kind: "persistent_random", Digest: agentproto.Digest([]byte(s.RandomSeed))}, nil
}
func ecsInstanceID(ctx context.Context) (string, error) {
	transport := &http.Transport{Proxy: nil, ResponseHeaderTimeout: time.Second}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// This is the provider's fixed link-local metadata endpoint, never a task URL.
	tokenReq, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://100.100.100.200/latest/api/token", nil)
	if err != nil {
		return "", err
	}
	tokenReq.Header.Set("X-aliyun-ecs-metadata-token-ttl-seconds", "60")
	response, err := client.Do(tokenReq)
	if err != nil {
		return "", errors.New("ECS metadata token unavailable")
	}
	raw, readErr := io.ReadAll(io.LimitReader(response.Body, 4097))
	closeErr := response.Body.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return "", err
	}
	if response.StatusCode != 200 || len(raw) > 4096 {
		return "", errors.New("ECS hardened metadata rejected")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://100.100.100.200/latest/meta-data/instance-id", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("X-aliyun-ecs-metadata-token", strings.TrimSpace(string(raw)))
	response, err = client.Do(req)
	if err != nil {
		return "", errors.New("ECS instance identity unavailable")
	}
	raw, readErr = io.ReadAll(io.LimitReader(response.Body, 257))
	closeErr = response.Body.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return "", err
	}
	value := strings.TrimSpace(string(raw))
	if response.StatusCode != 200 || len(raw) > 256 || !strings.HasPrefix(value, "i-") || !safeDevice.MatchString(value) {
		return "", errors.New("invalid ECS instance identity")
	}
	return value, nil
}
func bootID() (string, error) {
	raw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}
