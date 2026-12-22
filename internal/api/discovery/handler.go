package discovery

import (
	dai "regia/internal/ai/discovery"
	"regia/internal/api/shared"
)

// Server collega i gestori dell’area allo stato condiviso dell’istanza HTTP.
type Server struct{ *shared.State }

// discoveryAI è l'assistente delle Discovery sui modelli dell'organizzazione.
func (s *Server) discoveryAI() *dai.Assistant { return &dai.Assistant{Models: s.Assistant} }
