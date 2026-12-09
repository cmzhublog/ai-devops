package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agents"
	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/cmzhublog/ai-devops/backend/internal/hostagent"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/google/uuid"
)

// This opt-in test runs the real Linux binary; all business rows remain in testdb's isolated schema.
func TestLinuxAgentContainerEnrollmentMonitoringAndRevocation(t *testing.T) {
	if os.Getenv("AGENT_CONTAINER_SMOKE") != "1" {
		t.Skip("set AGENT_CONTAINER_SMOKE=1 to run the real Linux binary with Docker")
	}
	binary := os.Getenv("AGENT_TEST_BINARY")
	if binary == "" {
		t.Fatal("AGENT_TEST_BINARY must point to the matching Linux build")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	pool := testdb.Open(t)
	iam, err := identity.NewService(pool, authorization.NewService(dbgen.New(pool)))
	if err != nil {
		t.Fatal(err)
	}
	password := uuid.NewString()
	if err := iam.Bootstrap(ctx, password); err != nil {
		t.Fatal(err)
	}
	_, session, err := iam.Login(ctx, identity.LoginInput{Username: "admin", Password: password}, uuid.NewString(), uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	asset, err := cmdb.NewService(pool).SaveAsset(ctx, session.User.ID, uuid.NewString(), "", cmdb.AssetInput{Code: "linux-e2e", Name: "isolated Linux test host", DepartmentID: session.User.DepartmentID, TypeVersionID: "00000000-0000-4001-8000-000000000003", Environment: "development", Status: "registered", Attributes: map[string]any{}, Reason: "isolated test"})
	if err != nil {
		t.Fatal(err)
	}
	createCertificate := func(ca bool) ([]byte, []byte, tls.Certificate) {
		t.Helper()
		public, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "agent integration"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(365 * 24 * time.Hour), BasicConstraintsValid: true, IsCA: ca, KeyUsage: x509.KeyUsageDigitalSignature, DNSNames: []string{"localhost", "host.docker.internal"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		if ca {
			template.KeyUsage |= x509.KeyUsageCertSign
			template.ExtKeyUsage = nil
		}
		raw, err := x509.CreateCertificate(rand.Reader, template, template, public, key)
		if err != nil {
			t.Fatal(err)
		}
		private, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		certPEM, keyPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})
		pair, err := tls.X509KeyPair(certPEM, keyPEM)
		if err != nil {
			t.Fatal(err)
		}
		return certPEM, keyPEM, pair
	}
	serverCA, _, serverPair := createCertificate(false)
	machineCA, machineKey, _ := createCertificate(true)
	issuer, err := agents.NewIssuer(machineCA, machineKey)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := fmt.Sprintf("https://host.docker.internal:%d", listener.Addr().(*net.TCPAddr).Port)
	service := agents.NewService(pool, agents.PublicConfig{EnrollmentOrigin: origin, AgentOrigin: origin, ServerCA: string(serverCA)})
	server := httptest.NewUnstartedServer(NewAgentControlRouter(service, issuer, slog.New(slog.NewTextHandler(io.Discard, nil))))
	if err := server.Listener.Close(); err != nil {
		t.Fatal(err)
	}
	server.Listener = listener
	server.TLS = &tls.Config{Certificates: []tls.Certificate{serverPair}, ClientAuth: tls.RequestClientCert, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	defer server.Close()
	bundle, err := service.CreateEnrollment(ctx, session.User.ID, uuid.NewString(), asset, agents.EnrollmentInput{Version: 1, Reason: "isolated container"})
	if err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	if err := os.Chmod(stateDir, 0700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "config.json")
	write := func(path string, value any) {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(stateDir, "enrollment.json"), bundle)
	write(configPath, hostagent.Config{StateDir: "/state", IntervalSeconds: 15, Filesystems: []string{"/"}})
	name := "agent-isolated-" + uuid.NewString()
	args := []string{"run", "--rm", "--name", name, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--mount", "type=bind,src=" + stateDir + ",dst=/state", "--mount", "type=bind,src=" + configPath + ",dst=/config,readonly", "--mount", "type=bind,src=" + binary + ",dst=/agent,readonly", "alpine:3.23", "/agent", "--config", "/config"}
	if runtime.GOOS == "linux" {
		args = append([]string{"run", "--add-host", "host.docker.internal:host-gateway"}, args[1:]...)
	}
	process := exec.CommandContext(ctx, "docker", args...)
	process.Stdout = os.Stdout
	process.Stderr = os.Stderr
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- process.Wait() }()
	defer func() {
		cleanup, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		command := exec.CommandContext(cleanup, "docker", "rm", "-f", name)
		if err := command.Run(); err != nil && ctx.Err() != nil {
			t.Log("test container cleanup required attention")
		}
	}()
	wait := func(check func() bool) {
		t.Helper()
		for !check() {
			select {
			case <-ctx.Done():
				t.Fatal("Linux Agent smoke timed out")
			case err := <-done:
				t.Fatal("Linux Agent exited before completing the handshake", err)
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	var registered *agents.Agent
	wait(func() bool {
		registered, err = service.AssetAgent(ctx, session.User.ID, asset)
		return err == nil && registered != nil
	})
	if registered.Status != "PENDING" {
		t.Fatal("Linux binary skipped manual binding confirmation")
	}
	if err := service.SetStatus(ctx, session.User.ID, uuid.NewString(), asset, "confirm", agents.StatusInput{Version: registered.Version, Reason: "verify isolated container"}); err != nil {
		t.Fatal(err)
	}
	wait(func() bool {
		latest, err := service.Latest(ctx, session.User.ID, asset)
		return err == nil && latest.Sample != nil && len(latest.Sample.Samples) > 0 && !latest.Stale
	})
	registered, err = service.AssetAgent(ctx, session.User.ID, asset)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetStatus(ctx, session.User.ID, uuid.NewString(), asset, "revoke", agents.StatusInput{Version: registered.Version, Reason: "end isolated test"}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("revoked Linux agent did not fail closed")
		}
	case <-ctx.Done():
		t.Fatal("Linux Agent did not honor identity revocation")
	}
}
