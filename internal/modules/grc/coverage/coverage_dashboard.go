package coverage

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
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
	Settings       *core.Settings     `json:"settings"`
	StatusNames    map[string]string  `json:"status_names"`
	CanEdit        bool               `json:"can_edit"`
}

// dashboardAcc raccoglie, durante il calcolo del cruscotto, gli accumuli che servono alle fasi successive.
type dashboardAcc struct {
	m             *Model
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

// DashboardFor calcola il cruscotto (framework = solo quella normativa).
func (m *Model) DashboardFor(framework string) *Dashboard {
	d := &Dashboard{GeneratedAt: m.Now, Frameworks: []FrameworkSummary{}, Scopes: []ScopeSummary{}, WithoutControl: []ReqRef{},
		NoEvidence: []ControlRef{}, Expiring: []EvidenceRef{}, Settings: m.Settings, StatusNames: StatusNames}
	a := &dashboardAcc{m: m, d: d, scopeSum: map[string]*ScopeSummary{}, scopeFw: map[string]map[string]*ScopeFramework{},
		missingByCtrl: map[string]map[string]bool{}, expiringEv: map[string]*EvidenceRef{}}
	for _, f := range m.Fws {
		if framework != "" && f.Key != framework {
			continue
		}
		d.Frameworks = append(d.Frameworks, a.summarizeFramework(f))
	}
	d.Tenant.Finish()
	a.collectScopes()
	a.collectControls(framework)
	for _, er := range a.expiringEv {
		d.Expiring = append(d.Expiring, *er)
	}
	sort.Slice(d.Expiring, func(i, j int) bool { return d.Expiring[i].ValidUntil.Before(*d.Expiring[j].ValidUntil) })
	return d
}

// summarizeFramework conta requisiti, perimetri ed evidenze di una normativa e aggiorna gli accumuli del cruscotto.
func (a *dashboardAcc) summarizeFramework(f *FwModel) FrameworkSummary {
	fs := FrameworkSummary{Key: f.Key, Name: f.Name, Version: f.Version}
	t := &fwTally{scopes: map[string]bool{}, ctrlNoEv: map[string]bool{}, fwExp: map[string]bool{}}
	for _, r := range f.Reqs {
		if !r.Assessable {
			continue
		}
		fs.Requirements++
		noCtrl := 0
		for _, p := range a.m.Pairs(r) {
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
	fs.Counts.Finish()
	return fs
}

// countPair somma un legame requisito-perimetro e restituisce 1 se è senza controllo, 0 altrimenti.
func (a *dashboardAcc) countPair(f *FwModel, p *Pair, fs *FrameworkSummary, t *fwTally) int {
	fs.Counts.Add(p)
	a.d.Tenant.Add(p)
	if p.Status == StNotApplicable {
		return 0
	}
	t.scopes[p.Scope] = true
	noCtrl := 0
	if p.Status == StNoControl {
		noCtrl = 1
	}
	a.noteControlEvidence(p, t)
	if p.Scope == TenantScope.Id() {
		return noCtrl
	}
	ss := a.scopeSum[p.Scope]
	if ss == nil {
		ss = &ScopeSummary{Scope: a.m.Scopes[p.Scope]}
		a.scopeSum[p.Scope] = ss
		a.scopeFw[p.Scope] = map[string]*ScopeFramework{}
	}
	ss.Counts.Add(p)
	sf := a.scopeFw[p.Scope][f.Key]
	if sf == nil {
		sf = &ScopeFramework{Key: f.Key, Name: f.Name}
		a.scopeFw[p.Scope][f.Key] = sf
	}
	sf.Counts.Add(p)
	return noCtrl
}

// noteControlEvidence segna i controlli senza evidenza e le evidenze in scadenza di un legame.
func (a *dashboardAcc) noteControlEvidence(p *Pair, t *fwTally) {
	for _, pc := range p.Controls {
		if len(pc.Evidence) == 0 {
			t.ctrlNoEv[pc.C.ID] = true
			if a.missingByCtrl[pc.C.ID] == nil {
				a.missingByCtrl[pc.C.ID] = map[string]bool{}
			}
			a.missingByCtrl[pc.C.ID][p.Scope] = true
		}
		for _, ev := range pc.Evidence {
			if ev.ValidUntil != nil && ev.ValidUntil.Before(a.m.Notice) {
				t.fwExp[ev.ID] = true
				if a.expiringEv[ev.ID] == nil {
					ref := a.m.EvRef(ev)
					a.expiringEv[ev.ID] = &ref
				}
				if er := a.expiringEv[ev.ID]; !ContainsStr(er.Controls, pc.C.Key) {
					er.Controls = append(er.Controls, pc.C.Key)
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
		for _, f := range a.m.Fws {
			if sf := a.scopeFw[sid][f.Key]; sf != nil {
				sf.Counts.Finish()
				sf.Worst = sf.Counts.Worst()
				ss.Frameworks = append(ss.Frameworks, *sf)
			}
		}
		ss.Counts.Finish()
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
	for _, c := range m.CtrlOrder {
		if !c.Operational() {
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
				cr.Missing = append(cr.Missing, m.Scopes[sid])
			}
			sort.Slice(cr.Missing, func(i, j int) bool { return cr.Missing[i].Key < cr.Missing[j].Key })
			d.NoEvidence = append(d.NoEvidence, cr)
		}
		if framework == "" {
			for _, ev := range c.Evidence {
				if ev.Valid(m.Now) {
					d.ValidEvidence++
				}
			}
		}
	}
}

// Dashboard calcola il cruscotto della conformità.
func (s *Service) Dashboard(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Dashboard, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	m, err := s.LoadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	d := m.DashboardFor("")
	d.CanEdit = actor.Has(core.PermAdmin)
	return d, nil
}
