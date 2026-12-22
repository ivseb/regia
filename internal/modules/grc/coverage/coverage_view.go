package coverage

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
)

// EvidenceRef è un'evidenza citata nel cruscotto e nel drill-down.
type EvidenceRef struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Kind        string     `json:"kind"`
	Status      string     `json:"status"` // valid | expiring | expired | draft | rejected | revoked
	ValidUntil  *time.Time `json:"valid_until"`
	ValidatedBy string     `json:"validated_by"`
	Derived     bool       `json:"derived"`
	Scope       Scope      `json:"scope"`
	Controls    []string   `json:"controls,omitempty"`
}

// EvRef riassume un'evidenza per le viste che la citano.
func (m *Model) EvRef(ev *EvModel) EvidenceRef {
	st := ev.Status
	if st == "valid" {
		switch {
		case !ev.Valid(m.Now):
			st = "expired"
		case ev.ValidUntil != nil && ev.ValidUntil.Before(m.Notice):
			st = "expiring"
		}
	}
	return EvidenceRef{ID: ev.ID, Key: ev.Key, Title: ev.Title, Kind: ev.Kind, Status: st, ValidUntil: ev.ValidUntil,
		ValidatedBy: ev.ValidatedBy, Derived: ev.Derived, Scope: m.Scopes[ev.Scope]}
}

// ReqRef è un requisito citato nel cruscotto.
type ReqRef struct {
	ID        string `json:"id"`
	Framework string `json:"framework"`
	Ref       string `json:"ref"`
	Title     string `json:"title"`
	Scopes    int    `json:"scopes"`
}

// ControlRef è un controllo citato nel cruscotto.
type ControlRef struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Title    string  `json:"title"`
	Owner    string  `json:"owner"`
	Missing  []Scope `json:"missing"` // perimetri senza evidenza valida
	Expiring int     `json:"expiring"`
}

// ---------------------------------------------------------------------
// Drill-down

// PairView è un requisito in un perimetro, con i controlli e le evidenze.
type PairView struct {
	Scope    Scope             `json:"scope"`
	Status   string            `json:"status"`
	Source   string            `json:"source"`
	Note     string            `json:"note,omitempty"`
	Expiring bool              `json:"expiring"`
	Controls []PairControlView `json:"controls"`
}

// PairControlView è un controllo che lavora su una coppia.
type PairControlView struct {
	ID            string        `json:"id"`
	Key           string        `json:"key"`
	Title         string        `json:"title"`
	Coverage      string        `json:"coverage"`
	Effectiveness string        `json:"effectiveness"`
	Evidence      []EvidenceRef `json:"evidence"`
}

func (m *Model) pairView(p *Pair) PairView {
	pv := PairView{Scope: m.Scopes[p.Scope], Status: p.Status, Source: p.source, Note: p.note, Expiring: p.expiring, Controls: []PairControlView{}}
	for _, pc := range p.Controls {
		v := PairControlView{ID: pc.C.ID, Key: pc.C.Key, Title: pc.C.Title, Coverage: pc.Coverage, Effectiveness: pc.C.Effectiveness, Evidence: []EvidenceRef{}}
		for _, ev := range pc.Evidence {
			v.Evidence = append(v.Evidence, m.EvRef(ev))
		}
		pv.Controls = append(pv.Controls, v)
	}
	return pv
}

// CoverageItem è una voce del catalogo con la sua copertura.
type CoverageItem struct {
	ID         string     `json:"id"`
	Ref        string     `json:"ref"`
	Parent     string     `json:"parent"`
	Kind       string     `json:"kind"`
	Title      string     `json:"title"`
	Summary    string     `json:"summary"`
	Assessable bool       `json:"assessable"`
	Status     string     `json:"status"`
	Counts     Counts     `json:"counts"`
	Controls   int        `json:"controls"`
	Pairs      []PairView `json:"pairs,omitempty"`
}

// FrameworkCoverage è il drill-down di una normativa.
type FrameworkCoverage struct {
	Framework   *FrameworkSummary `json:"framework"`
	Enabled     bool              `json:"enabled"`
	Items       []CoverageItem    `json:"items"`
	Dashboard   *Dashboard        `json:"dashboard"`
	StatusNames map[string]string `json:"status_names"`
}

func (m *Model) itemOf(r *ReqModel, withPairs bool) CoverageItem {
	it := CoverageItem{ID: r.ID, Ref: r.Ref, Parent: r.Parent, Kind: r.Kind, Title: r.Title, Summary: r.Summary, Assessable: r.Assessable}
	ctrls := map[string]bool{}
	for _, mp := range r.Maps {
		ctrls[mp.C.ID] = true
	}
	it.Controls = len(ctrls)
	for _, p := range m.Pairs(r) {
		it.Counts.Add(p)
		if withPairs {
			it.Pairs = append(it.Pairs, m.pairView(p))
		}
	}
	it.Counts.Finish()
	it.Status = it.Counts.Worst()
	if !r.Assessable {
		it.Status = ""
	}
	return it
}

// FrameworkCoverage restituisce la copertura di una normativa voce per voce, con le coppie.
func (s *Service) FrameworkCoverage(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*FrameworkCoverage, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	m, err := s.LoadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, f := range m.Fws {
		if f.Key != key {
			continue
		}
		d := m.DashboardFor(key)
		out := &FrameworkCoverage{Enabled: true, Items: []CoverageItem{}, Dashboard: d, StatusNames: StatusNames}
		if len(d.Frameworks) > 0 {
			out.Framework = &d.Frameworks[0]
		}
		// I totali dei capi e degli articoli con figli sommano le voci sotto.
		items := make([]CoverageItem, 0, len(f.Reqs))
		idx := map[string]int{}
		for _, r := range f.Reqs {
			idx[r.Ref] = len(items)
			items = append(items, m.itemOf(r, true))
		}
		for i := len(items) - 1; i >= 0; i-- {
			it := items[i]
			if it.Parent == "" {
				continue
			}
			if pi, ok := idx[it.Parent]; ok {
				pc := &items[pi].Counts
				pc.Applicable += it.Counts.Applicable
				pc.Covered += it.Counts.Covered
				pc.Partial += it.Counts.Partial
				pc.NoEvidence += it.Counts.NoEvidence
				pc.NoControl += it.Counts.NoControl
				pc.NotApplicable += it.Counts.NotApplicable
				pc.Expiring += it.Counts.Expiring
				pc.wApplicable += it.Counts.wApplicable
				pc.wCovered += it.Counts.wCovered
			}
		}
		for i := range items {
			if !items[i].Assessable {
				items[i].Counts.Finish()
				items[i].Status = items[i].Counts.Worst()
			}
		}
		out.Items = items
		return out, nil
	}
	// Normativa non abilitata: le voci senza copertura.
	fw, err := s.Framework(ctx, tx, actor, key, false)
	if err != nil {
		return nil, err
	}
	out := &FrameworkCoverage{Items: []CoverageItem{}, StatusNames: StatusNames,
		Framework: &FrameworkSummary{Key: fw.Key, Name: fw.Name}}
	if fw.Current != nil {
		out.Framework.Version = fw.Current.Version
	}
	for _, it := range fw.Items {
		out.Items = append(out.Items, CoverageItem{ID: it.ID, Ref: it.Ref, Parent: it.Parent, Kind: it.Kind, Title: it.Title,
			Summary: it.Summary, Assessable: it.Assessable})
	}
	return out, nil
}
