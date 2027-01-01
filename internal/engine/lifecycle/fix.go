package lifecycle

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/controlsql"
	"regia/internal/engine/notify"
	"regia/internal/engine/process"
	"regia/internal/engine/visibility"
	"regia/internal/platform/audit"
)

// «Correggi la fase»: un elemento con processo finito per errore in una fase (Ritirata, Respinta,
// Sospesa, Chiusa, ma anche In esecuzione se l'avvio è stato un errore) torna in una fase che ha già
// attraversato. Vale per tutti i tipi con processo: richieste, impatti, progetti, programmi, work
// package, incidenti, documenti controllati… È una correzione, non un passaggio: il processo non cambia e
// non nasce nessuna versione. Si va solo all'indietro, verso fasi già superate, così nessun controllo
// viene saltato; la motivazione è obbligatoria e resta nella storia e nell'audit. Le approvazioni aperte
// si chiudono e non scattano le regole di ingresso né le reazioni dei moduli: l'elemento riprende da dove
// era, non vi «entra» di nuovo. Fanno eccezione i moduli che devono ridargli qualcosa (OnCorrected).
//
// Chi può: chi amministra i processi o ha la delega su quel processo (CanConfigure), e il responsabile
// dell'elemento (correctionRoles: PM e PMO sui progetti, demand manager e PMO sulle richieste…). Chi ha
// portfolio.admin (il PMO) corregge richieste, progetti e il loro piano.
// Convive con «Riprendi» (resume.go), che invece aggiunge il passaggio al processo per tutti.

// PhaseCorrection è ciò che serve per proporre e descrivere la correzione.
type PhaseCorrection struct {
	Phase string `json:"phase"` // la fase in cui si trova
	// Closed: la fase attuale è finale o fuori percorso (la correzione serve a riprendere il lavoro);
	// falso = si torna indietro da una fase in corso (per esempio un avvio fatto per errore).
	Closed bool `json:"closed"`
	// Targets: le fasi già attraversate in cui può tornare, nell'ordine del processo.
	Targets []string `json:"targets"`
	// OpenApprovals: approvazioni in attesa che la correzione chiude.
	OpenApprovals int `json:"open_approvals"`
	// Requester: chi ha aperto l'elemento (riceve l'avviso del cambio di fase); vuoto se nessuno.
	Requester string `json:"requester"`
	// Effects: che cosa succede nei moduli quando l'elemento riprende (per esempio i soldi che non tornano).
	Effects []string `json:"effects"`
}

// CorrectPhaseInput è la correzione chiesta.
type CorrectPhaseInput struct {
	To     string `json:"to"`
	Reason string `json:"reason"`
}

// portfolioTypes: i tipi che il PMO (portfolio.admin) corregge anche senza un ruolo sull'elemento.
var portfolioTypes = []string{"business_request", "impact", "project", "program", "work_package", "change_request", "milestone", "deliverable"}

