package core

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"regia/internal/engine"
	"regia/internal/modules/planning"
	"regia/internal/platform/calendar"
)

// DraftStep è una proposta modificabile. After è la posizione (da 1) di una
// riga precedente, oppure zero per partire in parallelo. Nessun ID dal modello.
type DraftStep struct {
	Title     string `json:"title"`
	Effort    int    `json:"effort"`
	After     int    `json:"after"`
	Milestone bool   `json:"milestone"`
	Reason    string `json:"reason,omitempty"`
}

// ScenarioInput descrive una simulazione sul piano: o la proposta di nuove voci (Steps, a partire dalla data
// From, sotto Parent o nella fase Phase) o, con Move, il ritardo di Days giorni lavorativi (da 1 a 365) di una
// voce già nel piano. I due modi non si mescolano.
type ScenarioInput struct {
	From   string      `json:"from"`
	Phase  string      `json:"phase"`
	Parent string      `json:"parent"`
	Steps  []DraftStep `json:"steps"`
	Move   string      `json:"move"`
	Days   int         `json:"days"`
}

// ScenarioLine è una riga dell'anteprima: date proposte e, se la voce esiste già, quelle originali; Overlap
// segnala che si sovrappone ad altre righe proposte o alle attività aperte del work package.
type ScenarioLine struct {
	ID            string  `json:"-"`
	Title         string  `json:"title"`
	Kind          string  `json:"kind"`
	Start         string  `json:"start"`
	End           string  `json:"end"`
	OriginalStart *string `json:"original_start,omitempty"`
	OriginalEnd   *string `json:"original_end,omitempty"`
	Overlap       bool    `json:"overlap,omitempty"`
}

// Scenario è l'anteprima di una simulazione, senza scritture: righe, data di fine del progetto (Finish),
// giorni lavorativi oltre l'obiettivo (Late), capacità del team (Capacity) e Outside se le nuove voci escono
// dalle date del contenitore. Fingerprint identifica lo stato su cui è calcolata: la conferma è rifiutata se
// nel frattempo il piano è cambiato.
type Scenario struct {
	Lines       []ScenarioLine `json:"lines"`
	Fingerprint string         `json:"fingerprint"`
	Finish      string         `json:"finish"`
	Late        int            `json:"late"`
	Capacity    float64        `json:"capacity"`
	Outside     bool           `json:"outside"`
}

// Un ritardo usa lo stesso scheduler del trascinamento nel Gantt, senza scritture.
func (p *Plan) delay(in ScenarioInput, out *Scenario) error {
	var root *Item
	byID := map[string]*Item{}
	for n := range p.Items {
		it := &p.Items[n]
		byID[it.ID] = it
		if it.ID == in.Move {
			root = it
		}
	}
	if root == nil || root.Restricted || root.Start == nil || root.End == nil || root.StateCategory == "done" || root.StateCategory == "cancelled" || in.Days < 1 || in.Days > 365 || len(in.Steps) != 0 {
		return engine.InvalidValue("move", "scegli una voce aperta con date e un ritardo tra 1 e 365 giorni")
	}
	start, err := calendar.Parse(*root.Start)
	if err != nil {
		return err
	}
	end, err := calendar.Parse(*root.End)
	if err != nil {
		return err
	}
	changes := planning.NewScheduler(p.Tasks()).Move(root.ID, calendar.AddWorkdays(start, in.Days), calendar.AddWorkdays(end, in.Days), true)
	for _, c := range changes {
		it := byID[c.ID]
		if it == nil || it.Restricted || it.StateCategory == "done" {
			return engine.ErrForbidden
		}
		row := ScenarioLine{ID: c.ID, Title: it.Title, Kind: it.Kind, OriginalStart: it.Start, OriginalEnd: it.End, Start: c.Start, End: c.End}
		// Mostra per prima la voce che si sposterà con Schedule.
		if c.ID == root.ID {
			out.Lines = append([]ScenarioLine{row}, out.Lines...)
		} else {
			out.Lines = append(out.Lines, row)
		}
	}
	if len(out.Lines) == 0 {
		return engine.InvalidValue("move", "nessuno spostamento da applicare")
	}
	return nil
}

