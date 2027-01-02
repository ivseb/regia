package gates

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/platform/i18n"
)

// Cancello di una fase precedente all'avvio di una voce del piano.
//
// Una voce di una fase non parte finché il cancello acceso di una fase precedente non è approvato
// (checkGate). Il controllo stava solo dopo il passaggio: «Avvia» era attivo e poi falliva, senza dire
// dove si chiede l'approvazione. Ora il modulo lo dichiara al motore come blocco del passaggio
// (engine.TransitionWarning con Block): il passaggio compare già bloccato, con il motivo e il rimedio
// che porta al piano, dove si chiede l'approvazione del cancello. checkGate resta dopo il passaggio
// per le regole dei processi e i passaggi che non passano dalle persone.

func init() {
	i18n.Register(map[string]i18n.Msg{
		"projects.gate_closed.name": {It: "Cancello della fase", En: "Phase gate"},
		"projects.gate_closed.open": {
			It: "La fase «{phase}» ha un cancello da approvare prima di andare avanti: l'approvazione non è ancora stata chiesta.",
			En: "The phase “{phase}” has a gate to approve before moving on: approval has not been requested yet.",
		},
		"projects.gate_closed.pending": {
			It: "La fase «{phase}» ha un cancello da approvare prima di andare avanti: l'approvazione è in corso.",
			En: "The phase “{phase}” has a gate to approve before moving on: approval is in progress.",
		},
		"projects.gate_closed.rejected": {
			It: "La fase «{phase}» ha un cancello da approvare prima di andare avanti: l'approvazione è stata respinta.",
			En: "The phase “{phase}” has a gate to approve before moving on: approval was rejected.",
		},
		"projects.gate_closed.automatic": {
			It: "La fase «{phase}» ha un cancello che si apre da solo quando non manca più niente. Nel piano c'è scritto che cosa manca.",
			En: "The phase “{phase}” has a gate that opens by itself once nothing is missing. The plan says what is missing.",
		},
		"projects.gate_closed.automatic_docs": {
			It: "La fase «{phase}» ha un cancello che si apre da solo quando sono approvati: {documents}.",
			En: "The phase “{phase}” has a gate that opens by itself once these are approved: {documents}.",
		},
		"projects.gate_closed.ask":  {It: "Chiedi l'approvazione del cancello", En: "Request gate approval"},
		"projects.gate_closed.plan": {It: "Apri il piano", En: "Open the plan"},
	})
}

// closedGate è il primo cancello non approvato di una fase precedente a quella della voce.
type closedGate struct {
	row    projectsql.ClosedGateRow
	Phase  string // nome della fase
	Status string // open (da chiedere), pending, rejected
	// Plan: indirizzo del piano in cui si chiede l'approvazione (progetto o richiesta).
	Plan string // vuoto se chi guarda non vede il progetto
}

// ClosedGateOf restituisce il cancello che ferma la voce, o nil se niente la ferma.
func ClosedGateOf(ctx context.Context, tx pgx.Tx, elementID string) (*closedGate, error) {
	row, err := projectsql.New(tx).ClosedGate(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	g := closedGate{row: row, Phase: row.Name, Status: row.GateStatus}
	ownerKey, ownerType := row.Ref, row.Key
	switch {
	case ownerKey == nil:
	case ownerType != nil && *ownerType == core.RequestType:
		g.Plan = "/requests/" + *ownerKey + "/plan"
	default:
		g.Plan = "/projects/" + *ownerKey + "/plan"
	}
	return &g, nil
}

// GateBlocks: il passaggio che porta una voce del piano al lavoro (in corso o completata) è bloccato
// finché il cancello di una fase precedente non è approvato.
func (s *Service) GateBlocks(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep) ([]engine.TransitionWarning, error) {
	switch el.TypeKey {
	case core.TypeWorkPackage, core.TypeActivity, core.TypeMilestone:
	default:
		return nil, nil
	}
	if step.To.Category != "in_progress" && step.To.Category != "done" {
		return nil, nil
	}
	// Accettare la parte non è avviare il lavoro: l'area la prende in carico anche prima del cancello di fase.
	if step.To.Meaning == engine.MeaningAccepted {
		return nil, nil
	}
	g, err := ClosedGateOf(ctx, tx, el.ID)
	if err != nil || g == nil {
		return nil, err
	}
	lang := i18n.Lang(ctx)
	if g.Status != "pending" {
		if warn, err := s.automaticBlock(ctx, tx, g); err != nil || warn != nil {
			return warn, err
		}
	}
	status := g.Status
	if status != "pending" && status != "rejected" {
		status = "open"
	}
	// Da chiedere (o da chiedere di nuovo): il rimedio dice cosa fare; in approvazione, si guarda il piano.
	label := i18n.T(lang, "projects.gate_closed.ask")
	if status == "pending" {
		label = i18n.T(lang, "projects.gate_closed.plan")
	}
	return g.block(lang, i18n.T(lang, "projects.gate_closed."+status, i18n.P{"phase": g.Phase}), label), nil
}

// automaticBlock è il blocco di un cancello senza firma: non c'è un'approvazione da chiedere, si dice che cosa
// manca. Nil se il cancello chiede una firma.
func (s *Service) automaticBlock(ctx context.Context, tx pgx.Tx, g *closedGate) ([]engine.TransitionWarning, error) {
	proj, err := s.Eng.Get(ctx, tx, engine.SystemReader, g.row.ProjectID)
	if err != nil {
		return nil, err
	}
	auto, err := s.automaticGate(ctx, tx, proj, g.row.ID, g.row.GateContext)
	if err != nil || !auto {
		return nil, err
	}
	lang := i18n.Lang(ctx)
	text := i18n.T(lang, "projects.gate_closed.automatic", i18n.P{"phase": g.Phase})
	if s.DocsGate != nil {
		missing, _, err := s.DocsGate(ctx, tx, g.row.ProjectID, g.row.ID)
		if err != nil {
			return nil, err
		}
		if len(missing) > 0 {
			names := make([]string, 0, len(missing))
			for _, m := range missing {
				names = append(names, m.Name)
			}
			text = i18n.T(lang, "projects.gate_closed.automatic_docs", i18n.P{"phase": g.Phase, "documents": strings.Join(names, ", ")})
		}
	}
	return g.block(lang, text, i18n.T(lang, "projects.gate_closed.plan")), nil
}

// block è il passaggio fermo al cancello, con il rimedio che porta al piano se chi guarda vede il progetto.
func (g *closedGate) block(lang, text, label string) []engine.TransitionWarning {
	var remedy *engine.Remedy
	if g.Plan != "" {
		remedy = &engine.Remedy{Kind: "link", Target: g.Plan, Label: label}
	}
	return []engine.TransitionWarning{{
		Key:     "phase_gate",
		Name:    i18n.T(lang, "projects.gate_closed.name"),
		Message: text,
		Remedy:  remedy,
		Block:   true,
	}}
}
