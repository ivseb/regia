package governance

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// L'agenda prenotabile degli organi. Un organo «prenotabile» pubblica delle finestre (slots.go:
// sedute pianificate con una capienza); chi porta un progetto, una richiesta o un work package ne prenota una,
// con la nota e gli allegati dell'elemento. La prenotazione crea il punto all'ordine del giorno (scopo
// «decisione») con il meccanismo dei punti all'ordine del giorno. A seduta svolta il presidente o il segretario dichiara
// entro quando darà l'esito (le linee guida): la data diventa una scadenza, sollecitata il giorno prima e il
// giorno dopo, e un fatto dell'elemento per le regole e i cancelli. L'esito consegnato chiude la scadenza.
//
// Stati di una prenotazione: booked (la seduta non c'è ancora stata), held (la seduta si è svolta: ora si
// promette e si consegna l'esito), cancelled.

// Stati di una prenotazione.
const (
	BookingBooked    = "booked"
	BookingHeld      = "held"
	BookingCancelled = "cancelled"
)

// BookableTypes sono i tipi di elemento che si possono portare a un organo con una prenotazione.
var BookableTypes = []string{"project", "business_request", "work_package"}

// Fatti dell'elemento, per regole e cancelli.
const (
	FactOutcomeDue  = "organo.esito_atteso"
	FactOutcomeLate = "organo.esito_in_ritardo"
)

// MilestoneFunc crea (existingID vuoto) o sposta la milestone «Esito <organo>» nel piano del progetto e
// restituisce il suo id. La inietta il livello API, così la governance non importa i progetti.
type MilestoneFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, existingID, title string, date time.Time) (string, error)

// SetMilestones collega il servizio ai piani dei progetti.
func (s *Service) SetMilestones(fn MilestoneFunc) { s.milestones = fn }

// tenantToday è oggi nel fuso dell'organizzazione.
const tenantToday = `(now() at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::date`

func (s *Service) registerBookings() {
	s.Compose(s.bookedPoints)
	if s.eng == nil {
		return
	}
	for _, typ := range BookableTypes {
		s.eng.Facts(typ, s.bookingFacts)
		s.eng.DescribeFacts(typ,
			engine.FactInfo{Key: FactOutcomeDue, Name: "Esito atteso dall'organo (data promessa)", Kind: "date", Example: "2027-01-20"},
			engine.FactInfo{Key: FactOutcomeLate, Name: "L'esito promesso dall'organo è in ritardo", Kind: "bool", Values: []string{"sì", "no"}},
		)
	}
}

// bookingFacts: la data promessa più vicina tra gli esiti attesi dell'elemento e se qualcuno è in ritardo.
func (s *Service) bookingFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	var due *time.Time
	var late bool
	err := tx.QueryRow(ctx, `select min(promised_at), coalesce(bool_or(promised_at < `+tenantToday+`), false)
		from meeting_bookings where element_id = $1 and status = 'held' and promised_at is not null and delivered_at is null`, el.ID).Scan(&due, &late)
	if err != nil {
		return err
	}
	f.Set(FactOutcomeDue, due)
	f.Set(FactOutcomeLate, late)
	return nil
}

// bookedPoints è il compositore dell'ordine del giorno: i punti prenotati della seduta, nell'ordine di
// prenotazione. Chi ha prenotato ha già il punto; qui si rimette se manca, senza duplicati.
func (s *Service) bookedPoints(ctx context.Context, tx pgx.Tx, _ engine.Actor, c ComposeContext) ([]AgendaPoint, error) {
	rows, err := tx.Query(ctx, `select element_id::text from meeting_bookings where meeting_id = $1 and status = 'booked' order by booked_at, id`, c.MeetingID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make([]AgendaPoint, 0, len(ids))
	for _, id := range ids {
		out = append(out, AgendaPoint{ElementID: id, Purpose: PurposeDecision})
	}
	return out, nil
}

// BookingFile è un allegato scelto per la seduta.
type BookingFile struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SizeBytes int64  `json:"size_bytes"`
	MimeType  string `json:"mime_type"`
}

