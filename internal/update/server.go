// Package update serves the desktop app's LAN listener. Application updates come from
// GitHub Releases (internal/selfupdate); this listener only carries the AI model transfer.
package update

import "preferans/locales"

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

type Server struct {
	mu         sync.RWMutex
	aiTransfer http.Handler
	httpServer *http.Server
	listener   net.Listener
}

// Start listens on all network interfaces so another device on the trusted home/LAN network
// can reach the AI model transfer endpoint.
func Start(port int) (*Server, error) {
	return StartOn("0.0.0.0", port)
}

// StartOn is Start bound to a specific host address (tests use 127.0.0.1 to avoid firewall prompts).
func StartOn(host string, port int) (*Server, error) {
	if port < 0 || port > 65535 {
		return nil, locales.Errorf("go.internal.update.server.text001", port)
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	s := &Server{listener: listener}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/ai-transfer/") {
			s.mu.RLock()
			transfer := s.aiTransfer
			s.mu.RUnlock()
			if transfer != nil {
				transfer.ServeHTTP(w, r)
				return
			}
		}
		http.NotFound(w, r)
	})
	s.httpServer = &http.Server{Handler: handler}
	go func() { _ = s.httpServer.Serve(listener) }()
	return s, nil
}

func (s *Server) SetAITransfer(handler http.Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.aiTransfer = handler
}

func (s *Server) Close() error {
	if s == nil || s.httpServer == nil {
		return nil
	}
	return s.httpServer.Close()
}

func (s *Server) Addr() string {
	if s == nil || s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}