// normTitle normalizza un titolo per confrontarlo: minuscolo e spazi singoli.
func normTitle(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// proposalScope trova il work package a cascata che riceve le attività (nil per una proposta di work package) e i titoli già usati tra i fratelli.
func (p *Plan) proposalScope(in ScenarioInput) (*Item, map[string]bool) {
	norm := normTitle
	var parent *Item
	titles := map[string]bool{}
	for i := range p.Items {
		it := &p.Items[i]
		if it.Restricted {
			continue
		}
		if it.ID == in.Parent && it.Kind == TypeWorkPackage && it.Mode != nil && *it.Mode == ModeWaterfall && it.StateCategory != "cancelled" && it.StateCategory != "done" {
			parent = it
		}
		if in.Parent == "" && it.Kind != TypeActivity || it.ParentID != nil && *it.ParentID == in.Parent {
			titles[norm(it.Title)] = true
		}
	}
	return parent, titles
}

// checkProposalPhase controlla che la fase scelta esista, non sia approvata, in approvazione o congelata e che la proposta non sia per attività.
func (p *Plan) checkProposalPhase(phase string, parent *Item) error {
	allowed := false
	for _, ph := range p.Phases {
		if ph.ID == phase && ph.GateStatus != "approved" && ph.GateStatus != "pending" && !ph.Frozen {
			allowed = true
		}
	}
	if !allowed || parent != nil {
		return engine.InvalidValue("phase", "scegli una fase disponibile")
	}
	return nil
}

// markOverlaps segna la riga (e le righe già proposte) che si sovrappongono tra loro o alle attività aperte del work package.
func (p *Plan) markOverlaps(out *Scenario, parent *Item, row *ScenarioLine, end time.Time) {
	for k, other := range out.Lines {
		if other.Kind == TypeActivity && other.End >= row.Start && other.Start <= end.Format(time.DateOnly) {
			row.Overlap = true
			out.Lines[k].Overlap = true
		}
	}
	for _, it := range p.Items {
		if it.ParentID != nil && *it.ParentID == parent.ID && it.Kind == TypeActivity && it.StateCategory != "cancelled" && it.StateCategory != "done" && it.Start != nil && it.End != nil && *it.Start <= end.Format(time.DateOnly) && *it.End >= row.Start {
			row.Overlap = true
		}
	}
}

// proposeStep calcola la riga di una voce della proposta: date dalla dipendenza e dalla stima, sovrapposizioni con le attività del work package;
// restituisce anche la data di fine, da cui possono partire le voci che dipendono da questa.
func (p *Plan) proposeStep(out *Scenario, parent *Item, kind string, base time.Time, ends []time.Time, titles map[string]bool, n int, step DraftStep) (ScenarioLine, time.Time, error) {
	norm := normTitle
	name := norm(step.Title)
	if name == "" || titles[name] || utf8.RuneCountInString(step.Title) > 180 || step.After < 0 || step.After > n || (!step.Milestone && (step.Effort < 1 || step.Effort > 120)) {
		return ScenarioLine{}, time.Time{}, engine.InvalidValue("steps", "controlla titoli univoci, stime e dipendenze della proposta")
	}
	titles[name] = true
	start := base
	if step.After > 0 {
		start = ends[step.After-1]
		if !step.Milestone {
			start = calendar.AfterEnd(start)
		}
	}
	row := ScenarioLine{Title: strings.TrimSpace(step.Title), Kind: kind, Start: start.Format(time.DateOnly)}
	end := start
	if step.Milestone {
		row.Kind = TypeMilestone
	} else {
		days := step.Effort
		if out.Capacity > 0 {
			days = int(math.Ceil(float64(days) * 5 / out.Capacity))
		}
		if days > 1300 {
			return ScenarioLine{}, time.Time{}, engine.InvalidValue("steps", "durata eccessiva rispetto alla capacità")
		}
		end = calendar.AddWorkdays(start, days-1)
		if parent != nil {
			p.markOverlaps(out, parent, &row, end)
		}
	}
	row.End = end.Format(time.DateOnly)
	return row, end, nil
}

// La proposta aggiunge WP al progetto oppure attività a un WP a cascata.
// Le milestone restano puntuali. Una stima è in giorni persona.
func (p *Plan) propose(in ScenarioInput, out *Scenario) error {
	base, err := calendar.Parse(in.From)
	if err != nil || len(in.Steps) < 1 || len(in.Steps) > 10 {
		return engine.InvalidValue("steps", "scegli la partenza e da una a dieci voci")
	}
	base = calendar.NextWorkday(base)
	kind := TypeWorkPackage
	parent, titles := p.proposalScope(in)
	if in.Parent != "" {
		if parent == nil {
			return engine.InvalidValue("parent", "work package non disponibile per nuove attività")
		}
		kind = TypeActivity
		out.Capacity = parent.Capacity
	}
	if in.Phase != "" {
		if err := p.checkProposalPhase(in.Phase, parent); err != nil {
			return err
		}
	}
	var ends []time.Time
	for n, step := range in.Steps {
		row, end, err := p.proposeStep(out, parent, kind, base, ends, titles, n, step)
		if err != nil {
			return err
		}
		if parent != nil && (parent.Start != nil && row.Start < *parent.Start || parent.End != nil && row.End > *parent.End) {
			out.Outside = true
		}
		ends = append(ends, end)
		out.Lines = append(out.Lines, row)
	}
	return nil
}

// CanPlanScenario dice se chi legge può simulare e applicare scenari: deve poter modificare il piano e il
// progetto non deve essere concluso né annullato.
func (p *Plan) CanPlanScenario() bool {
	return p.CanEdit && p.Project.StateCategory != "done" && p.Project.StateCategory != "cancelled"
}

// Preview calcola l'anteprima di una simulazione senza scrivere nulla; ErrForbidden se CanPlanScenario è
// falso. Con Move simula un ritardo (solo date), altrimenti propone le voci di Steps.
func (p *Plan) Preview(in ScenarioInput) (*Scenario, error) {
	if !p.CanPlanScenario() {
		return nil, engine.ErrForbidden
	}
	out := &Scenario{}
	var err error
	if in.Move != "" {
		if in.Parent != "" || in.Phase != "" {
			return nil, engine.InvalidValue("move", "la simulazione del ritardo riguarda solo le date")
		}
		err = p.delay(in, out)
	} else {
		err = p.propose(in, out)
	}
	if err != nil {
		return nil, err
	}
	for _, it := range p.Items {
		if it.End != nil && it.StateCategory != "cancelled" {
			out.Finish = max(out.Finish, *it.End)
		}
	}
	for _, row := range out.Lines {
		out.Finish = max(out.Finish, row.End)
	}
	if target := p.Project.Target; target != nil && out.Finish > *target {
		t, err1 := calendar.Parse(*target)
		f, err2 := calendar.Parse(out.Finish)
		if err1 == nil && err2 == nil {
			out.Late = calendar.Workdays(t.AddDate(0, 0, 1), f)
		}
	}
	b, err := json.Marshal([]any{p.Project, p.Items, p.Phases, p.Baseline, p.Tolerance, in, out})
	if err != nil {
		return nil, err
	}
	out.Fingerprint = fmt.Sprintf("%x", sha256.Sum256(b))
	return out, nil
}
