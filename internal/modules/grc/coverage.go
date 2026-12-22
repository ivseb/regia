package grc

import (
	"time"
)

// Copertura. Per ogni requisito valutabile di una normativa abilitata e per ogni perimetro
// in cui si applica (una "coppia"), lo stato è:
//   - covered: un controllo in esercizio che vale nel perimetro, con copertura piena ed
//     efficacia non negativa, ha un'evidenza valida (del perimetro o di tutto il tenant);
//   - partial: c'è un'evidenza valida, ma la copertura è parziale o l'efficacia parziale o
//     insufficiente;
//   - no_evidence: ci sono controlli ma nessuna evidenza valida;
//   - no_control: nessun controllo in esercizio copre il requisito nel perimetro;
//   - not_applicable: deciso a mano, con motivazione.
// La percentuale di copertura è covered / coppie applicabili. Le evidenze valgono una volta
// sola per tutti i requisiti, di tutte le normative, dei controlli a cui sono collegate.

// Stati di copertura, dal migliore al peggiore.
const (
	StCovered       = "covered"
	StPartial       = "partial"
	StNoEvidence    = "no_evidence"
	StNoControl     = "no_control"
	StNotApplicable = "not_applicable"
)

// StatusNames sono i nomi italiani degli stati di copertura.
var StatusNames = map[string]string{StCovered: "coperto", StPartial: "parziale", StNoEvidence: "senza evidenza valida",
	StNoControl: "senza controllo", StNotApplicable: "non applicabile"}

var statusRank = map[string]int{StCovered: 0, StPartial: 1, StNoEvidence: 2, StNoControl: 3, StNotApplicable: -1}

type fwModel struct {
	ID, Key, Name, VersionID, Version string
	reqs                              []*reqModel
}

type applRow struct {
	scope         string
	status        string
	rule          string
	justification string
	decidedBy     string
	decidedAt     time.Time
}

type ctrlMap struct {
	c        *ctrlModel
	coverage string
}

type reqModel struct {
	ID, Ref, Title, Kind, Summary, Parent string
	Assessable                            bool
	fw                                    *fwModel
	ruled                                 bool
	rows                                  []applRow
	maps                                  []ctrlMap
}

type ctrlModel struct {
	ID, Key, Title, Phase, PhaseCat            string
	OwnerID, Owner                             string
	Frequency, Effectiveness, Kind, Automation string
	AssessedAt                                 *time.Time
	collectors                                 []string
	rows                                       []applRow
	evidence                                   []*evModel
	reqs                                       []*reqModel
}

func (c *ctrlModel) operational() bool { return c.PhaseCat == "in_progress" }

// applies dice se il controllo vale nel perimetro: ovunque se non ha righe di applicabilità,
// altrimenti dove c'è una riga applicabile (o una del tenant), mai dove è non applicabile.
func (c *ctrlModel) applies(scope string) bool {
	if len(c.rows) == 0 {
		return true
	}
	tenant := false
	for _, r := range c.rows {
		if r.scope == scope {
			return r.status != "not_applicable"
		}
		if r.scope == tenantScope.id() && r.status != "not_applicable" {
			tenant = true
		}
	}
	return tenant
}

type evModel struct {
	ID, Key, Title, Kind, Collector, Status string
	Scope                                   string
	ValidFrom                               time.Time
	ValidUntil                              *time.Time
	ValidatedBy                             string
	ValidatedAt                             *time.Time
	Signature                               string
	Derived                                 bool // verifica di un requisito di progetto
	SourceKey                               string
}

func (e *evModel) valid(now time.Time) bool {
	return e.Status == "valid" && !e.ValidFrom.After(now) && (e.ValidUntil == nil || e.ValidUntil.After(now))
}

type model struct {
	now, notice time.Time
	settings    *Settings
	fws         []*fwModel
	reqs        map[string]*reqModel
	ctrls       map[string]*ctrlModel
	ctrlOrder   []*ctrlModel
	scopes      map[string]Scope
	// weights: peso del perimetro per la copertura pesata (applicazioni per criticità).
	weights map[string]int
}

// Pesi della copertura pesata: un'applicazione critica conta quattro volte una a bassa
// criticità; il tenant, le entità legali, i processi e le applicazioni senza criticità valgono
// come una media.
var criticalityWeight = map[string]int{"critical": 4, "high": 3, "medium": 2, "low": 1}

const defaultScopeWeight = 2

func (m *model) weight(scope string) int {
	if w, ok := m.weights[scope]; ok {
		return w
	}
	return defaultScopeWeight
}

type verif struct {
	id, key, title, app, appKey, appName, by, sig string
	at                                            time.Time
}

func containsVerif(vs []verif, id string) bool {
	for _, v := range vs {
		if v.id == id {
			return true
		}
	}
	return false
}

// pair è un requisito in un perimetro.
type pair struct {
	req      *reqModel
	scope    string
	status   string
	source   string // "tenant" (implicito), "rule:<chiave>", "manual"
	note     string
	controls []pairControl
	expiring bool
	weight   int
}

