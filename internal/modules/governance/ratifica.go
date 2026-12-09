package governance

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
)

// Ratifica in seduta delle decisioni prese fuori seduta (C12). Un organo con ratify_offsession vede tornare alla
// seduta successiva i passi di approvazione che ha deciso fuori seduta (da un suo membro, per esempio la presidente
// con l'urgenza): la seduta li ratifica o no. La non ratifica non annulla nulla da sola: lascia un'attività, una
// notifica al richiedente e il fatto «ratifica_negata» sull'elemento, e propone di rivedere la deroga.
//
// Qui sta il modello (cosa c'è da ratificare, come si registra la ratifica); il punto in agenda e l'esito della
// seduta li collega il composer dell'agenda (agenda.go) con OffSessionToRatify e RecordRatification.

// Esiti della ratifica.
const (
	Ratified    = "ratificata"
	NotRatified = "non_ratificata"
)

// RatifyStep è una decisione presa fuori seduta da ratificare.
type RatifyStep struct {
	StepID    string    `json:"step_id"`
	RequestID string    `json:"request_id"`
	Key       string    `json:"key"` // EV-n o DER-n della deroga o eccezione; vuoto per gli altri soggetti
	Label     string    `json:"label"`
	Decision  string    `json:"decision"`
	Comment   string    `json:"comment"`
	DecidedBy string    `json:"decided_by"`
	DecidedAt time.Time `json:"decided_at"`
}

// RatifyItem è un elemento con le decisioni fuori seduta da ratificare: un punto dell'ordine del giorno. Per le
// eccezioni sulle vulnerabilità l'elemento è l'applicazione, e Numbers porta i numeri EV-n.
type RatifyItem struct {
	ElementID    string       `json:"element_id"`
	ElementKey   string       `json:"element_key"`
	ElementTitle string       `json:"element_title"`
	Subject      string       `json:"subject"`
	Numbers      []string     `json:"numbers"`
	Steps        []RatifyStep `json:"steps"`
}

