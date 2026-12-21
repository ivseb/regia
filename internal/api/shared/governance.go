package shared

import (
	"regia/internal/modules/governance"
)

// Governance è il servizio degli organi (per i lavori a tempo di cmd/regia).
func (s *State) Governance() *governance.Service { return s.GovernanceService }
