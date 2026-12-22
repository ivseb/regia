package coverage

import (
	"time"

	"regia/internal/modules/grc/core"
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

// FwModel è un quadro normativo, nella versione pubblicata, con i suoi requisiti.
type FwModel struct {
	ID, Key, Name, VersionID, Version string
	Reqs                              []*ReqModel `json:"-"`
}

// ApplRow è la decisione di applicabilità di un requisito su un perimetro, con chi l'ha presa e perché.
type ApplRow struct {
	Scope         string
	Status        string
	rule          string
	justification string
	decidedBy     string
	decidedAt     time.Time
}

// CtrlMap è un controllo che copre un requisito, con il grado di copertura dichiarato.
type CtrlMap struct {
	C        *CtrlModel
	Coverage string
}

// ReqModel è un requisito con le decisioni di applicabilità e i controlli che lo coprono.
type ReqModel struct {
	ID, Ref, Title, Kind, Summary, Parent string
	Assessable                            bool
	Fw                                    *FwModel `json:"-"`
	ruled                                 bool
	Rows                                  []ApplRow `json:"-"`
	Maps                                  []CtrlMap `json:"-"`
}

// CtrlModel è un controllo con le evidenze e i perimetri che servono a calcolare la copertura.
type CtrlModel struct {
	ID, Key, Title, Phase, PhaseCat            string
	OwnerID, Owner                             string
	Frequency, Effectiveness, Kind, Automation string
	AssessedAt                                 *time.Time
	collectors                                 []string
	Rows                                       []ApplRow   `json:"-"`
	Evidence                                   []*EvModel  `json:"-"`
	Reqs                                       []*ReqModel `json:"-"`
}

// Operational dice se il controllo è in esercizio.
func (c *CtrlModel) Operational() bool { return c.PhaseCat == "in_progress" }

// applies dice se il controllo vale nel perimetro: ovunque se non ha righe di applicabilità,
// altrimenti dove c'è una riga applicabile (o una del tenant), mai dove è non applicabile.
func (c *CtrlModel) applies(scope string) bool {
	if len(c.Rows) == 0 {
		return true
	}
	tenant := false
	for _, r := range c.Rows {
		if r.Scope == scope {
			return r.Status != "not_applicable"
		}
		if r.Scope == TenantScope.Id() && r.Status != "not_applicable" {
			tenant = true
		}
	}
	return tenant
}

// EvModel è un'evidenza con lo stato di validazione e il perimetro che copre.
type EvModel struct {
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

// Valid dice se l'evidenza è validata e dentro il suo periodo di validità alla data data.
func (e *EvModel) Valid(now time.Time) bool {
	return e.Status == "valid" && !e.ValidFrom.After(now) && (e.ValidUntil == nil || e.ValidUntil.After(now))
}

// Model è la fotografia che si calcola una volta per richiesta: quadri, requisiti, controlli, evidenze
// e perimetri, con le date di riferimento. Le coperture si ricavano da qui senza altre query.
type Model struct {
	Now, Notice time.Time
	Settings    *core.Settings
	Fws         []*FwModel
	Reqs        map[string]*ReqModel
	Ctrls       map[string]*CtrlModel
	CtrlOrder   []*CtrlModel
	Scopes      map[string]Scope
	// weights: peso del perimetro per la copertura pesata (applicazioni per criticità).
	Weights map[string]int
}

// Pesi della copertura pesata: un'applicazione critica conta quattro volte una a bassa
// criticità; il tenant, le entità legali, i processi e le applicazioni senza criticità valgono
// come una media.
var CriticalityWeight = map[string]int{"critical": 4, "high": 3, "medium": 2, "low": 1}

const defaultScopeWeight = 2

func (m *Model) weight(scope string) int {
	if w, ok := m.Weights[scope]; ok {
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

// Pair è un requisito in un perimetro.
type Pair struct {
	req      *ReqModel
	Scope    string
	Status   string
	source   string // "tenant" (implicito), "rule:<chiave>", "manual"
	note     string
	Controls []pairControl
	expiring bool
	weight   int
}

type pairControl struct {
	C        *CtrlModel
	Coverage string
	Evidence []*EvModel
}

// Pairs calcola le coppie di un requisito.
func (m *Model) Pairs(r *ReqModel) []*Pair {
	if !r.Assessable {
		return nil
	}
	type slot struct {
		row    ApplRow
		manual bool
	}
	slots := map[string]slot{}
	order := []string{}
	for _, row := range r.Rows {
		manual := row.rule == ""
		if old, ok := slots[row.Scope]; ok && old.manual && !manual {
			continue
		}
		if _, ok := slots[row.Scope]; !ok {
			order = append(order, row.Scope)
		}
		slots[row.Scope] = slot{row, manual}
	}
	if _, ok := slots[TenantScope.Id()]; !ok && !r.ruled {
		slots[TenantScope.Id()] = slot{row: ApplRow{Scope: TenantScope.Id(), Status: "applicable"}}
		order = append([]string{TenantScope.Id()}, order...)
	}
	out := make([]*Pair, 0, len(order))
	for _, sid := range order {
		sl := slots[sid]
		p := &Pair{req: r, Scope: sid, note: sl.row.justification, weight: m.weight(sid)}
		switch {
		case sl.manual:
			p.source = "manual"
		case sl.row.rule != "":
			p.source = "rule:" + sl.row.rule
		default:
			p.source = "tenant"
		}
		if sl.row.Status == "not_applicable" {
			p.Status = StNotApplicable
			out = append(out, p)
			continue
		}
		m.evaluate(p)
		out = append(out, p)
	}
	return out
}

// evaluate dà lo stato alla coppia.
func (m *Model) evaluate(p *Pair) {
	best := StNoControl
	var used []*EvModel
	for _, mp := range p.req.Maps {
		c := mp.C
		if !c.Operational() || !c.applies(p.Scope) {
			continue
		}
		pc := pairControl{C: c, Coverage: mp.Coverage}
		for _, ev := range c.Evidence {
			if ev.Valid(m.Now) && (ev.Scope == TenantScope.Id() || ev.Scope == p.Scope) {
				pc.Evidence = append(pc.Evidence, ev)
			}
		}
		p.Controls = append(p.Controls, pc)
		st := StNoEvidence
		if len(pc.Evidence) > 0 {
			st = StPartial
			if mp.Coverage == "full" && (c.Effectiveness == "effective" || c.Effectiveness == "not_assessed") {
				st = StCovered
			}
		}
		if statusRank[st] < statusRank[best] {
			best = st
			used = pc.Evidence
		} else if st == best && st != StNoControl {
			used = append(used, pc.Evidence...)
		}
	}
	p.Status = best
	if best == StCovered || best == StPartial {
		p.expiring = true
		for _, ev := range used {
			if ev.ValidUntil == nil || !ev.ValidUntil.Before(m.Notice) {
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

// Add somma al conteggio lo stato di una coppia requisito–perimetro.
func (c *Counts) Add(p *Pair) {
	switch p.Status {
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
	if p.Status == StCovered {
		c.wCovered += w
	}
	if p.expiring {
		c.Expiring++
	}
}

// Finish calcola le percentuali dopo che tutte le coppie sono state sommate.
func (c *Counts) Finish() {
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

// ContainsStr dice se l'elenco contiene la stringa.
func ContainsStr(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}