// Booking è la prenotazione di una finestra per un elemento.
type Booking struct {
	ID            string        `json:"id"`
	MeetingID     string        `json:"meeting_id"`
	ElementID     string        `json:"element_id"`
	Key           string        `json:"key"`
	Title         string        `json:"title"`
	TypeKey       string        `json:"type"`
	TypeName      string        `json:"type_name"`
	BodyID        string        `json:"body_id"`
	Body          string        `json:"body"`
	ScheduledAt   time.Time     `json:"scheduled_at"`
	MeetingStatus string        `json:"meeting_status"`
	HeldAt        *time.Time    `json:"held_at"`
	Status        string        `json:"status"`
	BookedByID    *string       `json:"booked_by_id"`
	BookedBy      *string       `json:"booked_by"`
	BookedAt      time.Time     `json:"booked_at"`
	Note          string        `json:"note"`
	Attachments   []BookingFile `json:"attachments"`
	// PromisedAt è la data (AAAA-MM-GG) entro cui l'organo darà l'esito; vuota finché non la promette.
	PromisedAt  *string `json:"promised_at"`
	PromisedBy  *string `json:"promised_by"`
	PromiseNote string  `json:"promise_note"`
	// ProposedPromise: la data che Regia propone a chi la deve dichiarare (giorni lavorativi dalla seduta).
	ProposedPromise *string    `json:"proposed_promise,omitempty"`
	DeliveredAt     *time.Time `json:"delivered_at"`
	DeliveredBy     *string    `json:"delivered_by"`
	OutcomeNote     string     `json:"outcome_note"`
	OutcomePageID   *string    `json:"outcome_page_id"`
	// DeliveredLate: l'esito è arrivato dopo la data promessa (resta visibile come tale).
	DeliveredLate *bool `json:"delivered_late"`
	// Late: la data promessa è passata e l'esito non c'è ancora.
	Late         bool       `json:"late"`
	CancelledAt  *time.Time `json:"cancelled_at"`
	CancelReason *string    `json:"cancel_reason"`
	MilestoneKey *string    `json:"milestone_key"`
	OutcomeDays  int        `json:"outcome_days"`
	// Permessi di chi guarda.
	CanCancel  bool `json:"can_cancel"`
	CanPromise bool `json:"can_promise"`
	CanDeliver bool `json:"can_deliver"`
	// ByAdmin: chi guarda amministra ma non presiede né verbalizza: promette e consegna d'ufficio, con la motivazione.
	ByAdmin              bool   `json:"by_admin,omitempty"`
	Officers             string `json:"officers,omitempty"`
	chairID, secretaryID *string
}

// WindowInfo è la finestra a cui si riferiscono le prenotazioni di una seduta.
type WindowInfo struct {
	Capacity        *int `json:"capacity"`
	DurationMinutes *int `json:"duration_minutes"`
	Booked          int  `json:"booked"`
	Free            int  `json:"free"`
}

// MeetingBookings sono le prenotazioni di una seduta, con la finestra.
type MeetingBookings struct {
	Window WindowInfo `json:"window"`
	Items  []Booking  `json:"items"`
}

const bookingFrom = `
	from meeting_bookings b
	join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
	join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
	join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id and e.deleted_at is null
		and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
	left join members bm on bm.tenant_id = b.tenant_id and bm.id = b.booked_by
	left join members pm on pm.tenant_id = b.tenant_id and pm.id = b.promised_by
	left join members dm on dm.tenant_id = b.tenant_id and dm.id = b.delivered_by
	left join elements ms on ms.tenant_id = b.tenant_id and ms.id = b.milestone_id`

const bookingCols = `b.id, b.meeting_id, e.id, coalesce(e.ref, ''), e.title, t.key, t.name, bd.id, bd.name, m.scheduled_at, m.status, m.held_at,
	b.status, b.booked_by, bm.display_name, b.booked_at, b.note,
	to_char(b.promised_at, 'YYYY-MM-DD'), pm.display_name, b.promise_note, b.delivered_at, dm.display_name, b.outcome_note, b.outcome_page_id, b.delivered_late,
	(b.status = 'held' and b.promised_at is not null and b.delivered_at is null and b.promised_at < ` + tenantToday + `),
	b.cancelled_at, b.cancel_reason, ms.ref, bd.chair_id, bd.secretary_id, bd.outcome_days`

func scanBooking(row pgx.Row) (*Booking, error) {
	var b Booking
	err := row.Scan(&b.ID, &b.MeetingID, &b.ElementID, &b.Key, &b.Title, &b.TypeKey, &b.TypeName, &b.BodyID, &b.Body, &b.ScheduledAt, &b.MeetingStatus, &b.HeldAt,
		&b.Status, &b.BookedByID, &b.BookedBy, &b.BookedAt, &b.Note,
		&b.PromisedAt, &b.PromisedBy, &b.PromiseNote, &b.DeliveredAt, &b.DeliveredBy, &b.OutcomeNote, &b.OutcomePageID, &b.DeliveredLate,
		&b.Late, &b.CancelledAt, &b.CancelReason, &b.MilestoneKey, &b.chairID, &b.secretaryID, &b.OutcomeDays)
	return &b, err
}

// loadBookings legge le prenotazioni che soddisfano la condizione (sulle tabelle b, m, bd, e) e le completa
// con allegati, permessi di chi guarda e proposta della data.
func (s *Service) loadBookings(ctx context.Context, tx pgx.Tx, actor engine.Actor, where string, args ...any) ([]Booking, error) {
	rows, err := tx.Query(ctx, `select `+bookingCols+bookingFrom+` where `+where+` order by m.scheduled_at, b.booked_at, b.id limit 500`, args...)
	if err != nil {
		return nil, err
	}
	var out []Booking
	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var cal *calendar.Calendar
	admin := engine.ActsAsAdmin(actor)
	for i := range out {
		b := &out[i]
		if b.Attachments, err = bookingFiles(ctx, tx, b.ID); err != nil {
			return nil, err
		}
		officer := (b.chairID != nil && *b.chairID == actor.MemberID) || (b.secretaryID != nil && *b.secretaryID == actor.MemberID)
		b.ByAdmin = admin && !officer
		b.CanPromise = (officer || admin) && b.Status == BookingHeld && b.DeliveredAt == nil
		b.CanDeliver = b.CanPromise
		b.CanCancel = b.Status == BookingBooked && (officer || admin || actor.Has(rbac.PortfolioAdmin) || (b.BookedByID != nil && *b.BookedByID == actor.MemberID))
		if b.ByAdmin && b.CanPromise {
			b.Officers = officersWords(ctx, tx, b.chairID, b.secretaryID)
		}
		if b.CanPromise && b.PromisedAt == nil && b.HeldAt != nil {
			if cal == nil {
				if set, err := calendar.Load(ctx, tx); err == nil {
					cal = set.Default()
				}
			}
			d := proposeDate(cal, *b.HeldAt, b.OutcomeDays)
			b.ProposedPromise = &d
		}
		if b.Attachments == nil {
			b.Attachments = []BookingFile{}
		}
	}
	if out == nil {
		out = []Booking{}
	}
	return out, nil
}

