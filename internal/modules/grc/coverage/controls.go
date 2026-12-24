package coverage

import (
	"time"

	"regia/internal/modules/grc/core"
)

// ---------------------------------------------------------------------
// Viste

// ControlSummary è un controllo nell'elenco.
type ControlSummary struct {
	ID               string     `json:"id"`
	Key              string     `json:"key"`
	Title            string     `json:"title"`
	Phase            string     `json:"phase"`
	Operational      bool       `json:"operational"`
	OwnerID          string     `json:"owner_id"`
	Owner            string     `json:"owner"`
	Frequency        string     `json:"frequency"`
	Kind             string     `json:"kind"`
	Automation       string     `json:"automation"`
	Effectiveness    string     `json:"effectiveness"`
	AssessedAt       *time.Time `json:"assessed_at"`
	Frameworks       []string   `json:"frameworks"`
	Requirements     int        `json:"requirements"`
	ValidEvidence    int        `json:"valid_evidence"`
	ExpiringEvidence int        `json:"expiring_evidence"`
	MissingScopes    int        `json:"missing_scopes"` // perimetri in cui serve e non ha evidenza valida
	NextExpiry       *time.Time `json:"next_expiry"`
	NextReview       *time.Time `json:"next_review"`
	Collectors       []string   `json:"collectors"` // raccolte automatiche a cui è iscritto
}

// Summary riassume un controllo: fase, responsabile, requisiti coperti ed evidenze.
func (m *Model) Summary(c *CtrlModel) ControlSummary {
	cs := ControlSummary{ID: c.ID, Key: c.Key, Title: c.Title, Phase: c.Phase, Operational: c.Operational(), OwnerID: c.OwnerID, Owner: c.Owner,
		Frequency: c.Frequency, Kind: c.Kind, Automation: c.Automation, Effectiveness: c.Effectiveness, AssessedAt: c.AssessedAt,
		Frameworks: []string{}, Requirements: len(c.Reqs), Collectors: c.collectors}
	if cs.Collectors == nil {
		cs.Collectors = []string{}
	}
	for _, r := range c.Reqs {
		if !ContainsStr(cs.Frameworks, r.Fw.Key) {
			cs.Frameworks = append(cs.Frameworks, r.Fw.Key)
		}
	}
	for _, ev := range c.Evidence {
		if !ev.Valid(m.Now) {
			continue
		}
		cs.ValidEvidence++
		if ev.ValidUntil != nil {
			if ev.ValidUntil.Before(m.Notice) {
				cs.ExpiringEvidence++
			}
			if cs.NextExpiry == nil || ev.ValidUntil.Before(*cs.NextExpiry) {
				t := *ev.ValidUntil
				cs.NextExpiry = &t
			}
		}
	}
	if c.AssessedAt != nil {
		t := c.AssessedAt.AddDate(0, 0, core.ValidityDays(c.Frequency, m.Settings))
		cs.NextReview = &t
	}
	if c.Operational() {
		missing := map[string]bool{}
		for _, r := range c.Reqs {
			for _, p := range m.Pairs(r) {
				for _, pc := range p.Controls {
					if pc.C == c && len(pc.Evidence) == 0 {
						missing[p.Scope] = true
					}
				}
			}
		}
		cs.MissingScopes = len(missing)
	}
	return cs
}
