package grc

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// FrameworkSummary è la riga di una normativa nel cruscotto.
type FrameworkSummary struct {
	Key                     string `json:"key"`
	Name                    string `json:"name"`
	Version                 string `json:"version"`
	Requirements            int    `json:"requirements"`
	Scopes                  int    `json:"scopes"`
	WithoutControl          int    `json:"without_control"`
	ControlsWithoutEvidence int    `json:"controls_without_evidence"`
	ExpiringEvidence        int    `json:"expiring_evidence"`
	Counts
}

// ScopeSummary è un perimetro (applicazione, processo, entità legale) con le sue normative.
type ScopeSummary struct {
	Scope
	Frameworks []ScopeFramework `json:"frameworks"`
	Counts
	Worst string `json:"worst"`
}

// ScopeFramework è lo stato di una normativa in un perimetro.
type ScopeFramework struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Counts
	Worst string `json:"worst"`
}

// Dashboard è il cruscotto della conformità.
type Dashboard struct {
	Effective      int                `json:"effective_controls"`
	Unassessed     int                `json:"unassessed_controls"`
	GeneratedAt    time.Time          `json:"generated_at"`
	Frameworks     []FrameworkSummary `json:"frameworks"`
	Tenant         Counts             `json:"tenant"`
	Scopes         []ScopeSummary     `json:"scopes"`
	WithoutControl []ReqRef           `json:"without_control"`
	NoEvidence     []ControlRef       `json:"controls_without_evidence"`
	Expiring       []EvidenceRef      `json:"expiring"`
	Controls       int                `json:"controls"`
	ValidEvidence  int                `json:"valid_evidence"`
	Settings       *Settings          `json:"settings"`
	StatusNames    map[string]string  `json:"status_names"`
	CanEdit        bool               `json:"can_edit"`
}

// dashboardAcc raccoglie, durante il calcolo del cruscotto, gli accumuli che servono alle fasi successive.
type dashboardAcc struct {
	m             *model
	d             *Dashboard
	scopeSum      map[string]*ScopeSummary
	scopeFw       map[string]map[string]*ScopeFramework
	missingByCtrl map[string]map[string]bool
	expiringEv    map[string]*EvidenceRef
}

// fwTally tiene i conteggi di una sola normativa mentre se ne scorrono i requisiti.
type fwTally struct {
	scopes   map[string]bool
	ctrlNoEv map[string]bool
	fwExp    map[string]bool
}

// dashboardFor calcola il cruscotto (framework = solo quella normativa).
func (m *model) dashboardFor(framework string) *Dashboard {
	d := &Dashboard{GeneratedAt: m.now, Frameworks: []FrameworkSummary{}, Scopes: []ScopeSummary{}, WithoutControl: []ReqRef{},
		NoEvidence: []ControlRef{}, Expiring: []EvidenceRef{}, Settings: m.settings, StatusNames: StatusNames}
	a := &dashboardAcc{m: m, d: d, scopeSum: map[string]*ScopeSummary{}, scopeFw: map[string]map[string]*ScopeFramework{},
		missingByCtrl: map[string]map[string]bool{}, expiringEv: map[string]*EvidenceRef{}}
	for _, f := range m.fws {
		if framework != "" && f.Key != framework {
			continue
		}
		d.Frameworks = append(d.Frameworks, a.summarizeFramework(f))
	}
	d.Tenant.finish()
	a.collectScopes()
	a.collectControls(framework)
	for _, er := range a.expiringEv {
		d.Expiring = append(d.Expiring, *er)
	}
	sort.Slice(d.Expiring, func(i, j int) bool { return d.Expiring[i].ValidUntil.Before(*d.Expiring[j].ValidUntil) })
	return d
}

// summarizeFramework conta requisiti, perimetri ed evidenze di una normativa e aggiorna gli accumuli del cruscotto.
func (a *dashboardAcc) summarizeFramework(f *fwModel) FrameworkSummary {
	fs := FrameworkSummary{Key: f.Key, Name: f.Name, Version: f.Version}
	t := &fwTally{scopes: map[string]bool{}, ctrlNoEv: map[string]bool{}, fwExp: map[string]bool{}}
	for _, r := range f.reqs {
		if !r.Assessable {
			continue
		}
		fs.Requirements++
		noCtrl := 0
		for _, p := range a.m.pairs(r) {
			noCtrl += a.countPair(f, p, &fs, t)
		}
		if noCtrl > 0 {
			fs.WithoutControl++
			a.d.WithoutControl = append(a.d.WithoutControl, ReqRef{ID: r.ID, Framework: f.Key, Ref: r.Ref, Title: r.Title, Scopes: noCtrl})
		}
	}
	fs.Scopes = len(t.scopes)
	fs.ControlsWithoutEvidence = len(t.ctrlNoEv)
	fs.ExpiringEvidence = len(t.fwExp)
	fs.Counts.finish()
	return fs
}

