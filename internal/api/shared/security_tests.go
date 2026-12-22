package shared

import (
	"regia/internal/modules/sectest"
)

// Sectest è il servizio dei test di sicurezza (per il job di cadenza in cmd/regia).
func (s *State) Sectest() *sectest.Service { return s.SecurityTests }