// officersWords: «presidente Giulia Sala, segretario …» per la frase «stai agendo d'ufficio al posto di».
func officersWords(ctx context.Context, tx pgx.Tx, chair, secretary *string) string {
	var who []string
	for _, p := range []struct {
		role string
		id   *string
	}{{"presidente ", chair}, {"segretario ", secretary}} {
		if p.id == nil {
			continue
		}
		var name string
		if err := tx.QueryRow(ctx, `select display_name from members where id = $1`, *p.id).Scan(&name); err == nil {
			who = append(who, p.role+name)
		}
	}
	if len(who) == 0 {
		return "chi presiede l'organo"
	}
	return strings.Join(who, ", ")
}

// proposeDate: la data proposta per l'esito, in giorni lavorativi dalla seduta (di calendario se manca il calendario).
func proposeDate(cal *calendar.Calendar, held time.Time, days int) string {
	base := time.Date(held.Year(), held.Month(), held.Day(), 0, 0, 0, 0, time.UTC)
	if cal != nil {
		return cal.AddWorkdays(base, days).Format(time.DateOnly)
	}
	return base.AddDate(0, 0, days).Format(time.DateOnly)
}

func bookingFiles(ctx context.Context, tx pgx.Tx, bookingID string) ([]BookingFile, error) {
	rows, err := tx.Query(ctx, `select a.id, a.name, a.size_bytes, a.mime_type from meeting_bookings b
		join attachments a on a.tenant_id = b.tenant_id and a.element_id = b.element_id and a.id = any(b.attachment_ids) and a.removed_at is null
		where b.id = $1 order by a.created_at, a.id`, bookingID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[BookingFile])
}

