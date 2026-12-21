package responsibilities

import (
	"regia/internal/api/shared"
)

// Server collega i gestori dell’area allo stato condiviso dell’istanza HTTP.
type Server struct{ *shared.State }
