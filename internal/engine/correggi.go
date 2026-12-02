package engine

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
)

// «Correggi la fase»: una richiesta finita per errore in una fase finale o fuori percorso (Ritirata,
// Respinta, Sospesa, Chiusa…) torna in una fase che ha già attraversato. È una correzione di chi
// amministra i processi, non un passaggio: il processo non cambia e non nasce nessuna versione. Si va
// solo all'indietro, verso fasi già superate, così nessun controllo viene saltato; la motivazione è
// obbligatoria e resta nella storia e nell'audit. Le approvazioni aperte si chiudono e non scattano le
// regole di ingresso né le reazioni dei moduli: la richiesta riprende da dove era, non vi «entra» di nuovo.
// Convive con «Riprendi» (riprendi.go), che invece aggiunge il passaggio al processo per tutti.

// PhaseCorrection è ciò che serve per proporre e descrivere la correzione.
type PhaseCorrection struct {
	Phase string `json:"phase"` // la fase in cui si trova
	// Targets: le fasi già attraversate in cui può tornare, nell'ordine del processo.
	Targets []string `json:"targets"`
	// OpenApprovals: approvazioni in attesa che la correzione chiude.
	OpenApprovals int `json:"open_approvals"`
	// Requester: chi ha aperto la richiesta (riceve l'avviso del cambio di fase); vuoto se nessuno.
	Requester string `json:"requester"`
}

// CorrectPhaseInput è la correzione chiesta.
type CorrectPhaseInput struct {
	To     string `json:"to"`
	Reason string `json:"reason"`
}

func mayCorrectPhase(a Actor) bool { return a.Has(PermProcessAdmin) || a.Has("tenant.admin") }

// PhaseCorrectionOf dice se l'elemento si può correggere e verso quali fasi; nil se non serve o se chi
// guarda non amministra i processi: non è in una fase finale o fuori percorso, non ha un processo o non
// ha attraversato altre fasi.
func (s *Service) PhaseCorrectionOf(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) (*PhaseCorrection, error) {
	if !mayCorrectPhase(actor) || el.ProcessVersionID == nil || el.StateID == nil {
		return nil, nil
	}
	fl, err := s.flowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	cur, ok := findStateByID(fl.states, *el.StateID)
	if !ok || !(cur.Category == "done" || cur.Category == "cancelled" || cur.OffPath) {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select distinct n from activities a,
		lateral (values (a.added->>'name'), (a.removed->>'name')) v(n)
		where a.element_id = $1 and a.kind = 'state' and n is not null`, el.ID)
	if err != nil {
		return nil, err
	}
	seen, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	c := &PhaseCorrection{Phase: cur.Name, Targets: []string{}}
	for _, st := range fl.states {
		// Mai verso un'altra fase finale: la correzione riporta la richiesta al lavoro.
		if st.ID == cur.ID || st.Category == "done" || st.Category == "cancelled" {
			continue
		}
		for _, n := range seen {
			if strings.EqualFold(n, st.Name) {
				c.Targets = append(c.Targets, st.Name)
				break
			}
		}
	}
	if len(c.Targets) == 0 {
		return nil, nil
	}
	if err := tx.QueryRow(ctx, `select count(*) from approval_requests where element_id = $1 and status = 'pending'`, el.ID).Scan(&c.OpenApprovals); err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `select coalesce(m.display_name, '') from elements e join members m on m.id = e.reporter_id where e.id = $1`, el.ID).Scan(&c.Requester)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return c, nil
}

// CorrectPhase riporta l'elemento in una fase già attraversata (vedi sopra). Solo per chi amministra i
// processi (o l'organizzazione).
func (s *Service) CorrectPhase(ctx context.Context, tx pgx.Tx, actor Actor, ref string, in CorrectPhaseInput) (*Element, error) {
	if !mayCorrectPhase(actor) {
		return nil, ErrForbidden
	}
	el, err := s.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	el, err = scanElement(tx.QueryRow(ctx, selectElement+` where e.id = $1 and e.deleted_at is null for update of e`, el.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, Required("reason", "scrivi perché correggi la fase: resta nella storia")
	}
	c, err := s.PhaseCorrectionOf(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, invalidCode("validation.element.correct_phase_not_needed", "ref", "la richiesta non è in una fase finale o fuori percorso, oppure non ha fasi a cui tornare")
	}
	to := ""
	for _, t := range c.Targets {
		if strings.EqualFold(t, strings.TrimSpace(in.To)) {
			to = t
		}
	}
	if to == "" {
		return nil, invalidCode("validation.element.correct_phase_target", "to", "si torna solo in una fase che la richiesta ha già attraversato")
	}
	fl, err := s.flowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	target, _ := findState(fl.states, to)
	if err := writeState(ctx, tx, el.ID, target, actor.MemberID); err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `update approval_requests set status = 'cancelled', closed_at = now() where element_id = $1 and status = 'pending'`, el.ID)
	if err != nil {
		return nil, err
	}
	closed := int(tag.RowsAffected())
	if err := addActivity(ctx, tx, el.ID, actor.MemberID, "state", "state",
		map[string]any{"name": target.Name, "comment": reason, "corrected": true}, map[string]any{"name": c.Phase}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "element.correct_phase", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"key": el.Key, "from": c.Phase, "to": target.Name, "reason": reason, "approvals_closed": closed}}); err != nil {
		return nil, err
	}
	if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindPhase, ElementID: el.ID, ActorID: actor.MemberID,
		Followers: true, Payload: map[string]any{"from": c.Phase, "to": target.Name, "corrected": true}}); err != nil {
		return nil, err
	}
	return s.Get(ctx, tx, SystemReader, el.ID)
}
