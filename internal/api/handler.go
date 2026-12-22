package api

import (
	"regia/internal/api/shared"
)

// Server collega al mux i servizi inizializzati da New.
type Server struct{ *shared.State }
