package engine

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
)

// «Correggi la fase»: un elemento con processo finito per errore in una fase (Ritirata, Respinta,
// Sospesa, Chiusa, ma anche In esecuzione se l'avvio è stato un errore) torna in una fase che ha già
// attraversato. Vale per tutti i tipi con processo: richieste, impatti, progetti, programmi, work
// package, incidenti, documenti controllati… È una correzione, non un passaggio: il processo non cambia e
// non nasce nessuna versione. Si va solo all'indietro, verso fasi già superate, così nessun controllo
// viene saltato; la motivazione è obbligatoria e resta nella storia e nell'audit. Le approvazioni aperte
// si chiudono e non scattano le regole di ingresso né le reazioni dei moduli: l'elemento riprende da dove
// era, non vi «entra» di nuovo.
//
// Chi può: chi amministra i processi o ha la delega su quel processo (CanConfigure), e il responsabile
// dell'elemento (correctionRoles: PM e PMO sui progetti, demand manager e PMO sulle richieste…). Chi ha
// portfolio.admin (il PMO) corregge richieste, progetti e il loro piano.
// Convive con «Riprendi» (riprendi.go), che invece aggiunge il passaggio al processo per tutti.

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
}

// CorrectPhaseInput è la correzione chiesta.
type CorrectPhaseInput struct {
	To     string `json:"to"`
	Reason string `json:"reason"`
}

// correctionRoles: i ruoli sull'elemento di chi ne è responsabile e può correggerne la fase.
var correctionRoles = map[string][]string{
	"business_request": {"demand_manager", "pmo"},
	"impact":           {"demand_manager", "pmo"},
	"project":          {"project_manager", "pmo"},
	"program":          {"program_manager", "pmo"},
	"work_package":     {"project_manager", "pmo"},
	"change_request":   {"project_manager", "pmo"},
	"milestone":        {"project_manager", "pmo"},
	"deliverable":      {"project_manager", "pmo"},
	"incident":         {"incident_lead"},
	// Lo sprint avviato per errore torna pianificato (quinta ondata): il referente del team, se ha
	// il ruolo sullo sprint. Dal backlog il referente lo può anche annullare (CancelSprint).
	"sprint": {"team_lead"},
}

// portfolioTypes: i tipi che il PMO (portfolio.admin) corregge anche senza un ruolo sull'elemento.
var portfolioTypes = []string{"business_request", "impact", "project", "program", "work_package", "change_request", "milestone", "deliverable"}

// mayCorrectPhase dice se l'attore può correggere la fase dell'elemento.
func mayCorrectPhase(ctx context.Context, tx pgx.Tx, a Actor, el *Element) (bool, error) {
	if a.Has(PermProcessAdmin) || a.Has("tenant.admin") {
		return true, nil
	}
	if a.Has(permPortfolioKey) && slices.Contains(portfolioTypes, el.TypeKey) {
		return true, nil
	}
	if roles := correctionRoles[el.TypeKey]; len(roles) > 0 && a.MemberID != "" {
		ok, err := HasRole(ctx, tx, el.ID, a.MemberID, roles)
		if err != nil || ok {
			return ok, err
		}
	}
	if el.ProcessVersionID == nil {
		return false, nil
	}
	var key string
	if err := tx.QueryRow(ctx, `select p.key from process_versions v
		join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id where v.id = $1`, *el.ProcessVersionID).Scan(&key); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return canProcessKey(ctx, tx, a, key)
}

// PhaseCorrectionOf dice se l'elemento si può correggere e verso quali fasi; nil se chi guarda non può
// correggerlo, se non ha un processo o se non ha fasi già attraversate a cui tornare.
func (s *Service) PhaseCorrectionOf(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) (*PhaseCorrection, error) {
	if el.ProcessVersionID == nil || el.StateID == nil {
		return nil, nil
	}
	if ok, err := mayCorrectPhase(ctx, tx, actor, el); err != nil || !ok {
		return nil, err
	}
	fl, err := s.flowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	cur, ok := findStateByID(fl.states, *el.StateID)
	if !ok {
		return nil, nil
	}
	closed := cur.Category == "done" || cur.Category == "cancelled" || cur.OffPath
	curAt := slices.IndexFunc(fl.states, func(x State) bool { return x.ID == cur.ID })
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
	c := &PhaseCorrection{Phase: cur.Name, Closed: closed, Targets: []string{}}
	for i, st := range fl.states {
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

// CorrectPhase riporta l'elemento in una fase già attraversata (vedi sopra), per chi può correggerla.
func (s *Service) CorrectPhase(ctx context.Context, tx pgx.Tx, actor Actor, ref string, in CorrectPhaseInput) (*Element, error) {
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
	if ok, err := mayCorrectPhase(ctx, tx, actor, el); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrForbidden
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
		return nil, invalidCode("validation.element.correct_phase_not_needed", "ref", "l'elemento non ha fasi già attraversate a cui tornare")
	}
	to := ""
	for _, t := range c.Targets {
		if strings.EqualFold(t, strings.TrimSpace(in.To)) {
			to = t
		}
	}
	if to == "" {
		return nil, invalidCode("validation.element.correct_phase_target", "to", "si torna solo in una fase che l'elemento ha già attraversato")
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