// MeetingBookings elenca le prenotazioni della seduta e dice quanti posti restano.
func (s *Service) MeetingBookings(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID string) (*MeetingBookings, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	if !uuidRe.MatchString(meetingID) {
		return nil, engine.ErrNotFound
	}
	var w WindowInfo
	err := tx.QueryRow(ctx, `select capacity, duration_minutes, (select count(*) from meeting_bookings b where b.meeting_id = m.id and b.status <> 'cancelled')::int
		from meetings m where m.id = $1`, meetingID).Scan(&w.Capacity, &w.DurationMinutes, &w.Booked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if w.Capacity != nil {
		w.Free = max(*w.Capacity-w.Booked, 0)
	}
	items, err := s.loadBookings(ctx, tx, actor, `b.meeting_id = $1`, meetingID)
	return &MeetingBookings{Window: w, Items: items}, err
}

// ElementBookings elenca le prenotazioni di un elemento (scheda «Agenda degli organi»).
func (s *Service) ElementBookings(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Booking, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	return s.loadBookings(ctx, tx, actor, `b.element_id = $1`, el.ID)
}

// BookInput è la richiesta di prenotazione.
type BookInput struct {
	Element       string   `json:"element"`
	Note          string   `json:"note"`
	AttachmentIDs []string `json:"attachment_ids"`
}

// canBook: chi può portare l'elemento a un organo. Chi lo può modificare (element.write) e ha un ruolo
// sull'elemento (PM, sponsor, demand manager, …) o l'ha aperto; il governo del portafoglio e chi amministra
// prenotano per tutti.
func canBook(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	if actor.Has(rbac.PortfolioAdmin) || engine.ActsAsAdmin(actor) {
		return true, nil
	}
	if !actor.Has(rbac.ElementWrite) || !engine.IsUUID(actor.MemberID) {
		return false, nil
	}
	if el.ReporterID != nil && *el.ReporterID == actor.MemberID {
		return true, nil
	}
	var has bool
	err := tx.QueryRow(ctx, `select exists (select 1 from stakeholders sh where sh.element_id = $1
		and (sh.member_id = $2::uuid or sh.group_id in (select member_groups($2::uuid))))`, el.ID, actor.MemberID).Scan(&has)
	return has, err
}

// Book prenota la finestra per un elemento e lo iscrive all'ordine del giorno della seduta.
func (s *Service) Book(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID string, in BookInput) (*Booking, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	if !uuidRe.MatchString(meetingID) {
		return nil, engine.ErrNotFound
	}
	var bodyID, bodyName, status string
	var bookable bool
	var capacity *int
	var at time.Time
	err := tx.QueryRow(ctx, `select m.body_id, bd.name, bd.bookable and not bd.archived, m.capacity, m.status, m.scheduled_at
		from meetings m join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id where m.id = $1 for update of m`, meetingID).
		Scan(&bodyID, &bodyName, &bookable, &capacity, &status, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !bookable || capacity == nil {
		return nil, engine.InvalidCode("validation.agenda.not_bookable", "meeting", "questa seduta non è una finestra prenotabile")
	}
	if status != Planned && status != Convened {
		return nil, engine.InvalidParams("validation.agenda.window_closed", "meeting", map[string]any{"status": StatusNames[status]}, "la finestra è %s: non si prenota più", StatusNames[status])
	}
	if at.Before(time.Now()) {
		return nil, engine.InvalidCode("validation.agenda.window_past", "meeting", "la finestra è già passata: scegline una futura")
	}
	if strings.TrimSpace(in.Element) == "" {
		return nil, engine.Required("element", "scegli l'iniziativa da portare all'organo")
	}
	el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(in.Element))
	if err != nil {
		if errors.Is(err, engine.ErrNotFound) {
			return nil, engine.NotFound("element", "element", "iniziativa inesistente")
		}
		return nil, err
	}
	if !slices.Contains(BookableTypes, el.TypeKey) {
		return nil, engine.InvalidParams("validation.agenda.element_type", "element", map[string]any{"type": el.TypeName}, "un elemento di tipo «%s» non si prenota: servono un progetto, una richiesta o un work package", el.TypeName)
	}
	if ok, err := canBook(ctx, tx, actor, el); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga")
	}
	ids, err := s.checkFiles(ctx, tx, el.ID, in.AttachmentIDs)
	if err != nil {
		return nil, err
	}
	var booked int
	if err := tx.QueryRow(ctx, `select count(*)::int from meeting_bookings where meeting_id = $1 and status <> 'cancelled'`, meetingID).Scan(&booked); err != nil {
		return nil, err
	}
	var existing *string
	var existingStatus string
	err = tx.QueryRow(ctx, `select id::text, status from meeting_bookings where meeting_id = $1 and element_id = $2`, meetingID, el.ID).Scan(&existing, &existingStatus)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if existing != nil && existingStatus != BookingCancelled {
		return nil, engine.InvalidParams("validation.agenda.already_booked", "element", map[string]any{"key": el.Key}, "%s è già prenotato in questa finestra", el.Key)
	}
	// Una sola prenotazione aperta per organo: chi ha già una finestra non ancora tenuta non ne prende un'altra.
	var other bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from meeting_bookings b join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
		where b.element_id = $1 and m.body_id = $2 and b.status = 'booked' and b.meeting_id <> $3)`, el.ID, bodyID, meetingID).Scan(&other); err != nil {
		return nil, err
	}
	if other {
		return nil, engine.InvalidParams("validation.agenda.already_booked", "element", map[string]any{"key": el.Key}, "%s è già prenotato in una finestra di %s", el.Key, bodyName)
	}
	if booked >= *capacity {
		return nil, engine.InvalidParams("validation.agenda.window_full", "meeting", map[string]any{"capacity": *capacity}, "la finestra è piena: %d iniziative su %d", booked, *capacity)
	}
	var id string
	if existing != nil {
		id = *existing
		_, err = tx.Exec(ctx, `update meeting_bookings set status = 'booked', booked_by = $2, booked_at = now(), note = $3, attachment_ids = $4,
			cancelled_at = null, cancelled_by = null, cancel_reason = null where id = $1`, id, sqlval.Nullable(actor.MemberID), note, ids)
	} else {
		err = tx.QueryRow(ctx, `insert into meeting_bookings (tenant_id, meeting_id, element_id, booked_by, note, attachment_ids)
			values (app_tenant(), $1, $2, $3, $4, $5) returning id::text`, meetingID, el.ID, sqlval.Nullable(actor.MemberID), note, ids).Scan(&id)
	}
	if err != nil {
		return nil, err
	}
	// Il punto: se c'è già (iscritto da Regia o dal segretario) la prenotazione si aggancia, altrimenti lo crea.
	var proposed bool
	var purpose string
	err = tx.QueryRow(ctx, `select proposed, purpose from meeting_items where meeting_id = $1 and element_id = $2`, meetingID, el.ID).Scan(&proposed, &purpose)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if err := s.addItem(ctx, tx, actor, meetingID, bodyName, at, el.ID, false, PurposeDecision); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	case proposed && purpose == PurposeDecision:
		if _, err := tx.Exec(ctx, `update meeting_items set proposed = false where meeting_id = $1 and element_id = $2`, meetingID, el.ID); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "booking", "book",
		map[string]any{"meeting_id": meetingID, "body": bodyName, "scheduled_at": at}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.create", id, map[string]any{"meeting_id": meetingID, "element_id": el.ID, "attachments": len(ids)}); err != nil {
		return nil, err
	}
	if officers, err := officerIDs(ctx, tx, bodyID); err == nil {
		if err := s.notifyBooking(ctx, tx, actor, el.ID, "booked", officers, meetingID, bodyName, at, ""); err != nil {
			return nil, err
		}
	}
	return s.oneBooking(ctx, tx, actor, id)
}

// checkFiles: gli allegati scelti sono dell'elemento e non rimossi.
func (s *Service) checkFiles(ctx context.Context, tx pgx.Tx, elementID string, list []string) ([]string, error) {
	seen := map[string]bool{}
	ids := []string{}
	for _, a := range list {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" || seen[a] {
			continue
		}
		if !uuidRe.MatchString(a) {
			return nil, engine.InvalidCode("validation.agenda.attachment_invalid", "attachment_ids", "un allegato scelto non è dell'iniziativa")
		}
		seen[a] = true
		ids = append(ids, a)
	}
	if len(ids) == 0 {
		return ids, nil
	}
	var n int
	if err := tx.QueryRow(ctx, `select count(*)::int from attachments where element_id = $1 and removed_at is null and id::text = any($2)`, elementID, ids).Scan(&n); err != nil {
		return nil, err
	}
	if n != len(ids) {
		return nil, engine.InvalidCode("validation.agenda.attachment_invalid", "attachment_ids", "un allegato scelto non è dell'iniziativa")
	}
	return ids, nil
}

func (s *Service) oneBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Booking, error) {
	list, err := s.loadBookings(ctx, tx, actor, `b.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

