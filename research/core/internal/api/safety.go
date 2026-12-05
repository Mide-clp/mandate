package api

import (
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// WithClients gives the server the shared market clients, for the token
// safety check (GET /api/portfolio/assets/{subject}/safety).
func (s *Server) WithClients(svc *clients.Clients) *Server {
	s.clients = svc
	return s
}
