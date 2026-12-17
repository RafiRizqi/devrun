package doctor

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"
)

// CheckPort verifies whether host:port is "listening" or "free".
func CheckPort(ctx context.Context, host string, port int, expect string) (bool, string) {
	if host == "" {
		host = "127.0.0.1"
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))

	switch expect {
	case "listening":
		dialer := net.Dialer{Timeout: time.Second}
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			return false, fmt.Sprintf("port %s is not listening (%v)", addr, err)
		}
		_ = conn.Close()
		return true, fmt.Sprintf("port %s is listening", addr)

	case "free", "":
		dialer := net.Dialer{Timeout: 300 * time.Millisecond}
		if conn, err := dialer.DialContext(ctx, "tcp", addr); err == nil {
			_ = conn.Close()
			return false, fmt.Sprintf("port %s is already in use", addr)
		}
		ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
		if err != nil {
			return false, fmt.Sprintf("port %s is unavailable (%v)", addr, err)
		}
		_ = ln.Close()
		return true, fmt.Sprintf("port %s is free", addr)

	default:
		return false, fmt.Sprintf("invalid port expectation %q", expect)
	}
}