func (s *Service) auditBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "meeting_booking", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload})
}

// officerIDs sono presidente e segretario dell'organo.
func officerIDs(ctx context.Context, tx pgx.Tx, bodyID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select x::text from governance_bodies b, unnest(array[b.chair_id, b.secretary_id]) x where b.id = $1 and x is not null`, bodyID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// notifyBooking avvisa le persone indicate di un fatto della prenotazione. date è il giorno della finestra
// (o, per le promesse e i solleciti, della data promessa, già in AAAA-MM-GG in extra).
func (s *Service) notifyBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, event string, members []string, meetingID, body string, at time.Time, reason string) error {
	day, hour, err := localDay(ctx, tx, at)
	if err != nil {
		return err
	}
	p := map[string]any{"event": event, "meeting_id": meetingID, "body": body, "date": day, "time": hour}
	if reason != "" {
		p["reason"] = reason
	}
	_, err = notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: elementID, ActorID: actor.MemberID, Members: members, Payload: p})
	return err
}

// notifyDate è notifyBooking con una data già scritta (la data promessa dell'esito).
func notifyDate(ctx context.Context, tx pgx.Tx, actorID, elementID, event string, members []string, meetingID, body, date string, extra map[string]any) error {
	p := map[string]any{"event": event, "meeting_id": meetingID, "body": body, "date": date}
	for k, v := range extra {
		p[k] = v
	}
	_, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: elementID, ActorID: actorID, Members: members, Payload: p})
	return err
}

// CancelBooking annulla la prenotazione prima della seduta: il punto esce dall'ordine del giorno se non è
// deciso. Lo può fare chi ha prenotato, chi può portare l'elemento, il presidente, il segretario e il governo.
func (s *Service) CancelBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, bookingID, reason string) (*Booking, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	if !uuidRe.MatchString(meetingID) || !uuidRe.MatchString(bookingID) {
		return nil, engine.ErrNotFound
	}
	var elID, status, mStatus, bodyID, body string
	var bookedBy, chair, secretary *string
	var at time.Time
	err := tx.QueryRow(ctx, `select b.element_id::text, b.status, m.status, bd.id::text, bd.name, b.booked_by::text, bd.chair_id::text, bd.secretary_id::text, m.scheduled_at
		from meeting_bookings b join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
		join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
		where b.id = $1 and b.meeting_id = $2 for update of b`, bookingID, meetingID).Scan(&elID, &status, &mStatus, &bodyID, &body, &bookedBy, &chair, &secretary, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) > 500 {
		return nil, engine.TooLong("reason", 500, "motivazione troppo lunga")
	}
	mine := bookedBy != nil && *bookedBy == actor.MemberID
	officer := (chair != nil && *chair == actor.MemberID) || (secretary != nil && *secretary == actor.MemberID)
	allowed := mine || officer || actor.Has(rbac.PortfolioAdmin) || engine.ActsAsAdmin(actor)
	if !allowed {
		el, err := s.eng.Get(ctx, tx, actor, elID)
		if err != nil {
			return nil, err
		}
		if allowed, err = canBook(ctx, tx, actor, el); err != nil {
			return nil, err
		}
	}
	if !allowed {
		return nil, engine.ErrForbidden
	}
	if status != BookingBooked || (mStatus != Planned && mStatus != Convened) {
		return nil, engine.InvalidCode("validation.agenda.booking_locked", "booking", "la prenotazione non si annulla più: la seduta si è già tenuta")
	}
	if _, err := tx.Exec(ctx, `delete from meeting_items where meeting_id = $1 and element_id = $2 and outcome is null`, meetingID, elID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update meeting_bookings set status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = $3 where id = $1`,
		bookingID, sqlval.Nullable(actor.MemberID), sqlval.Nullable(reason)); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, elID, actor.MemberID, "booking", "cancel", map[string]any{"meeting_id": meetingID, "body": body, "scheduled_at": at}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.cancel", bookingID, map[string]any{"meeting_id": meetingID, "element_id": elID}); err != nil {
		return nil, err
	}
	// Avvisa l'altra parte: chi ha prenotato se annulla un altro, altrimenti presidente e segretario.
	who := []string{}
	if mine {
		who, _ = officerIDs(ctx, tx, bodyID)
	} else if bookedBy != nil {
		who = []string{*bookedBy}
	}
	if err := s.notifyBooking(ctx, tx, actor, elID, "booking_cancelled", who, meetingID, body, at, reason); err != nil {
		return nil, err
	}
	return s.oneBooking(ctx, tx, actor, bookingID)
}

