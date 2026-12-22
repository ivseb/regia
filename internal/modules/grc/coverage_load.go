package grc

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// loadModel legge in una volta normative abilitate, requisiti, applicabilità, controlli ed
// evidenze del tenant.
func (s *Service) loadModel(ctx context.Context, tx pgx.Tx) (*model, error) {
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	m := &model{now: now, notice: now.AddDate(0, 0, st.ExpiryNoticeDays), settings: st,
		reqs: map[string]*reqModel{}, ctrls: map[string]*ctrlModel{}, scopes: map[string]Scope{tenantScope.id(): tenantScope}}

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
			if r := m.reqs[id]; r != nil {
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
	m.weights = map[string]int{}
	apps, err := q.ApplicationCriticalities(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		if w, ok := criticalityWeight[a.Criticality]; ok {
			m.weights["application:"+a.ElementID] = w
		}
	}
	return m, nil
}

func (m *model) loadFrameworks(ctx context.Context, q *grcsql.Queries) ([]string, map[string]*fwModel, error) {
	rows, err := q.ActiveFrameworks(ctx)
	if err != nil {
		return nil, nil, err
	}
	byVersion := map[string]*fwModel{}
	var versions []string
	for _, row := range rows {
		f := &fwModel{ID: row.FrameworkID, Key: row.Key, Name: row.Name, VersionID: row.VersionID, Version: row.Version}
		m.fws = append(m.fws, f)
		byVersion[f.VersionID] = f
		versions = append(versions, f.VersionID)
	}
	return versions, byVersion, nil
}

func (m *model) loadRequirements(ctx context.Context, q *grcsql.Queries, versions []string, byVersion map[string]*fwModel) error {
	rows, err := q.VersionRequirements(ctx, versions)
	if err != nil {
		return err
	}
	for _, row := range rows {
		r := &reqModel{ID: row.ID, Ref: row.Ref, Title: row.Title, Kind: row.Kind, Summary: row.Summary, Parent: row.Parent, Assessable: row.Assessable}
		r.fw = byVersion[row.VersionID]
		r.fw.reqs = append(r.fw.reqs, r)
		m.reqs[r.ID] = r
	}
	return nil
}

// loadControls legge i controlli (anche in bozza o dismessi: il dettaglio li mostra; la
// copertura no) e i requisiti che coprono.
func (m *model) loadControls(ctx context.Context, q *grcsql.Queries) error {
	rows, err := q.ModelControls(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		c := &ctrlModel{ID: row.ID, Key: sqlval.Deref(row.Ref), Title: row.Title, Phase: row.Phase, PhaseCat: row.PhaseCategory, OwnerID: row.OwnerID,
			Owner: row.Owner, Frequency: row.Frequency, Effectiveness: row.Effectiveness, Kind: row.ControlKind, Automation: row.Automation,
			AssessedAt: row.AssessedAt, collectors: row.Collectors}
		m.ctrls[c.ID] = c
		m.ctrlOrder = append(m.ctrlOrder, c)
	}
	pairs, err := q.ControlRequirementPairs(ctx)
	if err != nil {
		return err
	}
	for _, p := range pairs {
		c, r := m.ctrls[p.ControlElementID], m.reqs[p.RequirementID]
		if c != nil && r != nil {
			r.maps = append(r.maps, ctrlMap{c: c, coverage: p.Coverage})
			c.reqs = append(c.reqs, r)
		}
	}
	return nil
}

// loadApplicability legge l'applicabilità di requisiti e controlli, con i nomi dei perimetri.
func (m *model) loadApplicability(ctx context.Context, q *grcsql.Queries) error {
	rows, err := q.ApplicabilityRows(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		sc := tenantScope
		if row.Target != nil {
			sc = Scope{Kind: sqlval.Deref(row.ScopeKind), ID: *row.Target, Key: row.TargetKey, Name: row.TargetName}
		}
		m.scopes[sc.id()] = sc
		ar := applRow{scope: sc.id(), status: row.Status, rule: row.Rule, justification: row.Justification, decidedBy: row.DecidedBy, decidedAt: row.DecidedAt}
		subject := sqlval.Deref(row.Subject)
		if r := m.reqs[subject]; r != nil {
			r.rows = append(r.rows, ar)
		} else if c := m.ctrls[subject]; c != nil {
			c.rows = append(c.rows, ar)
		}
	}
	return nil
}

// loadEvidence legge le evidenze dei controlli e le verifiche dei requisiti di progetto che
// valgono come evidenze.
func (s *Service) loadEvidence(ctx context.Context, tx pgx.Tx, m *model) error {
	q := grcsql.New(tx)
	rows, err := q.ControlEvidenceRows(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		ev := &evModel{ID: row.ID, Key: sqlval.Deref(row.Ref), Title: row.Title, Kind: row.Kind, Collector: row.Collector, Status: row.Status,
			ValidFrom: row.ValidFrom, ValidUntil: row.ValidUntil, ValidatedBy: row.ValidatedBy, ValidatedAt: row.ValidatedAt, Signature: row.Signature}
		sc := tenantScope
		if row.Target != nil {
			sc = Scope{Kind: row.ScopeKind, ID: *row.Target, Key: row.TargetKey, Name: row.TargetName}
		}
		m.scopes[sc.id()] = sc
		ev.Scope = sc.id()
		if c := m.ctrls[row.ControlElementID]; c != nil {
			c.evidence = append(c.evidence, ev)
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
	for _, c := range m.ctrlOrder {
		seen := map[string]bool{}
		for _, r := range c.reqs {
			for _, v := range byRef[r.fw.Key+":"+r.Ref] {
				if seen[v.id] {
					continue
				}
				seen[v.id] = true
				sc := Scope{Kind: "application", ID: v.app, Key: v.appKey, Name: v.appName}
				m.scopes[sc.id()] = sc
				until := v.at.AddDate(0, 0, validityDays(c.Frequency, m.settings))
				at := v.at
				c.evidence = append(c.evidence, &evModel{ID: v.id, Key: v.key, Title: "Verifica: " + v.title, Kind: CollectorVerification,
					Collector: CollectorVerification, Status: "valid", Scope: sc.id(), ValidFrom: v.at, ValidUntil: &until,
					ValidatedBy: v.by, ValidatedAt: &at, Signature: v.sig, Derived: true, SourceKey: v.key})
			}
		}
	}
	return nil
}
