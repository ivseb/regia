package gates

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
)

// In attesa dell'accettazione (PM dopo «Coinvolgi il team»; migrazione: nessuna).
//
// Il work package proposto resta in una fase «da fare» e il PM vede solo «Annulla»: la scheda deve dire
// chi deve muoversi. Il work package aspetta il responsabile quando, dalla fase attuale, il passaggio
// verso il lavoro (una fase «in corso») è riservato al referente del team o al contatto del fornitore:
// lo dice il processo in uso, non il nome della fase. Chi aspetta sono i titolari di quei ruoli sul
// work package (il referente del team lo mette la scelta del team).

// Awaiting: chi deve accettare il work package e di quale team.
type Awaiting struct {
	Who  []string `json:"who"`
	Team *string  `json:"team"`
}

var acceptRoles = []string{"team_lead", core.RoleSupplierContact}

// acceptanceTransitionFrom dice se dallo stato attuale esiste una transizione utente verso «in corso» che spetta a chi accetta.
func acceptanceTransitionFrom(w engine.Workflow, states []engine.State, state string) bool {
	category := map[string]string{}
	for _, st := range states {
		category[strings.ToLower(st.Name)] = st.Category
	}
	for _, tr := range w.Transitions {
		if tr.System || category[strings.ToLower(tr.To)] != "in_progress" {
			continue
		}
		from := slices.ContainsFunc(tr.From, func(f string) bool { return strings.EqualFold(f, state) || f == "*" })
		if from && slices.ContainsFunc(tr.Roles, func(r string) bool { return slices.Contains(acceptRoles, r) }) {
			return true
		}
	}
	return false
}

// AwaitingOf restituisce chi deve accettare il work package (nil se non aspetta nessuno).
func (s *Service) AwaitingOf(ctx context.Context, tx pgx.Tx, el *engine.Element, it *core.Item) (*Awaiting, error) {
	if it.Kind != core.TypeWorkPackage || it.StateCategory != "todo" || el.ProcessVersionID == nil {
		return nil, nil
	}
	raw, err := projectsql.New(tx).Workflow(ctx, *el.ProcessVersionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	var w engine.Workflow
	if json.Unmarshal(raw, &w) != nil {
		return nil, nil
	}
	states, _, err := s.Eng.Phases(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	waiting := acceptanceTransitionFrom(w, states, el.State)
	if !waiting {
		return nil, nil
	}
	sh, err := engine.Stakeholders(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	out := &Awaiting{Who: []string{}, Team: it.Team}
	for _, x := range sh {
		if slices.Contains(acceptRoles, x.Role) && x.Name != "" && !slices.Contains(out.Who, x.Name) {
			out.Who = append(out.Who, x.Name)
		}
	}
	return out, nil
}