// bookingsOnStatus: le prenotazioni seguono lo stato della seduta. Convocata o svolta: i punti prenotati
// passano in testa all'ordine del giorno, nell'ordine di prenotazione. Svolta: da qui si promette e si
// consegna l'esito. Annullata: le prenotazioni cadono e chi le aveva fatte lo sa.
func (s *Service) bookingsOnStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, to, reason string) error {
	switch to {
	case Convened, Held:
		if _, err := tx.Exec(ctx, `with ord as (
				select i.element_id, row_number() over (order by (b.booked_at is null), b.booked_at, i.ordinal, i.element_id) as n
				from meeting_items i left join meeting_bookings b on b.tenant_id = i.tenant_id and b.meeting_id = i.meeting_id
					and b.element_id = i.element_id and b.status = 'booked'
				where i.meeting_id = $1)
			update meeting_items i set ordinal = ord.n from ord where i.meeting_id = $1 and i.element_id = ord.element_id and i.ordinal <> ord.n
				and exists (select 1 from meeting_bookings b where b.meeting_id = $1 and b.status = 'booked')`, m.ID); err != nil {
			return err
		}
		if to == Held {
			_, err := tx.Exec(ctx, `update meeting_bookings set status = 'held' where meeting_id = $1 and status = 'booked'`, m.ID)
			return err
		}
	case Cancelled:
		rows, err := tx.Query(ctx, `update meeting_bookings set status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = $3
			where meeting_id = $1 and status = 'booked' returning id::text, element_id::text, booked_by::text`, m.ID, sqlval.Nullable(actor.MemberID), sqlval.Nullable(reason))
		if err != nil {
			return err
		}
		type gone struct {
			id, el string
			by     *string
		}
		var list []gone
		for rows.Next() {
			var g gone
			if err := rows.Scan(&g.id, &g.el, &g.by); err != nil {
				rows.Close()
				return err
			}
			list = append(list, g)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, g := range list {
			if err := s.auditBooking(ctx, tx, actor, "governance.booking.cancel", g.id, map[string]any{"meeting_id": m.ID, "element_id": g.el, "window_cancelled": true}); err != nil {
				return err
			}
			if g.by != nil {
				if err := s.notifyBooking(ctx, tx, actor, g.el, "window_cancelled", []string{*g.by}, m.ID, m.Body, m.ScheduledAt, reason); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// bookingRemoved: un punto prenotato è stato tolto dall'ordine del giorno: la prenotazione si annulla e lo
// sa chi l'aveva fatta.
func (s *Service) bookingRemoved(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, elementID string) error {
	var id string
	var by *string
	err := tx.QueryRow(ctx, `update meeting_bookings set status = 'cancelled', cancelled_at = now(), cancelled_by = $3, cancel_reason = 'punto tolto dall''ordine del giorno'
		where meeting_id = $1 and element_id = $2 and status = 'booked' returning id::text, booked_by::text`, m.ID, elementID, sqlval.Nullable(actor.MemberID)).Scan(&id, &by)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "booking", "removed", map[string]any{"meeting_id": m.ID, "body": m.Body, "scheduled_at": m.ScheduledAt}, nil); err != nil {
		return err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.cancel", id, map[string]any{"meeting_id": m.ID, "element_id": elementID, "removed_from_agenda": true}); err != nil {
		return err
	}
	if by == nil {
		return nil
	}
	return s.notifyBooking(ctx, tx, actor, elementID, "booking_removed", []string{*by}, m.ID, m.Body, m.ScheduledAt, "")
}

// PromiseInput è la data entro cui l'organo darà l'esito.
type PromiseInput struct {
	PromisedAt string `json:"promised_at"` // AAAA-MM-GG
	Note       string `json:"note"`
}

// Promise dichiara entro quando l'organo darà l'esito. Lo fanno il presidente o il segretario a seduta svolta;
// chi amministra lo fa d'ufficio, con la motivazione. Si può correggere finché l'esito non è consegnato.
func (s *Service) Promise(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, bookingID string, in PromiseInput) (*Booking, error) {
	b, m, err := s.officerBooking(ctx, tx, actor, meetingID, bookingID)
	if err != nil {
		return nil, err
	}
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(in.PromisedAt))
	if err != nil {
		return nil, engine.DateInvalid("promised_at", "data non valida, formato AAAA-MM-GG")
	}
	held := m.ScheduledAt
	if m.HeldAt != nil {
		held = *m.HeldAt
	}
	hd, _, err := localDay(ctx, tx, held)
	if err != nil {
		return nil, err
	}
	if in.PromisedAt < hd {
		return nil, engine.InvalidCode("validation.agenda.promise_before", "promised_at", "la data promessa non può essere prima della seduta")
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga")
	}
	if m.ByAdmin {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.promise", ElementID: b.ElementID, InPlaceOf: m.Officers,
			Members: m.officers(), Reason: note, NeedReason: true, Extra: map[string]any{"meeting_id": m.ID, "body": m.Body, "promised_at": in.PromisedAt}}); err != nil {
			return nil, err
		}
	}
	// Una data nuova riapre i solleciti.
	if _, err := tx.Exec(ctx, `update meeting_bookings set promised_at = $2, promised_by = $3, promised_on = now(), promise_note = $4,
		remind_before_at = null, remind_after_at = null where id = $1`, bookingID, day, sqlval.Nullable(actor.MemberID), note); err != nil {
		return nil, err
	}
	if err := s.syncMilestone(ctx, tx, actor, b, day); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, b.ElementID, actor.MemberID, "booking", "promise",
		map[string]any{"meeting_id": m.ID, "body": m.Body, "promised_at": in.PromisedAt}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.promise", bookingID, map[string]any{"meeting_id": m.ID, "element_id": b.ElementID, "promised_at": in.PromisedAt}); err != nil {
		return nil, err
	}
	who, err := s.bookingAudience(ctx, tx, b)
	if err != nil {
		return nil, err
	}
	if err := notifyDate(ctx, tx, actor.MemberID, b.ElementID, "promised", who, m.ID, m.Body, in.PromisedAt, nil); err != nil {
		return nil, err
	}
	return s.oneBooking(ctx, tx, actor, bookingID)
}

