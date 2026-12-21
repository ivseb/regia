package shared

import (
	"regia/internal/modules/demand"
)

// Campaigns è il servizio delle campagne (per il lavoro dei solleciti, avviato da serve.go).
func (s *State) Campaigns() *demand.Campaigns { return s.DemandCampaigns }
