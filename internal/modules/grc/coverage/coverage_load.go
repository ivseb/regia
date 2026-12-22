package coverage

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// LoadModel legge in una volta normative abilitate, requisiti, applicabilità, controlli ed
// evidenze del tenant.
func (s *Service) LoadModel(ctx context.Context, tx pgx.Tx) (*Model, error) {
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	m := &Model{Now: now, Notice: now.AddDate(0, 0, st.ExpiryNoticeDays), Settings: st,
		Reqs: map[string]*ReqModel{}, Ctrls: map[string]*CtrlModel{}, Scopes: map[string]Scope{TenantScope.Id(): TenantScope}}

	q := grcsql.New(tx)
	versions, byVersion, err := m.loadFrameworks(ctx, q)
	if err != nil {
		return nil, err
	}
	if err := m.loadRequirements(ctx, q, versions, byVersion); err != nil {
		return nil, err
	}
	rules, err := s.loadRules(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, rl := range rules {
		if rl.inactive {
			continue
		}
		for _, id := range rl.reqIDs {
			if r := m.Reqs[id]; r != nil {
				r.ruled = true
			}
		}
	}
	if err := m.loadControls(ctx, q); err != nil {
		return nil, err
	}
	if err := m.loadApplicability(ctx, q); err != nil {
		return nil, err
	}
	if err := s.loadEvidence(ctx, tx, m); err != nil {
		return nil, err
	}
	// Peso dei perimetri: la criticità dell'applicazione.
	m.Weights = map[string]int{}
	apps, err := q.ApplicationCriticalities(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		if w, ok := CriticalityWeight[a.Criticality]; ok {
			m.Weights["application:"+a.ElementID] = w
		}
	}
	return m, nil
}

func (m *Model) loadFrameworks(ctx context.Context, q *grcsql.Queries) ([]string, map[string]*FwModel, error) {
	rows, err := q.ActiveFrameworks(ctx)
	if err != nil {
		return nil, nil, err
	}
	byVersion := map[string]*FwModel{}
	var versions []string
	for _, row := range rows {
		f := &FwModel{ID: row.FrameworkID, Key: row.Key, Name: row.Name, VersionID: row.VersionID, Version: row.Version}
		m.Fws = append(m.Fws, f)
		byVersion[f.VersionID] = f
		versions = append(versions, f.VersionID)
	}
	return versions, byVersion, nil
}

func (m *Model) loadRequirements(ctx context.Context, q *grcsql.Queries, versions []string, byVersion map[string]*FwModel) error {
	rows, err := q.VersionRequirements(ctx, versions)
	if err != nil {
		return err
	}
	for _, row := range rows {
		r := &ReqModel{ID: row.ID, Ref: row.Ref, Title: row.Title, Kind: row.Kind, Summary: row.Summary, Parent: row.Parent, Assessable: row.Assessable}
		r.Fw = byVersion[row.VersionID]
		r.Fw.Reqs = append(r.Fw.Reqs, r)
		m.Reqs[r.ID] = r
	}
	return nil
}

// loadControls legge i controlli (anche in bozza o dismessi: il dettaglio li mostra; la
// copertura no) e i requisiti che coprono.
func (m *Model) loadControls(ctx context.Context, q *grcsql.Queries) error {
	rows, err := q.ModelControls(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		c := &CtrlModel{ID: row.ID, Key: sqlval.Deref(row.Ref), Title: row.Title, Phase: row.Phase, PhaseCat: row.PhaseCategory, OwnerID: row.OwnerID,
			Owner: row.Owner, Frequency: row.Frequency, Effectiveness: row.Effectiveness, Kind: row.ControlKind, Automation: row.Automation,
			AssessedAt: row.AssessedAt, collectors: row.Collectors}
		m.Ctrls[c.ID] = c
		m.CtrlOrder = append(m.CtrlOrder, c)
	}
	pairs, err := q.ControlRequirementPairs(ctx)
	if err != nil {
		return err
	}
	for _, p := range pairs {
		c, r := m.Ctrls[p.ControlElementID], m.Reqs[p.RequirementID]
		if c != nil && r != nil {
			r.Maps = append(r.Maps, CtrlMap{C: c, Coverage: p.Coverage})
			c.Reqs = append(c.Reqs, r)
		}
	}
	return nil
}

// loadApplicability legge l'applicabilità di requisiti e controlli, con i nomi dei perimetri.
func (m *Model) loadApplicability(ctx context.Context, q *grcsql.Queries) error {
	rows, err := q.ApplicabilityRows(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		sc := TenantScope
		if row.Target != nil {
			sc = Scope{Kind: sqlval.Deref(row.ScopeKind), ID: *row.Target, Key: row.TargetKey, Name: row.TargetName}
		}
		m.Scopes[sc.Id()] = sc
		ar := ApplRow{Scope: sc.Id(), Status: row.Status, rule: row.Rule, justification: row.Justification, decidedBy: row.DecidedBy, decidedAt: row.DecidedAt}
		subject := sqlval.Deref(row.Subject)
		if r := m.Reqs[subject]; r != nil {
			r.Rows = append(r.Rows, ar)
		} else if c := m.Ctrls[subject]; c != nil {
			c.Rows = append(c.Rows, ar)
		}
	}
	return nil
}

// loadEvidence legge le evidenze dei controlli e le verifiche dei requisiti di progetto che
// valgono come evidenze.
func (s *Service) loadEvidence(ctx context.Context, tx pgx.Tx, m *Model) error {
	q := grcsql.New(tx)
	rows, err := q.ControlEvidenceRows(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		ev := &EvModel{ID: row.ID, Key: sqlval.Deref(row.Ref), Title: row.Title, Kind: row.Kind, Collector: row.Collector, Status: row.Status,
			ValidFrom: row.ValidFrom, ValidUntil: row.ValidUntil, ValidatedBy: row.ValidatedBy, ValidatedAt: row.ValidatedAt, Signature: row.Signature}
		sc := TenantScope
		if row.Target != nil {
			sc = Scope{Kind: row.ScopeKind, ID: *row.Target, Key: row.TargetKey, Name: row.TargetName}
		}
		m.Scopes[sc.Id()] = sc
		ev.Scope = sc.Id()
		if c := m.Ctrls[row.ControlElementID]; c != nil {
			c.Evidence = append(c.Evidence, ev)
		}
	}

	// Verifiche dei requisiti di progetto collegati a un requisito normativo, a mano
	// (grc_requirement_links) o dalla voce del catalogo dei requisiti ("regulatory").
	links, err := q.VerifiedRequirementLinks(ctx)
	if err != nil {
		return err
	}
	byRef := map[string][]verif{}
	for _, l := range links {
		v := verif{id: l.ID, key: sqlval.Deref(l.Key), title: l.Title, app: l.App, appKey: l.AppKey, appName: l.AppName, by: l.VerifiedBy, sig: l.Signature, at: l.VerifiedAt}
		k := l.Fk + ":" + l.Ref
		if !containsVerif(byRef[k], v.id) {
			byRef[k] = append(byRef[k], v)
		}
	}
	if len(byRef) == 0 {
		return nil
	}
	for _, c := range m.CtrlOrder {
		seen := map[string]bool{}
		for _, r := range c.Reqs {
			for _, v := range byRef[r.Fw.Key+":"+r.Ref] {
				if seen[v.id] {
					continue
				}
				seen[v.id] = true
				sc := Scope{Kind: "application", ID: v.app, Key: v.appKey, Name: v.appName}
				m.Scopes[sc.Id()] = sc
				until := v.at.AddDate(0, 0, core.ValidityDays(c.Frequency, m.Settings))
				at := v.at
				c.Evidence = append(c.Evidence, &EvModel{ID: v.id, Key: v.key, Title: "Verifica: " + v.title, Kind: core.CollectorVerification,
					Collector: core.CollectorVerification, Status: "valid", Scope: sc.Id(), ValidFrom: v.at, ValidUntil: &until,
					ValidatedBy: v.by, ValidatedAt: &at, Signature: v.sig, Derived: true, SourceKey: v.key})
			}
		}
	}
	return nil
}