// bookingAudience: chi aspetta l'esito, cioè chi ha prenotato e chi segue l'elemento.
func (s *Service) bookingAudience(ctx context.Context, tx pgx.Tx, b *Booking) ([]string, error) {
	rows, err := tx.Query(ctx, `select distinct x::text from (
			select booked_by x from meeting_bookings where id = $1
			union select sh.member_id from stakeholders sh where sh.element_id = $2 and sh.member_id is not null
			union select e.reporter_id from elements e where e.id = $2 and e.reporter_id is not null
			union select w.member_id from watchers w where w.element_id = $2 and not w.muted) s where x is not null`, b.ID, b.ElementID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// syncMilestone: se l'elemento è un progetto con un piano, la milestone «Esito <organo>» segue la data promessa.
func (s *Service) syncMilestone(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *Booking, day time.Time) error {
	if s.milestones == nil || b.TypeKey != "project" {
		return nil
	}
	var existing string
	if err := tx.QueryRow(ctx, `select coalesce(milestone_id::text, '') from meeting_bookings where id = $1`, b.ID).Scan(&existing); err != nil {
		return err
	}
	// Un punto di salvataggio: se il piano non accetta la voce (nessun piano, permessi) la promessa vale lo stesso.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	id, err := s.milestones(ctx, sp, actor, b.ElementID, existing, "Esito "+b.Body, day)
	if err != nil || id == "" {
		_ = sp.Rollback(ctx)
		return nil
	}
	if err := sp.Commit(ctx); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update meeting_bookings set milestone_id = $2 where id = $1`, b.ID, id)
	return err
}

// DeliverInput è l'esito consegnato.
type DeliverInput struct {
	Note string `json:"note"`
	// Page: la pagina con le linee guida (chiave o id), facoltativa.
	Page string `json:"page"`
}

// Deliver consegna l'esito: chiude la scadenza. Se arriva dopo la data promessa resta segnato come in ritardo.
func (s *Service) Deliver(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, bookingID string, in DeliverInput) (*Booking, error) {
	b, m, err := s.officerBooking(ctx, tx, actor, meetingID, bookingID)
	if err != nil {
		return nil, err
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > 4000 {
		return nil, engine.TooLong("note", 4000, "nota troppo lunga")
	}
	var page any
	if p := strings.TrimSpace(in.Page); p != "" {
		pe, err := s.eng.Get(ctx, tx, actor, p)
		if err != nil {
			if errors.Is(err, engine.ErrNotFound) {
				return nil, engine.NotFound("page", "element", "pagina inesistente")
			}
			return nil, err
		}
		page = pe.ID
	}
	if m.ByAdmin {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.deliver", ElementID: b.ElementID, InPlaceOf: m.Officers,
			Members: m.officers(), Reason: note, NeedReason: true, Extra: map[string]any{"meeting_id": m.ID, "body": m.Body}}); err != nil {
			return nil, err
		}
	}
	var late bool
	if err := tx.QueryRow(ctx, `update meeting_bookings set delivered_at = now(), delivered_by = $2, outcome_note = $3, outcome_page_id = $4,
		delivered_late = coalesce(promised_at < `+tenantToday+`, false) where id = $1 returning delivered_late`, bookingID, sqlval.Nullable(actor.MemberID), note, page).Scan(&late); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, b.ElementID, actor.MemberID, "booking", "deliver",
		map[string]any{"meeting_id": m.ID, "body": m.Body, "late": late}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.deliver", bookingID, map[string]any{"meeting_id": m.ID, "element_id": b.ElementID, "late": late}); err != nil {
		return nil, err
	}
	who, err := s.bookingAudience(ctx, tx, b)
	if err != nil {
		return nil, err
	}
	event := "delivered"
	if late {
		event = "delivered_late"
	}
	if err := notifyDate(ctx, tx, actor.MemberID, b.ElementID, event, who, m.ID, m.Body, "", nil); err != nil {
		return nil, err
	}
	return s.oneBooking(ctx, tx, actor, bookingID)
}

// officerBooking legge la prenotazione e la seduta per le azioni di chi presiede: la seduta è svolta e
// l'esito non è ancora consegnato.
func (s *Service) officerBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, bookingID string) (*Booking, *Meeting, error) {
	if !uuidRe.MatchString(bookingID) {
		return nil, nil, engine.ErrNotFound
	}
	m, err := s.head(ctx, tx, actor, meetingID, true)
	if err != nil {
		return nil, nil, err
	}
	if !m.CanDecide {
		return nil, nil, engine.ErrForbidden
	}
	var status string
	var delivered bool
	err = tx.QueryRow(ctx, `select status, delivered_at is not null from meeting_bookings where id = $1 and meeting_id = $2 for update`, bookingID, meetingID).Scan(&status, &delivered)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if status != BookingHeld {
		return nil, nil, engine.InvalidCode("validation.agenda.promise_after", "booking", "l'esito si promette e si consegna a seduta svolta")
	}
	if delivered {
		return nil, nil, engine.InvalidCode("validation.agenda.already_delivered", "booking", "l'esito è già stato consegnato")
	}
	b, err := s.oneBooking(ctx, tx, actor, bookingID)
	return b, m, err
}

// BookingTodo è una scadenza dell'agenda per «Da fare» del presidente e del segretario.
type BookingTodo struct {
	ID        string `json:"id"`
	MeetingID string `json:"meeting_id"`
	Key       string `json:"key"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	// Kind: promise (data da dichiarare) | deliver (esito da consegnare).
	Kind string  `json:"kind"`
	Due  *string `json:"due"`
	Late bool    `json:"late"`
}

// OfficerTodos: per chi presiede o verbalizza un organo, le date da promettere e gli esiti da consegnare.
func (s *Service) OfficerTodos(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]BookingTodo, error) {
	if !engine.IsUUID(actor.MemberID) {
		return []BookingTodo{}, nil
	}
	rows, err := tx.Query(ctx, `select b.id, b.meeting_id, coalesce(e.ref, ''), e.title, bd.name,
			case when b.promised_at is null then 'promise' else 'deliver' end, to_char(b.promised_at, 'YYYY-MM-DD'),
			coalesce(b.promised_at < `+tenantToday+`, false)
		`+bookingFrom+`
		where b.status = 'held' and b.delivered_at is null and (bd.chair_id = $1 or bd.secretary_id = $1)
		order by b.promised_at nulls first, m.scheduled_at, b.id limit 100`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[BookingTodo])
	if out == nil {
		out = []BookingTodo{}
	}
	return out, err
}

func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.meeting.booked": {It: "{actor} ha prenotato per {key} la finestra del {date} alle {time} di {body}",
			En: "{actor} booked the {date} slot at {time} of {body} for {key}"},
		"notify.meeting.booking_cancelled": {It: "{actor} ha annullato la prenotazione di {key} alla finestra del {date} di {body}",
			En: "{actor} cancelled the booking of {key} for the {date} slot of {body}"},
		"notify.meeting.booking_removed": {It: "{key} è stato tolto dall'ordine del giorno di {body} del {date}: la prenotazione è annullata",
			En: "{key} was removed from the agenda of {body} on {date}: the booking is cancelled"},
		"notify.meeting.window_cancelled": {It: "La finestra di {body} del {date} è stata annullata e la prenotazione di {key} cade: {reason}",
			En: "The {body} slot on {date} was cancelled and the booking of {key} falls: {reason}"},
		"notify.meeting.promised": {It: "{actor} ha promesso per il {date} l'esito di {body} su {key}",
			En: "{actor} promised the outcome of {body} on {key} by {date}"},
		"notify.meeting.remind_before": {It: "L'esito di {body} su {key} è atteso per il {date}",
			En: "The outcome of {body} on {key} is due on {date}"},
		"notify.meeting.remind_after": {It: "L'esito di {body} su {key} era atteso per il {date} e non è ancora stato consegnato",
			En: "The outcome of {body} on {key} was due on {date} and has not been delivered yet"},
		"notify.meeting.delivered": {It: "{actor} ha consegnato l'esito di {body} su {key}",
			En: "{actor} delivered the outcome of {body} on {key}"},
		"notify.meeting.delivered_late": {It: "{actor} ha consegnato in ritardo l'esito di {body} su {key}",
			En: "{actor} delivered the outcome of {body} on {key} late"},
	})
}