// countPair somma un legame requisito-perimetro e restituisce 1 se è senza controllo, 0 altrimenti.
func (a *dashboardAcc) countPair(f *fwModel, p *pair, fs *FrameworkSummary, t *fwTally) int {
	fs.Counts.add(p)
	a.d.Tenant.add(p)
	if p.status == StNotApplicable {
		return 0
	}
	t.scopes[p.scope] = true
	noCtrl := 0
	if p.status == StNoControl {
		noCtrl = 1
	}
	a.noteControlEvidence(p, t)
	if p.scope == tenantScope.id() {
		return noCtrl
	}
	ss := a.scopeSum[p.scope]
	if ss == nil {
		ss = &ScopeSummary{Scope: a.m.scopes[p.scope]}
		a.scopeSum[p.scope] = ss
		a.scopeFw[p.scope] = map[string]*ScopeFramework{}
	}
	ss.Counts.add(p)
	sf := a.scopeFw[p.scope][f.Key]
	if sf == nil {
		sf = &ScopeFramework{Key: f.Key, Name: f.Name}
		a.scopeFw[p.scope][f.Key] = sf
	}
	sf.Counts.add(p)
	return noCtrl
}

// noteControlEvidence segna i controlli senza evidenza e le evidenze in scadenza di un legame.
func (a *dashboardAcc) noteControlEvidence(p *pair, t *fwTally) {
	for _, pc := range p.controls {
		if len(pc.evidence) == 0 {
			t.ctrlNoEv[pc.c.ID] = true
			if a.missingByCtrl[pc.c.ID] == nil {
				a.missingByCtrl[pc.c.ID] = map[string]bool{}
			}
			a.missingByCtrl[pc.c.ID][p.scope] = true
		}
		for _, ev := range pc.evidence {
			if ev.ValidUntil != nil && ev.ValidUntil.Before(a.m.notice) {
				t.fwExp[ev.ID] = true
				if a.expiringEv[ev.ID] == nil {
					ref := a.m.evRef(ev)
					a.expiringEv[ev.ID] = &ref
				}
				if er := a.expiringEv[ev.ID]; !containsStr(er.Controls, pc.c.Key) {
					er.Controls = append(er.Controls, pc.c.Key)
				}
			}
		}
	}
}

// collectScopes trasforma gli accumuli per perimetro nell'elenco ordinato del cruscotto.
func (a *dashboardAcc) collectScopes() {
	d := a.d
	for sid, ss := range a.scopeSum {
		ss.Frameworks = []ScopeFramework{}
		for _, f := range a.m.fws {
			if sf := a.scopeFw[sid][f.Key]; sf != nil {
				sf.Counts.finish()
				sf.Worst = sf.Counts.Worst()
				ss.Frameworks = append(ss.Frameworks, *sf)
			}
		}
		ss.Counts.finish()
		ss.Worst = ss.Counts.Worst()
		d.Scopes = append(d.Scopes, *ss)
	}
	sort.Slice(d.Scopes, func(i, j int) bool {
		if d.Scopes[i].Kind != d.Scopes[j].Kind {
			return d.Scopes[i].Kind < d.Scopes[j].Kind
		}
		return d.Scopes[i].Key < d.Scopes[j].Key
	})
}

// collectControls conta i controlli operativi e le evidenze valide (solo a livello di organizzazione) ed elenca quelli senza evidenza.
func (a *dashboardAcc) collectControls(framework string) {
	d, m := a.d, a.m
	for _, c := range m.ctrlOrder {
		if !c.operational() {
			continue
		}
		if framework == "" {
			d.Controls++
			switch c.Effectiveness {
			case "effective":
				d.Effective++
			case "not_assessed":
				d.Unassessed++
			}
		}
		if miss := a.missingByCtrl[c.ID]; len(miss) > 0 {
			cr := ControlRef{ID: c.ID, Key: c.Key, Title: c.Title, Owner: c.Owner, Missing: []Scope{}}
			for sid := range miss {
				cr.Missing = append(cr.Missing, m.scopes[sid])
			}
			sort.Slice(cr.Missing, func(i, j int) bool { return cr.Missing[i].Key < cr.Missing[j].Key })
			d.NoEvidence = append(d.NoEvidence, cr)
		}
		if framework == "" {
			for _, ev := range c.evidence {
				if ev.valid(m.now) {
					d.ValidEvidence++
				}
			}
		}
	}
}

// Dashboard calcola il cruscotto della conformità.
func (s *Service) Dashboard(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Dashboard, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	m, err := s.loadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	d := m.dashboardFor("")
	d.CanEdit = actor.Has(PermAdmin)
	return d, nil
}