// mayCorrectPhase dice se l'attore può correggere la fase dell'elemento.
func mayCorrectPhase(ctx context.Context, tx pgx.Tx, a core.Actor, el *core.Element) (bool, error) {
	if a.Has(config.PermProcessAdmin) || a.Has("tenant.admin") {
		return true, nil
	}
	if a.Has(config.PermPortfolioKey) && slices.Contains(portfolioTypes, el.TypeKey) {
		return true, nil
	}
	if roles := visibility.CorrectionRoles[el.TypeKey]; len(roles) > 0 && a.MemberID != "" {
		ok, err := visibility.HasRole(ctx, tx, el.ID, a.MemberID, roles)
		if err != nil || ok {
			return ok, err
		}
	}
	if el.ProcessVersionID == nil {
		return false, nil
	}
	key, err := controlsql.New(tx).ProcessKeyOfVersion(ctx, *el.ProcessVersionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return config.CanProcessKey(ctx, tx, a, key)
}

// PhaseCorrectionOf dice se l'elemento si può correggere e verso quali fasi; nil se chi guarda non può
// correggerlo, se non ha un processo o se non ha fasi già attraversate a cui tornare.
func (s *Service) PhaseCorrectionOf(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) (*PhaseCorrection, error) {
	if el.ProcessVersionID == nil || el.StateID == nil {
		return nil, nil
	}
	if ok, err := mayCorrectPhase(ctx, tx, actor, el); err != nil || !ok {
		return nil, err
	}
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	cur, ok := core.FindStateByID(fl.States, *el.StateID)
	if !ok {
		return nil, nil
	}
	closed := cur.Category == "done" || cur.Category == "cancelled" || cur.OffPath
	curAt := slices.IndexFunc(fl.States, func(x core.State) bool { return x.ID == cur.ID })
	q := controlsql.New(tx)
	seen, err := q.StatesVisited(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	c := &PhaseCorrection{Phase: cur.Name, Closed: closed, Targets: correctionTargets(fl.States, cur, closed, curAt, seen)}
	if len(c.Targets) == 0 {
		return nil, nil
	}
	open, err := q.CountPendingApprovals(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	c.OpenApprovals = int(open)
	c.Requester, err = q.ElementRequesterName(ctx, el.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if c.Effects, err = s.correctionEffects(ctx, tx, el, fl.States, cur, c.Targets[0]); err != nil {
		return nil, err
	}
	return c, nil
}

// correctionEffects raccoglie gli avvisi dei moduli sull'elemento chiuso che riprende. I blocchi non contano: la correzione
// torna in fasi già superate.
func (s *Service) correctionEffects(ctx context.Context, tx pgx.Tx, el *core.Element, states []core.State, cur core.State, to string) ([]string, error) {
	target, ok := core.FindState(states, to)
	if !ok || cur.Category != "done" && cur.Category != "cancelled" {
		return []string{}, nil
	}
	ws, err := s.transitionWarnings(ctx, tx, el, core.TransitionStep{From: cur, To: target})
	if err != nil {
		return nil, err
	}
	warnings, _ := splitBlocks(ws)
	return warningMessages(warnings), nil
}

// correctionTargets elenca le fasi già attraversate verso cui si può tornare: mai un'altra fase finale; da una fase in
// corso solo indietro nel percorso.
func correctionTargets(states []core.State, cur core.State, closed bool, curAt int, seen []string) []string {
	targets := []string{}
	for i, st := range states {
		// Mai verso un'altra fase finale: la correzione riporta l'elemento al lavoro.
		if st.ID == cur.ID || st.Category == "done" || st.Category == "cancelled" {
			continue
		}
		// Da una fase in corso si torna solo indietro nel percorso, non in una fase fuori percorso.
		if !closed && (i > curAt || st.OffPath) {
			continue
		}
		for _, n := range seen {
			if strings.EqualFold(n, st.Name) {
				targets = append(targets, st.Name)
				break
			}
		}
	}
	return targets
}

// CorrectPhase riporta l'elemento in una fase già attraversata (vedi sopra), per chi può correggerla.
func (s *Service) CorrectPhase(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, in CorrectPhaseInput) (*core.Element, error) {
	el, err := s.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	// selectElement è il frammento di lettura condiviso con il resto del nucleo: resta testuale qui.
	el, err = visibility.ScanElement(tx.QueryRow(ctx, visibility.SelectElement+` where e.id = $1 and e.deleted_at is null for update of e`, el.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if ok, err := mayCorrectPhase(ctx, tx, actor, el); err != nil {
		return nil, err
	} else if !ok {
		return nil, core.ErrForbidden
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, core.Required("reason", "scrivi perché correggi la fase: resta nella storia")
	}
	c, err := s.PhaseCorrectionOf(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, core.InvalidCode("validation.element.correct_phase_not_needed", "ref", "l'elemento non ha fasi già attraversate a cui tornare")
	}
	to := ""
	for _, t := range c.Targets {
		if strings.EqualFold(t, strings.TrimSpace(in.To)) {
			to = t
		}
	}
	if to == "" {
		return nil, core.InvalidCode("validation.element.correct_phase_target", "to", "si torna solo in una fase che l'elemento ha già attraversato")
	}
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	target, _ := core.FindState(fl.States, to)
	if err := process.WriteState(ctx, tx, el.ID, target, actor.MemberID); err != nil {
		return nil, err
	}
	closedRows, err := controlsql.New(tx).CancelPendingApprovals(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	closed := int(closedRows)
	if err := config.AddActivity(ctx, tx, el.ID, actor.MemberID, "state", "state",
		config.PhaseCorrectedAdded{Name: target.Name, Comment: reason, Corrected: true}, config.PhaseCorrectedRemoved{Name: c.Phase}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.correct_phase", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		config.PhaseCorrectedAudit{Key: el.Key, From: c.Phase, To: target.Name, Reason: reason, ApprovalsClosed: closed}); err != nil {
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindPhase, ElementID: el.ID, ActorID: actor.MemberID,
		Followers: true}, config.PhaseCorrectedNotice{From: c.Phase, To: target.Name, Corrected: true}); err != nil {
		return nil, err
	}
	ev := core.TransitionEvent{Element: el, From: c.Phase, To: target.Name, Actor: actor, Comment: reason}
	for _, fn := range s.Hooks.Corrected {
		if err := fn(ctx, tx, ev); err != nil {
			return nil, err
		}
	}
	return s.Get(ctx, tx, automation.SystemReader, el.ID)
}
