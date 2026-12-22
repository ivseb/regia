package controls

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// Rischio ↔ controlli: nella scheda del rischio i controlli di trattamento (relazione
// «mitigates», dal controllo al rischio) con l'efficacia ufficiale, la proposta del sistema e le
// evidenze, e ciò che ha concretizzato il rischio nel grafo: gli incidenti («materializes») e le
// CVE delle eccezioni sulle vulnerabilità collegate al rischio (vuln_exceptions.risk_element_id).

// RiskControl è un controllo di trattamento del rischio.
type RiskControl struct {
	Key           string     `json:"key"`
	Title         string     `json:"title"`
	Owner         string     `json:"owner"`
	Effectiveness string     `json:"effectiveness"`
	Proposed      string     `json:"proposed"` // proposta in attesa di conferma (effective | partial) o vuota
	ProposalState string     `json:"proposal_state"`
	ValidEvidence int        `json:"valid_evidence"`
	NextExpiry    *time.Time `json:"next_expiry"`
	Operational   bool       `json:"operational"`
	Detail        bool       `json:"detail"` // l'attore vede efficacia ed evidenze
}

// RiskIncident è un incidente che ha concretizzato il rischio.
type RiskIncident struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// RiskCVE è una vulnerabilità accettata (eccezione) collegata al rischio.
type RiskCVE struct {
	CVE         string `json:"cve"`
	Severity    string `json:"severity"`
	Application string `json:"application"`
	Exception   int    `json:"exception"`
	Status      string `json:"status"`
}

// RiskControlsView è la vista per la scheda del rischio.
type RiskControlsView struct {
	Controls  []RiskControl  `json:"controls"`
	Incidents []RiskIncident `json:"incidents"`
	CVEs      []RiskCVE      `json:"cves"`
}

// RiskControls restituisce i controlli di trattamento e i fatti che hanno concretizzato il
// rischio. Chi vede il rischio vede l'elenco; efficacia ed evidenze solo chi legge la conformità.
func (s *Service) RiskControls(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*RiskControlsView, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != "risk" {
		return nil, engine.ErrNotFound
	}
	out := &RiskControlsView{Controls: []RiskControl{}, Incidents: []RiskIncident{}, CVEs: []RiskCVE{}}
	q := grcsql.New(tx)
	controlType := core.ControlType
	ids, err := q.RiskControlIDs(ctx, grcsql.RiskControlIDsParams{ControlType: &controlType, RiskID: &el.ID})
	if err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		m, err := s.LoadModel(ctx, tx)
		if err != nil {
			return nil, err
		}
		detail := core.CanRead(actor)
		for _, id := range ids {
			c := m.Ctrls[id]
			if c == nil {
				continue
			}
			rc := RiskControl{Key: c.Key, Title: c.Title, Owner: c.Owner, Detail: detail}
			if detail {
				sum := m.Summary(c)
				rc.Effectiveness, rc.ValidEvidence, rc.NextExpiry, rc.Operational = c.Effectiveness, sum.ValidEvidence, sum.NextExpiry, c.Operational()
				p, err := s.proposalFor(ctx, tx, actor, m, c)
				if err != nil {
					return nil, err
				}
				rc.ProposalState = p.State
				if p.Pending {
					rc.Proposed = p.Proposed
				}
			}
			out.Controls = append(out.Controls, rc)
		}
	}
	incidents, err := q.RiskIncidents(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range incidents {
		out.Incidents = append(out.Incidents, RiskIncident{Key: sqlval.Deref(r.Ref), Title: r.Title})
	}
	cves, err := q.RiskCVEs(ctx, &el.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range cves {
		out.CVEs = append(out.CVEs, RiskCVE{CVE: sqlval.Deref(r.Cve), Severity: r.Severity, Application: sqlval.Deref(r.Ref),
			Exception: int(r.Number), Status: r.Status})
	}
	return out, nil
}
