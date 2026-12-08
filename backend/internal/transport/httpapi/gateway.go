package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"syscall"
	"time"
)

type gatewayConnectionKey struct{}

// GatewayConnContext trusts the transport, never an arbitrary forwarding header.
// Only the gateway and API mount the socket volume in the Compose topology.
func GatewayConnContext(ctx context.Context, connection net.Conn) context.Context {
	return context.WithValue(ctx, gatewayConnectionKey{}, connection.LocalAddr().Network() == "unix")
}

func secureRequest(request *http.Request) bool {
	if request.TLS != nil {
		return true
	}
	trusted, ok := request.Context().Value(gatewayConnectionKey{}).(bool)
	return ok && trusted && request.Header.Get("X-Forwarded-Proto") == "https"
}

func ListenGatewaySocket(path string) (*net.UnixListener, error) {
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("refusing to replace a non-socket gateway path")
		}
		connection, dialErr := net.DialTimeout("unix", path, time.Second)
		if dialErr == nil {
			if err := connection.Close(); err != nil {
				return nil, fmt.Errorf("close existing socket probe: %w", err)
			}
			return nil, errors.New("gateway socket already has an active listener")
		}
		// Permission failures are not proof that a listener is stale.
		if !errors.Is(dialErr, os.ErrNotExist) && !errors.Is(dialErr, syscall.ECONNREFUSED) {
			return nil, fmt.Errorf("probe gateway socket: %w", dialErr)
		}
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("remove stale gateway socket: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect gateway socket: %w", err)
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("listen on gateway socket: %w", err)
	}
	if err := os.Chmod(path, 0660); err != nil {
		closeErr := listener.Close()
		return nil, errors.Join(fmt.Errorf("set gateway socket permissions: %w", err), closeErr)
	}
	return listener, nil
}

func ProbeGateway(ctx context.Context, path string) error {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", path)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://gateway/api/v1/health", nil)
	if err != nil {
		return err
	}
	request.Header.Set("X-Forwarded-Proto", "https")
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("probe gateway API: %w", err)
	}
	if err := response.Body.Close(); err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return errors.New("gateway API is not healthy")
	}
	return nil
}
