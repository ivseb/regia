package demand

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews"
)

// phaseLine segna le fasi del percorso: fatte, attuale, prossime. Le fasi fuori percorso (sospensioni,
// esiti negativi) restano nell'elenco ma sono marcate off_path; il client le mostra solo se sono l'attuale.
func phaseLine(states []engine.State, current string) []pcPhase {
	out := []pcPhase{}
	idx := -1
	for i, st := range states {
		if strings.EqualFold(st.Name, current) {
			idx = i
		}
	}
	// Una fase fuori percorso come attuale: il resto del percorso non è «fatto» né «prossimo» con certezza.
	curOff := idx >= 0 && states[idx].OffPath
	for i, st := range states {
		ph := pcPhase{Name: st.Name, Labels: st.Labels, Category: st.Category, OffPath: st.OffPath, Status: "next"}
		switch {
		case i == idx:
			ph.Status = "current"
		case idx >= 0 && i < idx && !curOff:
			ph.Status = "done"
		}
		out = append(out, ph)
	}
	return out
}

func stateByName(states []engine.State, name string) (engine.State, bool) {
	for _, st := range states {
		if strings.EqualFold(st.Name, name) {
			return st, true
		}
	}
	return engine.State{}, false
}

// loadPcWorkflow legge la versione di processo in uso dall'elemento (stessa riga che usa il motore).
func (s *Server) loadPcWorkflow(ctx context.Context, tx pgx.Tx, el *engine.Element) *engine.Workflow {
	if el.ProcessVersionID == nil {
		return nil
	}
	raw, err := engine.ProcessVersionDefinition(ctx, tx, *el.ProcessVersionID)
	if err != nil {
		return nil
	}
	w := &engine.Workflow{}
	if json.Unmarshal(raw, w) != nil {
		return nil
	}
	return w
}

// openMandatoryReviews conta le valutazioni obbligatorie ancora aperte e i team che le devono fare, senza ripetizioni.
func openMandatoryReviews(reviews []pcReview) (int, []string) {
	mand, teams := 0, []string{}
	for _, rv := range reviews {
		if rv.Open && rv.Mandatory {
			mand++
			if rv.Team != "" && !slices.Contains(teams, rv.Team) {
				teams = append(teams, rv.Team)
			}
		}
	}
	return mand, teams
}

// forwardFirst porta in testa i passaggi in avanti, senza cambiare l'ordine degli altri.
func forwardFirst(out []pcNext) {
	slices.SortStableFunc(out, func(a, b pcNext) int {
		switch {
		case a.Forward && !b.Forward:
			return -1
		case !a.Forward && b.Forward:
			return 1
		}
		return 0
	})
}

// nextSteps elenca i passaggi che partono dalla fase attuale: quelli in avanti per primi. Per ognuno,
// i motivi che oggi lo bloccano (dal motore) e cosa si aspetta: valutazioni obbligatorie aperte e
// approvazioni in sospeso. Se il processo non è leggibile, restano i passaggi disponibili per l'attore.
func nextSteps(def *engine.Workflow, states []engine.State, cur engine.State, avail []engine.TransitionView, reviews []pcReview, approvals []pcApproval) []pcNext {
	out := []pcNext{}
	seen := map[string]bool{}
	mand, teams := openMandatoryReviews(reviews)
	add := func(to, label string, forward bool, roles []string, mine bool, blocked []string) {
		key := strings.ToLower(to)
		if seen[key] {
			return
		}
		seen[key] = true
		n := pcNext{To: to, Label: label, Forward: forward, Roles: roles, Mine: mine, Blocked: []string{}, Waiting: []pcWaiting{}}
		if blocked != nil {
			n.Blocked = blocked
		}
		if forward {
			if mand > 0 {
				n.Waiting = append(n.Waiting, pcWaiting{Kind: "reviews", Count: mand, Who: strings.Join(teams, ", ")})
			}
			for _, a := range approvals {
				n.Waiting = append(n.Waiting, pcWaiting{Kind: "approval", Who: strings.Join(a.Waiting, ", "), Count: len(a.Waiting)})
			}
		}
		out = append(out, n)
	}
	mine := map[string]pcNext{}
	for _, a := range avail {
		mine[strings.ToLower(a.To)] = pcNext{Forward: a.Forward, Blocked: a.Blocked, Label: a.Label}
	}
	if def != nil {
		for _, tr := range def.Transitions {
			if tr.System || !startsFromState(tr, cur) {
				continue
			}
			m, isMine := mine[strings.ToLower(tr.To)]
			fwd := forwardTo(states, cur, tr.To)
			label := tr.Label
			if label == "" {
				label = m.Label
			}
			add(tr.To, label, fwd, tr.Roles, isMine, m.Blocked)
		}
	}
	for _, a := range avail {
		add(a.To, a.Label, a.Forward, nil, true, a.Blocked)
	}
	forwardFirst(out)
	return out
}

// startsFromState replica la regola del motore: da una fase indicata, o da «*» se non è terminale.
func startsFromState(t engine.Transition, from engine.State) bool {
	terminal := from.Category == "done" || from.Category == "cancelled"
	if strings.EqualFold(t.To, from.Name) {
		return false
	}
	for _, f := range t.From {
		if strings.EqualFold(f, from.Name) {
			return true
		}
	}
	return slices.Contains(t.From, "*") && !terminal
}

func forwardTo(states []engine.State, from engine.State, to string) bool {
	fi, ti := -1, -1
	for i, st := range states {
		if st.ID == from.ID {
			fi = i
		}
		if strings.EqualFold(st.Name, to) {
			ti = i
			if st.OffPath {
				return false
			}
		}
	}
	return fi >= 0 && ti > fi
}

// triggersFor: le regole che scattano entrando nelle fasi di arrivo dei passaggi in avanti. Una
// condizione della regola sui fatti della richiesta si valuta qui; quella propria dell'azione (sui fatti
// di ciascun impatto) resta da leggere.
func triggersFor(def *engine.Workflow, next []pcNext, facts engine.Facts) []pcTrigger {
	out := []pcTrigger{}
	if def == nil {
		return out
	}
	targets := map[string]string{}
	for _, n := range next {
		if n.Forward {
			targets[strings.ToLower(n.To)] = n.To
		}
	}
	for _, r := range def.Rules {
		phase, ok := strings.CutPrefix(r.On, "enter:")
		if !ok {
			continue
		}
		name, ok := targets[strings.ToLower(strings.TrimSpace(phase))]
		if !ok {
			continue
		}
		var met *bool
		if r.When != "" && facts != nil {
			if c, err := engine.ParseCondition(r.When); err == nil {
				v := c.Eval(facts)
				met = &v
			}
		}
		for _, a := range r.Actions {
			out = append(out, pcTrigger{Phase: name, Rule: r.Name, Kind: a.Kind, Ref: a.Ref, Role: a.Role, When: r.When, WhenMet: met, ActionIf: a.When})
		}
	}
	return out
}

// nameTriggers dà il nome leggibile ai tipi di valutazione citati dalle regole.
func (s *Server) nameTriggers(ctx context.Context, tx pgx.Tx, ts []pcTrigger) {
	for i := range ts {
		if ts[i].Kind != "open_review" || ts[i].Ref == "" {
			continue
		}
		if name, err := reviews.TypeNameByKey(ctx, tx, ts[i].Ref); err == nil {
			ts[i].RefName = name
		}
	}
}