// OffSessionToRatify elenca, per elemento, le decisioni prese dall'organo fuori seduta (meeting_id nullo) e non
// ancora ratificate. Vuoto se l'organo non ratifica (ratify_offsession spento) o non c'è nulla.
func OffSessionToRatify(ctx context.Context, tx pgx.Tx, bodyID string) ([]RatifyItem, error) {
	rows, err := tx.Query(ctx, `
		select st.id::text, rq.id::text, rq.element_id::text, e.ref, e.title, rq.subject, rq.stage,
		       st.decision, coalesce(st.comment, ''), st.decided_at, coalesce(m.display_name, ''),
		       coalesce((select 'EV-' || x.number from vuln_exceptions x where x.tenant_id = rq.tenant_id and x.approval_request_id = rq.id),
		                (select de.ref from ext_exception ex join elements de on de.tenant_id = ex.tenant_id and de.id = ex.element_id
		                   where ex.tenant_id = rq.tenant_id and ex.approval_request_id = rq.id), '')
		from governance_bodies b
		join approval_steps st on st.tenant_id = b.tenant_id and st.approver_body_id = b.id
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null
		left join members m on m.tenant_id = st.tenant_id and m.id = st.decided_by
		where b.id::text = $1 and b.ratify_offsession and st.meeting_id is null and st.ratification_outcome is null
		  and st.decision in ('approved', 'approved_with_conditions', 'rejected') and st.decided_by is not null
		  and (b.ratify_offsession_from is null or st.decided_at >= b.ratify_offsession_from)
		order by st.decided_at, st.ordinal`, bodyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RatifyItem
	idx := map[string]int{}
	for rows.Next() {
		var el RatifyItem
		var st RatifyStep
		if err := rows.Scan(&st.StepID, &st.RequestID, &el.ElementID, &el.ElementKey, &el.ElementTitle, &el.Subject, &st.Label,
			&st.Decision, &st.Comment, &st.DecidedAt, &st.DecidedBy, &st.Key); err != nil {
			return nil, err
		}
		i, ok := idx[el.ElementID]
		if !ok {
			el.Numbers, el.Steps = []string{}, []RatifyStep{}
			out = append(out, el)
			i = len(out) - 1
			idx[el.ElementID] = i
		}
		if st.Key != "" && !slices.Contains(out[i].Numbers, st.Key) {
			out[i].Numbers = append(out[i].Numbers, st.Key)
		}
		out[i].Steps = append(out[i].Steps, st)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []RatifyItem{}
	}
	return out, nil
}

// RecordRatification registra l'esito della ratifica di un elemento in una seduta: segna i passi decisi fuori
// seduta dall'organo della seduta, scrive un'attività sull'elemento, avvisa chi aveva chiesto e scrive l'audit.
// «Non ratificata» non annulla nulla: lascia il fatto ratifica_negata (che le regole possono leggere) e una
// notifica che propone di rivedere la deroga. È idempotente: se non c'è più nulla da ratificare non fa nulla.
func RecordRatification(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, elementID, outcome, note string) error {
	if outcome != Ratified && outcome != NotRatified {
		return engine.InvalidValue("outcome", "l'esito della ratifica è «ratificata» o «non ratificata»")
	}
	var bodyID, bodyName string
	err := tx.QueryRow(ctx, `select m.body_id::text, b.name from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
		where m.id::text = $1`, meetingID).Scan(&bodyID, &bodyName)
	if err != nil {
		if err == pgx.ErrNoRows {
			return engine.ErrNotFound
		}
		return err
	}
	rows, err := tx.Query(ctx, `
		update approval_steps st set ratified_meeting_id = $1::uuid, ratified_at = now(), ratification_outcome = $4
		from approval_requests rq
		where rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.element_id::text = $2
		  and st.approver_body_id::text = $3 and st.meeting_id is null and st.ratification_outcome is null
		  and st.decision in ('approved', 'approved_with_conditions', 'rejected') and st.decided_by is not null
		returning st.id::text, rq.requested_by::text, rq.stage`, meetingID, elementID, bodyID, outcome)
	if err != nil {
		return err
	}
	type done struct {
		step      string
		requester *string
		label     string
	}
	var list []done
	for rows.Next() {
		var d done
		if err := rows.Scan(&d.step, &d.requester, &d.label); err != nil {
			rows.Close()
			return err
		}
		list = append(list, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(list) == 0 {
		return nil
	}
	steps := make([]string, len(list))
	var members []string
	label := ""
	for i, d := range list {
		steps[i], label = d.step, d.label
		if d.requester != nil && !slices.Contains(members, *d.requester) {
			members = append(members, *d.requester)
		}
	}
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "ratification", outcome,
		map[string]any{"meeting_id": meetingID, "body": bodyName, "steps": len(list), "note": note}, nil); err != nil {
		return err
	}
	event := "ratified"
	if outcome == NotRatified {
		event = "not_ratified"
	}
	if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: elementID, ActorID: actor.MemberID, Members: members,
		Payload: map[string]any{"event": event, "stage": label, "body": bodyName, "meeting_id": meetingID, "note": note}}); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "governance.ratification." + outcome, EntityType: "meeting", EntityID: meetingID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"element_id": elementID, "outcome": outcome, "steps": steps, "note": note}})
}

// composeRatify è il compositore dell'ordine del giorno per la ratifica: alla convocazione di una seduta di un organo
// con ratify_offsession aggiunge un punto «Ratifica» per ogni elemento con decisioni prese fuori seduta e non ancora
// ratificate. Un elemento che è già all'ordine del giorno della seduta (per esempio da decidere) non ne ha un secondo:
// la seduta lo vede comunque, e la ratifica resta per la seduta successiva.
func (s *Service) composeRatify(ctx context.Context, tx pgx.Tx, _ engine.Actor, c ComposeContext) ([]AgendaPoint, error) {
	var on bool
	if err := tx.QueryRow(ctx, `select ratify_offsession from governance_bodies where id::text = $1`, c.BodyID).Scan(&on); err != nil || !on {
		return nil, err
	}
	items, err := OffSessionToRatify(ctx, tx, c.BodyID)
	if err != nil {
		return nil, err
	}
	out := make([]AgendaPoint, 0, len(items))
	for _, it := range items {
		out = append(out, AgendaPoint{ElementID: it.ElementID, Purpose: PurposeRatify})
	}
	return out, nil
}

// onRatifyDecision: l'esito del punto «Ratifica» segna le decisioni ratificate o no; il rinvio le lascia per la
// seduta successiva.
func (s *Service) onRatifyDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, d ItemDecision) error {
	switch d.Outcome {
	case "approved":
		return RecordRatification(ctx, tx, actor, d.MeetingID, d.ElementID, Ratified, d.Note)
	case "rejected":
		return RecordRatification(ctx, tx, actor, d.MeetingID, d.ElementID, NotRatified, d.Note)
	}
	return nil
}
