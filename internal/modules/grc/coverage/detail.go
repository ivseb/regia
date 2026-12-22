package coverage

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/catalog"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
)

// DecisionView è una riga di applicabilità di un requisito o di un controllo.
type DecisionView struct {
	Scope         Scope     `json:"scope"`
	Status        string    `json:"status"`
	Rule          string    `json:"rule,omitempty"`
	Justification string    `json:"justification"`
	DecidedBy     string    `json:"decided_by"`
	DecidedAt     time.Time `json:"decided_at"`
}

// Decisions racconta le decisioni di applicabilità di un requisito o di un controllo, perimetro per perimetro.
func (m *Model) Decisions(rows []ApplRow) []DecisionView {
	out := []DecisionView{}
	for _, r := range rows {
		out = append(out, DecisionView{Scope: m.Scopes[r.Scope], Status: r.Status, Rule: r.rule, Justification: r.justification,
			DecidedBy: r.decidedBy, DecidedAt: r.decidedAt})
	}
	return out
}

// ControlBrief è un controllo collegato a un requisito.
type ControlBrief struct {
	ID            string `json:"id"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	Phase         string `json:"phase"`
	Operational   bool   `json:"operational"`
	Coverage      string `json:"coverage"`
	Effectiveness string `json:"effectiveness"`
	Owner         string `json:"owner"`
}

// RequirementDetail è il drill-down di un requisito normativo.
type RequirementDetail struct {
	CoverageItem
	Framework FrameworkSummary      `json:"framework"`
	Enabled   bool                  `json:"enabled"`
	Mappings  []catalog.MappingView `json:"mappings"`
	Decisions []DecisionView        `json:"decisions"`
	Rules     []string              `json:"rules"`
	Controls  []ControlBrief        `json:"mapped_controls"`
	CanEdit   bool                  `json:"can_edit"`
}

// Requirement restituisce un requisito normativo con perimetri, controlli ed evidenze.
func (s *Service) Requirement(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*RequirementDetail, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	if !core.UuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	m, err := s.LoadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	d := &RequirementDetail{Mappings: []catalog.MappingView{}, Decisions: []DecisionView{}, Rules: []string{}, Controls: []ControlBrief{},
		CanEdit: actor.Has(core.PermAdmin)}
	if r := m.Reqs[id]; r != nil {
		d.CoverageItem = m.itemOf(r, true)
		d.Framework = FrameworkSummary{Key: r.Fw.Key, Name: r.Fw.Name, Version: r.Fw.Version}
		d.Enabled = true
		d.Decisions = m.Decisions(r.Rows)
		for _, mp := range r.Maps {
			d.Controls = append(d.Controls, ControlBrief{ID: mp.C.ID, Key: mp.C.Key, Title: mp.C.Title, Phase: mp.C.Phase,
				Operational: mp.C.Operational(), Coverage: mp.Coverage, Effectiveness: mp.C.Effectiveness, Owner: mp.C.Owner})
		}
	} else {
		row, err := grcsql.New(tx).RequirementDetailRow(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		d.ID, d.Ref, d.Parent, d.Kind, d.Title, d.Summary, d.Assessable = row.ID, row.Ref, row.Parent, row.Kind, row.Title, row.Summary, row.Assessable
		d.Framework.Key, d.Framework.Name, d.Framework.Version = row.FrameworkKey, row.FrameworkName, row.FrameworkVersion
	}
	rules, err := s.loadRules(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, rl := range rules {
		for _, rid := range rl.reqIDs {
			if rid == id {
				d.Rules = append(d.Rules, rl.in.Key)
			}
		}
	}
	all, err := s.Mappings(ctx, tx, actor, d.Framework.Key)
	if err != nil {
		return nil, err
	}
	for _, mv := range all {
		if mv.FromID == id || mv.ToID == id {
			d.Mappings = append(d.Mappings, mv)
		}
	}
	return d, nil
}

// ScopeItem è un requisito nel perimetro.
type ScopeItem struct {
	ID    string `json:"id"`
	Ref   string `json:"ref"`
	Title string `json:"title"`
	PairView
}

// ScopeFrameworkDetail è una normativa in un perimetro, requisito per requisito.
type ScopeFrameworkDetail struct {
	Key   string      `json:"key"`
	Name  string      `json:"name"`
	Worst string      `json:"worst"`
	Items []ScopeItem `json:"items"`
	Counts
}

// ScopeCompliance è la conformità di un perimetro (di solito un'applicazione).
type ScopeCompliance struct {
	Scope      Scope                  `json:"scope"`
	Frameworks []ScopeFrameworkDetail `json:"frameworks"`
	Counts     Counts                 `json:"counts"`
	// Tenant: requisiti che valgono per tutta l'organizzazione (e quindi anche qui).
	Tenant      Counts            `json:"tenant"`
	StatusNames map[string]string `json:"status_names"`
}

// ScopeCompliance restituisce a quali normative è soggetto il perimetro e con che stato.
func (s *Service) ScopeCompliance(ctx context.Context, tx pgx.Tx, actor engine.Actor, kind, target string) (*ScopeCompliance, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	sc, err := s.ResolveScope(ctx, tx, kind, target)
	if err != nil {
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	m, err := s.LoadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &ScopeCompliance{Scope: sc, Frameworks: []ScopeFrameworkDetail{}, StatusNames: StatusNames}
	for _, f := range m.Fws {
		fd := ScopeFrameworkDetail{Key: f.Key, Name: f.Name, Items: []ScopeItem{}}
		for _, r := range f.Reqs {
			for _, p := range m.Pairs(r) {
				switch p.Scope {
				case sc.Id():
					fd.Counts.Add(p)
					out.Counts.Add(p)
					fd.Items = append(fd.Items, ScopeItem{ID: r.ID, Ref: r.Ref, Title: r.Title, PairView: m.pairView(p)})
				case TenantScope.Id():
					out.Tenant.Add(p)
				}
			}
		}
		if len(fd.Items) > 0 {
			fd.Counts.Finish()
			fd.Worst = fd.Counts.Worst()
			out.Frameworks = append(out.Frameworks, fd)
		}
	}
	out.Counts.Finish()
	out.Tenant.Finish()
	return out, nil
}
