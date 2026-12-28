package gtfparser

import (
	"net/url"
	"strconv"
	"strings"
)

// pastedAddress reads a pasted game address for /connect and /addworld, which TinyFugue does not have:
// telnet://host[:port], telnets://host[:port] (TLS), and ws://, wss://, http://, https:// (a WebSocket). For a
// WebSocket, host is the whole address (the program connects to it), with http and https written as ws and wss.
func pastedAddress(s string) (host, port string, ssl, ok bool) {
	if !strings.Contains(s, "://") {
		return "", "", false, false
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return "", "", false, false
	}
	def, socket := "", false
	switch strings.ToLower(u.Scheme) {
	case "telnet":
		u.Scheme, def = "telnet", "23"
	case "telnets", "tls", "ssl":
		def, ssl = "992", true
	case "ws", "http":
		u.Scheme, def, socket = "ws", "80", true
	case "wss", "https":
		u.Scheme, def, socket = "wss", "443", true
	default:
		return "", "", false, false
	}
	host, port = u.Hostname(), u.Port()
	if port == "" {
		port = def
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", "", false, false
	}
	if socket {
		u.User = nil
		host = u.String()
	}
	return host, port, ssl, true
}

// expandAddress writes a pasted address in /addworld's arguments (name [char pass] address [file]) as the host
// and port it stands for; ssl reports that it asks for TLS.
func expandAddress(f []string) ([]string, bool) {
	for _, i := range []int{1, 3} {
		if i >= len(f) || len(f) > i+2 {
			continue
		}
		if host, port, ssl, ok := pastedAddress(f[i]); ok {
			out := append(append(append([]string{}, f[:i]...), host, port), f[i+1:]...)
			return out, ssl
		}
	}
	return f, false
}
