package mcp

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
)

// maxRequestBytes caps one JSON-RPC request body.
const maxRequestBytes = 16 << 20

// Handler serves the server over HTTP. A client POSTs one JSON-RPC request to
// the handler and reads the JSON response. A notification gets 202 Accepted and
// no body, as the MCP streamable HTTP transport asks.
//
// A request that a web page sends has an Origin header. It is refused unless
// the page is on this computer or in AllowedOrigins: without this check, any
// site open in a browser could reach a server on localhost.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.originAllowed(r.Header.Values("Origin")) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "POST a JSON-RPC request", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBytes+1))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(body) > maxRequestBytes {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return
		}
		s.mu.Lock()
		resp, reply := s.handle(body)
		s.mu.Unlock()
		if !reply {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
}

// originAllowed reports whether a request with these Origin headers may use
// the server. Clients that are not browsers send none.
func (s *Server) originAllowed(origins []string) bool {
	for _, o := range origins {
		if !slices.Contains(s.AllowedOrigins, o) && !loopbackOrigin(o) {
			return false
		}
	}
	return true
}

// loopbackOrigin reports whether an origin is a page served by this computer.
func loopbackOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}