type pairControl struct {
	c        *ctrlModel
	coverage string
	evidence []*evModel
}

// pairs calcola le coppie di un requisito.
func (m *model) pairs(r *reqModel) []*pair {
	if !r.Assessable {
		return nil
	}
	type slot struct {
		row    applRow
		manual bool
	}
	slots := map[string]slot{}
	order := []string{}
	for _, row := range r.rows {
		manual := row.rule == ""
		if old, ok := slots[row.scope]; ok && old.manual && !manual {
			continue
		}
		if _, ok := slots[row.scope]; !ok {
			order = append(order, row.scope)
		}
		slots[row.scope] = slot{row, manual}
	}
	if _, ok := slots[tenantScope.id()]; !ok && !r.ruled {
		slots[tenantScope.id()] = slot{row: applRow{scope: tenantScope.id(), status: "applicable"}}
		order = append([]string{tenantScope.id()}, order...)
	}
	out := make([]*pair, 0, len(order))
	for _, sid := range order {
		sl := slots[sid]
		p := &pair{req: r, scope: sid, note: sl.row.justification, weight: m.weight(sid)}
		switch {
		case sl.manual:
			p.source = "manual"
		case sl.row.rule != "":
			p.source = "rule:" + sl.row.rule
		default:
			p.source = "tenant"
		}
		if sl.row.status == "not_applicable" {
			p.status = StNotApplicable
			out = append(out, p)
			continue
		}
		m.evaluate(p)
		out = append(out, p)
	}
	return out
}

// evaluate dà lo stato alla coppia.
func (m *model) evaluate(p *pair) {
	best := StNoControl
	var used []*evModel
	for _, mp := range p.req.maps {
		c := mp.c
		if !c.operational() || !c.applies(p.scope) {
			continue
		}
		pc := pairControl{c: c, coverage: mp.coverage}
		for _, ev := range c.evidence {
			if ev.valid(m.now) && (ev.Scope == tenantScope.id() || ev.Scope == p.scope) {
				pc.evidence = append(pc.evidence, ev)
			}
		}
		p.controls = append(p.controls, pc)
		st := StNoEvidence
		if len(pc.evidence) > 0 {
			st = StPartial
			if mp.coverage == "full" && (c.Effectiveness == "effective" || c.Effectiveness == "not_assessed") {
				st = StCovered
			}
		}
		if statusRank[st] < statusRank[best] {
			best = st
			used = pc.evidence
		} else if st == best && st != StNoControl {
			used = append(used, pc.evidence...)
		}
	}
	p.status = best
	if best == StCovered || best == StPartial {
		p.expiring = true
		for _, ev := range used {
			if ev.ValidUntil == nil || !ev.ValidUntil.Before(m.notice) {
				p.expiring = false
				break
			}
		}
	}
}

// ---------------------------------------------------------------------
// Viste

// Counts sono i conteggi delle coppie per stato.
type Counts struct {
	Applicable    int `json:"applicable"`
	Covered       int `json:"covered"`
	Partial       int `json:"partial"`
	NoEvidence    int `json:"no_evidence"`
	NoControl     int `json:"no_control"`
	NotApplicable int `json:"not_applicable"`
	Expiring      int `json:"expiring"`
	Percent       int `json:"percent"`
	// WeightedPercent: copertura pesata per criticità del perimetro (un'applicazione critica
	// pesa più di una a bassa criticità). Misura il rischio scoperto, non la dimensione del catalogo.
	WeightedPercent int `json:"weighted_percent"`

	wCovered, wApplicable int
}

func (c *Counts) add(p *pair) {
	switch p.status {
	case StNotApplicable:
		c.NotApplicable++
		return
	case StCovered:
		c.Covered++
	case StPartial:
		c.Partial++
	case StNoEvidence:
		c.NoEvidence++
	case StNoControl:
		c.NoControl++
	}
	c.Applicable++
	w := p.weight
	if w == 0 {
		w = defaultScopeWeight
	}
	c.wApplicable += w
	if p.status == StCovered {
		c.wCovered += w
	}
	if p.expiring {
		c.Expiring++
	}
}

func (c *Counts) finish() {
	if c.Applicable > 0 {
		c.Percent = c.Covered * 100 / c.Applicable
		if c.wApplicable > 0 {
			c.WeightedPercent = c.wCovered * 100 / c.wApplicable
		} else {
			// Conteggi non passati da add (per esempio costruiti a mano): senza pesi vale la copertura semplice.
			c.WeightedPercent = c.Percent
		}
	}
}

// Worst è lo stato peggiore tra quelli presenti.
func (c *Counts) Worst() string {
	switch {
	case c.NoControl > 0:
		return StNoControl
	case c.NoEvidence > 0:
		return StNoEvidence
	case c.Partial > 0:
		return StPartial
	case c.Covered > 0:
		return StCovered
	}
	return StNotApplicable
}

func containsStr(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}
