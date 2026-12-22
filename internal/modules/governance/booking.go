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
	"regia/internal/modules/governance/internal/govsql"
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
	FactOutcomeDue  = "board.outcome_due"
	FactOutcomeLate = "board.outcome_late"
)

// MilestoneFunc crea (existingID vuoto) o sposta la milestone «Esito <organo>» nel piano del progetto e
// restituisce il suo id. La inietta il livello API, così la governance non importa i progetti.
type MilestoneFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, existingID, title string, date time.Time) (string, error)

// SetMilestones collega il servizio ai piani dei progetti.
func (s *Service) SetMilestones(fn MilestoneFunc) { s.milestones = fn }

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
	r, err := govsql.New(tx).OutcomeFacts(ctx, el.ID)
	if err != nil {
		return err
	}
	due, late := r.Due, r.Late
	f.Set(FactOutcomeDue, due)
	f.Set(FactOutcomeLate, late)
	return nil
}

// bookedPoints è il compositore dell'ordine del giorno: i punti prenotati della seduta, nell'ordine di
// prenotazione. Chi ha prenotato ha già il punto; qui si rimette se manca, senza duplicati.
func (s *Service) bookedPoints(ctx context.Context, tx pgx.Tx, _ engine.Actor, c ComposeContext) ([]AgendaPoint, error) {
	ids, err := govsql.New(tx).BookedElements(ctx, c.MeetingID)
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

// newBooking compone la prenotazione dalle colonne della lettura; permessi e allegati li aggiunge completeBookings.
func newBooking(r govsql.BookingByIDRow) Booking {
	return Booking{ID: r.ID, MeetingID: r.MeetingID, ElementID: r.ElementID, Key: r.Key, Title: r.Title, TypeKey: r.TypeKey, TypeName: r.TypeName,
		BodyID: r.BodyID, Body: r.Body, ScheduledAt: r.ScheduledAt, MeetingStatus: r.MeetingStatus, HeldAt: r.HeldAt, Status: r.Status,
		BookedByID: r.BookedByID, BookedBy: r.BookedBy, BookedAt: r.BookedAt, Note: r.Note, PromisedAt: r.PromisedAt, PromisedBy: r.PromisedBy,
		PromiseNote: r.PromiseNote, DeliveredAt: r.DeliveredAt, DeliveredBy: r.DeliveredBy, OutcomeNote: r.OutcomeNote, OutcomePageID: r.OutcomePageID,
		DeliveredLate: r.DeliveredLate, Late: r.Late, CancelledAt: r.CancelledAt, CancelReason: r.CancelReason, MilestoneKey: r.MilestoneKey,
		chairID: r.ChairID, secretaryID: r.SecretaryID, OutcomeDays: int(r.OutcomeDays)}
}

// bookingsOfMeeting, bookingsOfElement e oneBooking leggono le prenotazioni con le stesse colonne e le completano.
func (s *Service) bookingsOfMeeting(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID string) ([]Booking, error) {
	rows, err := govsql.New(tx).BookingsByMeeting(ctx, meetingID)
	if err != nil {
		return nil, err
	}
	out := make([]Booking, len(rows))
	for i, r := range rows {
		out[i] = newBooking(govsql.BookingByIDRow(r))
	}
	return s.completeBookings(ctx, tx, actor, out)
}

func (s *Service) bookingsOfElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) ([]Booking, error) {
	rows, err := govsql.New(tx).BookingsByElement(ctx, elementID)
	if err != nil {
		return nil, err
	}
	out := make([]Booking, len(rows))
	for i, r := range rows {
		out[i] = newBooking(govsql.BookingByIDRow(r))
	}
	return s.completeBookings(ctx, tx, actor, out)
}

// completeBookings completa le prenotazioni con allegati, permessi di chi guarda e proposta della data.
func (s *Service) completeBookings(ctx context.Context, tx pgx.Tx, actor engine.Actor, out []Booking) ([]Booking, error) {
	var err error
	var cal *calendar.Calendar
	for i := range out {
		b := &out[i]
		if b.Attachments, err = bookingFiles(ctx, tx, b.ID); err != nil {
			return nil, err
		}
		b.setPermissions(actor)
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
	}
	return out, nil
}

// setPermissions dice cosa può fare chi guarda: chi presiede o verbalizza l'organo, chi amministra e (per
// annullare) chi ha prenotato o governa il portafoglio.
func (b *Booking) setPermissions(actor engine.Actor) {
	admin := engine.ActsAsAdmin(actor)
	officer := (b.chairID != nil && *b.chairID == actor.MemberID) || (b.secretaryID != nil && *b.secretaryID == actor.MemberID)
	b.ByAdmin = admin && !officer
	b.CanPromise = (officer || admin) && b.Status == BookingHeld && b.DeliveredAt == nil
	b.CanDeliver = b.CanPromise
	b.CanCancel = b.Status == BookingBooked && (officer || admin || actor.Has(rbac.PortfolioAdmin) || (b.BookedByID != nil && *b.BookedByID == actor.MemberID))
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
		if name, err := govsql.New(tx).MemberName(ctx, *p.id); err == nil {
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
	rows, err := govsql.New(tx).BookingFiles(ctx, bookingID)
	if err != nil {
		return nil, err
	}
	out := make([]BookingFile, len(rows))
	for i, r := range rows {
		out[i] = BookingFile(r)
	}
	return out, nil
}

// MeetingBookings elenca le prenotazioni della seduta e dice quanti posti restano.
func (s *Service) MeetingBookings(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID string) (*MeetingBookings, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	if !uuidRe.MatchString(meetingID) {
		return nil, engine.ErrNotFound
	}
	win, err := govsql.New(tx).MeetingWindow(ctx, meetingID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	w := WindowInfo{Booked: int(win.Booked)}
	if win.Capacity != nil {
		c := int(*win.Capacity)
		w.Capacity = &c
	}
	if win.DurationMinutes != nil {
		d := int(*win.DurationMinutes)
		w.DurationMinutes = &d
	}
	if w.Capacity != nil {
		w.Free = max(*w.Capacity-w.Booked, 0)
	}
	items, err := s.bookingsOfMeeting(ctx, tx, actor, meetingID)
	return &MeetingBookings{Window: w, Items: items}, err
}

// ElementBookings elenca le prenotazioni di un elemento (scheda «Agenda degli organi»).
func (s *Service) ElementBookings(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Booking, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	return s.bookingsOfElement(ctx, tx, actor, el.ID)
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
	return govsql.New(tx).HoldsRoleOn(ctx, govsql.HoldsRoleOnParams{ElementID: el.ID, MemberID: actor.MemberID})
}

// Book prenota la finestra per un elemento e lo iscrive all'ordine del giorno della seduta.
func (s *Service) Book(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID string, in BookInput) (*Booking, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	if !uuidRe.MatchString(meetingID) {
		return nil, engine.ErrNotFound
	}
	q := govsql.New(tx)
	win, err := lockBookableWindow(ctx, q, meetingID)
	if err != nil {
		return nil, err
	}
	bodyID, bodyName, at := win.BodyID, win.Name, win.ScheduledAt
	el, err := s.bookableElement(ctx, tx, actor, in.Element)
	if err != nil {
		return nil, err
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga")
	}
	ids, err := s.checkFiles(ctx, tx, el.ID, in.AttachmentIDs)
	if err != nil {
		return nil, err
	}
	existing, err := checkBookingRoom(ctx, q, meetingID, el, win)
	if err != nil {
		return nil, err
	}
	var id string
	if existing != nil {
		id = *existing
		err = q.RebookBooking(ctx, govsql.RebookBookingParams{ID: id, BookedBy: sqlval.OptionalString(actor.MemberID), Note: note, AttachmentIds: ids})
	} else {
		id, err = q.CreateBooking(ctx, govsql.CreateBookingParams{MeetingID: meetingID, ElementID: el.ID, BookedBy: sqlval.OptionalString(actor.MemberID),
			Note: note, AttachmentIds: ids})
	}
	if err != nil {
		return nil, err
	}
	if err := s.attachBookingToAgenda(ctx, tx, q, actor, meetingID, bodyName, at, el.ID); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "booking", "book",
		meetingFact{MeetingID: meetingID, Body: bodyName, ScheduledAt: at}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.create", id,
		struct {
			MeetingID   string `json:"meeting_id"`
			ElementID   string `json:"element_id"`
			Attachments int    `json:"attachments"`
		}{meetingID, el.ID, len(ids)}); err != nil {
		return nil, err
	}
	if officers, err := officerIDs(ctx, tx, bodyID); err == nil {
		if err := s.notifyBooking(ctx, tx, actor, el.ID, "booked", officers, meetingID, bodyName, at, ""); err != nil {
			return nil, err
		}
	}
	return s.oneBooking(ctx, tx, actor, id)
}

// lockBookableWindow blocca la seduta e garantisce che sia una finestra prenotabile, aperta e futura.
func lockBookableWindow(ctx context.Context, q *govsql.Queries, meetingID string) (govsql.LockMeetingForBookingRow, error) {
	win, err := q.LockMeetingForBooking(ctx, meetingID)
	if errors.Is(err, pgx.ErrNoRows) {
		return win, engine.ErrNotFound
	}
	if err != nil {
		return win, err
	}
	if !win.Bookable || win.Capacity == nil {
		return win, engine.InvalidCode("validation.agenda.not_bookable", "meeting", "questa seduta non è una finestra prenotabile")
	}
	if win.Status != Planned && win.Status != Convened {
		return win, engine.InvalidParams("validation.agenda.window_closed", "meeting", map[string]any{"status": StatusNames[win.Status]}, "la finestra è %s: non si prenota più", StatusNames[win.Status])
	}
	if win.ScheduledAt.Before(time.Now()) {
		return win, engine.InvalidCode("validation.agenda.window_past", "meeting", "la finestra è già passata: scegline una futura")
	}
	return win, nil
}

// bookableElement carica l'elemento indicato e verifica che sia di un tipo prenotabile e che l'attore possa portarlo all'organo.
func (s *Service) bookableElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	if strings.TrimSpace(ref) == "" {
		return nil, engine.Required("element", "scegli l'iniziativa da portare all'organo")
	}
	el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(ref))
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
	return el, nil
}

// checkBookingRoom verifica doppie prenotazioni e capienza; restituisce l'eventuale prenotazione annullata da riaprire.
func checkBookingRoom(ctx context.Context, q *govsql.Queries, meetingID string, el *engine.Element, win govsql.LockMeetingForBookingRow) (*string, error) {
	booked, err := q.CountActiveBookings(ctx, meetingID)
	if err != nil {
		return nil, err
	}
	var existing *string
	var existingStatus string
	prev, err := q.ExistingBooking(ctx, govsql.ExistingBookingParams{MeetingID: meetingID, ElementID: el.ID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		existing, existingStatus = &prev.ID, prev.Status
	}
	if existing != nil && existingStatus != BookingCancelled {
		return nil, engine.InvalidParams("validation.agenda.already_booked", "element", map[string]any{"key": el.Key}, "%s è già prenotato in questa finestra", el.Key)
	}
	// Una sola prenotazione aperta per organo: chi ha già una finestra non ancora tenuta non ne prende un'altra.
	other, err := q.HasOtherOpenBooking(ctx, govsql.HasOtherOpenBookingParams{ElementID: el.ID, BodyID: win.BodyID, MeetingID: meetingID})
	if err != nil {
		return nil, err
	}
	if other {
		return nil, engine.InvalidParams("validation.agenda.already_booked", "element", map[string]any{"key": el.Key}, "%s è già prenotato in una finestra di %s", el.Key, win.Name)
	}
	if int(booked) >= int(*win.Capacity) {
		return nil, engine.InvalidParams("validation.agenda.window_full", "meeting", map[string]any{"capacity": *win.Capacity}, "la finestra è piena: %d iniziative su %d", booked, *win.Capacity)
	}
	return existing, nil
}

// attachBookingToAgenda aggancia la prenotazione al punto già iscritto (da Regia o dal segretario), altrimenti lo crea.
func (s *Service) attachBookingToAgenda(ctx context.Context, tx pgx.Tx, q *govsql.Queries, actor engine.Actor, meetingID, bodyName string, at time.Time, elementID string) error {
	item, err := q.ItemProposal(ctx, govsql.ItemProposalParams{MeetingID: meetingID, ElementID: elementID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return s.addItem(ctx, tx, actor, meetingID, bodyName, at, elementID, false, PurposeDecision)
	case err != nil:
		return err
	case item.Proposed && item.Purpose == PurposeDecision:
		return q.ConfirmItem(ctx, govsql.ConfirmItemParams{MeetingID: meetingID, ElementID: elementID})
	}
	return nil
}

// meetingFact è il fatto che compare nella storia dell'elemento prenotato, annullato o tolto dall'ordine del giorno.
type meetingFact struct {
	MeetingID   string    `json:"meeting_id"`
	Body        string    `json:"body"`
	ScheduledAt time.Time `json:"scheduled_at"`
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
	n, err := govsql.New(tx).CountElementAttachments(ctx, govsql.CountElementAttachmentsParams{ElementID: elementID, Ids: ids})
	if err != nil {
		return nil, err
	}
	if int(n) != len(ids) {
		return nil, engine.InvalidCode("validation.agenda.attachment_invalid", "attachment_ids", "un allegato scelto non è dell'iniziativa")
	}
	return ids, nil
}

func (s *Service) oneBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Booking, error) {
	rows, err := govsql.New(tx).BookingByID(ctx, id)
	if err != nil {
		return nil, err
	}
	list := make([]Booking, len(rows))
	for i, r := range rows {
		list[i] = newBooking(r)
	}
	if list, err = s.completeBookings(ctx, tx, actor, list); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// auditBooking scrive nel registro un fatto della prenotazione; payload è la struct del fatto.
func (s *Service) auditBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "meeting_booking", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// officerIDs sono presidente e segretario dell'organo.
func officerIDs(ctx context.Context, tx pgx.Tx, bodyID string) ([]string, error) {
	return govsql.New(tx).OfficerIDs(ctx, bodyID)
}

// notifyBooking avvisa le persone indicate di un fatto della prenotazione. date è il giorno della finestra
// (o, per le promesse e i solleciti, della data promessa, già in AAAA-MM-GG in extra).
func (s *Service) notifyBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, event string, members []string, meetingID, body string, at time.Time, reason string) error {
	day, hour, err := localDay(ctx, tx, at)
	if err != nil {
		return err
	}
	p := bookingNotice{Event: event, MeetingID: meetingID, Body: body, Date: day, Time: &hour, Reason: reason}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: elementID, ActorID: actor.MemberID, Members: members}, p)
	return err
}

// bookingNotice è il contenuto degli avvisi sulla prenotazione. Time e Before ci sono solo quando servono: la data
// promessa dell'esito non ha un'ora.
type bookingNotice struct {
	Event     string  `json:"event"`
	MeetingID string  `json:"meeting_id"`
	Body      string  `json:"body"`
	Date      string  `json:"date"`
	Time      *string `json:"time,omitempty"`
	Before    *string `json:"before,omitempty"`
	Reason    string  `json:"reason,omitempty"`
}

// notifyDate è notifyBooking con una data già scritta (la data promessa dell'esito); clock e before servono
// allo spostamento di una finestra.
func notifyDate(ctx context.Context, tx pgx.Tx, actorID, elementID, event string, members []string, meetingID, body, date string, clock, before *string) error {
	p := bookingNotice{Event: event, MeetingID: meetingID, Body: body, Date: date, Time: clock, Before: before}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: elementID, ActorID: actorID, Members: members}, p)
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
	q := govsql.New(tx)
	bk, err := q.LockBookingForCancel(ctx, govsql.LockBookingForCancelParams{ID: bookingID, MeetingID: meetingID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	elID, status, mStatus, bodyID, body := bk.ElementID, bk.Status, bk.MeetingStatus, bk.BodyID, bk.Body
	bookedBy, chair, secretary, at := bk.BookedBy, bk.ChairID, bk.SecretaryID, bk.ScheduledAt
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) > 500 {
		return nil, engine.TooLong("reason", 500, "motivazione troppo lunga")
	}
	mine := bookedBy != nil && *bookedBy == actor.MemberID
	if err := s.requireCancelRight(ctx, tx, actor, mine, elID, chair, secretary); err != nil {
		return nil, err
	}
	if status != BookingBooked || (mStatus != Planned && mStatus != Convened) {
		return nil, engine.InvalidCode("validation.agenda.booking_locked", "booking", "la prenotazione non si annulla più: la seduta si è già tenuta")
	}
	if err := q.DeleteUndecidedItem(ctx, govsql.DeleteUndecidedItemParams{MeetingID: meetingID, ElementID: elID}); err != nil {
		return nil, err
	}
	if err := q.CancelBooking(ctx, govsql.CancelBookingParams{ID: bookingID, CancelledBy: sqlval.OptionalString(actor.MemberID), Reason: sqlval.OptionalString(reason)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, elID, actor.MemberID, "booking", "cancel", meetingFact{MeetingID: meetingID, Body: body, ScheduledAt: at}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.cancel", bookingID, struct {
		MeetingID string `json:"meeting_id"`
		ElementID string `json:"element_id"`
	}{meetingID, elID}); err != nil {
		return nil, err
	}
	if err := s.notifyCancelled(ctx, tx, actor, mine, bookedBy, bodyID, elID, meetingID, body, at, reason); err != nil {
		return nil, err
	}
	return s.oneBooking(ctx, tx, actor, bookingID)
}

// requireCancelRight lascia annullare a chi ha prenotato, ai responsabili dell'organo, al governo e a chi può portare l'elemento.
func (s *Service) requireCancelRight(ctx context.Context, tx pgx.Tx, actor engine.Actor, mine bool, elID string, chair, secretary *string) error {
	officer := (chair != nil && *chair == actor.MemberID) || (secretary != nil && *secretary == actor.MemberID)
	allowed := mine || officer || actor.Has(rbac.PortfolioAdmin) || engine.ActsAsAdmin(actor)
	if !allowed {
		el, err := s.eng.Get(ctx, tx, actor, elID)
		if err != nil {
			return err
		}
		if allowed, err = canBook(ctx, tx, actor, el); err != nil {
			return err
		}
	}
	if !allowed {
		return engine.ErrForbidden
	}
	return nil
}

// notifyCancelled avvisa l'altra parte: chi ha prenotato se annulla un altro, altrimenti presidente e segretario.
func (s *Service) notifyCancelled(ctx context.Context, tx pgx.Tx, actor engine.Actor, mine bool, bookedBy *string, bodyID, elID, meetingID, body string, at time.Time, reason string) error {
	who := []string{}
	if mine {
		who, _ = officerIDs(ctx, tx, bodyID)
	} else if bookedBy != nil {
		who = []string{*bookedBy}
	}
	return s.notifyBooking(ctx, tx, actor, elID, "booking_cancelled", who, meetingID, body, at, reason)
}

// bookingsOnStatus: le prenotazioni seguono lo stato della seduta. Convocata o svolta: i punti prenotati
// passano in testa all'ordine del giorno, nell'ordine di prenotazione. Svolta: da qui si promette e si
// consegna l'esito. Annullata: le prenotazioni cadono e chi le aveva fatte lo sa.
func (s *Service) bookingsOnStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, to, reason string) error {
	q := govsql.New(tx)
	switch to {
	case Convened, Held:
		if err := q.ReorderBookedItems(ctx, m.ID); err != nil {
			return err
		}
		if to == Held {
			return q.HoldBookings(ctx, m.ID)
		}
	case Cancelled:
		list, err := q.CancelWindowBookings(ctx, govsql.CancelWindowBookingsParams{MeetingID: m.ID, CancelledBy: sqlval.OptionalString(actor.MemberID), Reason: sqlval.OptionalString(reason)})
		if err != nil {
			return err
		}
		for _, g := range list {
			if err := s.auditBooking(ctx, tx, actor, "governance.booking.cancel", g.ID, struct {
				MeetingID       string `json:"meeting_id"`
				ElementID       string `json:"element_id"`
				WindowCancelled bool   `json:"window_cancelled"`
			}{m.ID, g.ElementID, true}); err != nil {
				return err
			}
			if g.BookedBy != nil {
				if err := s.notifyBooking(ctx, tx, actor, g.ElementID, "window_cancelled", []string{*g.BookedBy}, m.ID, m.Body, m.ScheduledAt, reason); err != nil {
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
	removed, err := govsql.New(tx).RemoveBookedItem(ctx, govsql.RemoveBookedItemParams{MeetingID: m.ID, ElementID: elementID, CancelledBy: sqlval.OptionalString(actor.MemberID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	id, by := removed.ID, removed.BookedBy
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "booking", "removed", meetingFact{MeetingID: m.ID, Body: m.Body, ScheduledAt: m.ScheduledAt}, nil); err != nil {
		return err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.cancel", id, struct {
		MeetingID         string `json:"meeting_id"`
		ElementID         string `json:"element_id"`
		RemovedFromAgenda bool   `json:"removed_from_agenda"`
	}{m.ID, elementID, true}); err != nil {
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
	if err := govsql.New(tx).PromiseBooking(ctx, govsql.PromiseBookingParams{ID: bookingID, PromisedAt: &day, PromisedBy: sqlval.OptionalString(actor.MemberID), Note: note}); err != nil {
		return nil, err
	}
	if err := s.syncMilestone(ctx, tx, actor, b, day); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, b.ElementID, actor.MemberID, "booking", "promise",
		struct {
			MeetingID  string `json:"meeting_id"`
			Body       string `json:"body"`
			PromisedAt string `json:"promised_at"`
		}{m.ID, m.Body, in.PromisedAt}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.promise", bookingID, struct {
		MeetingID  string `json:"meeting_id"`
		ElementID  string `json:"element_id"`
		PromisedAt string `json:"promised_at"`
	}{m.ID, b.ElementID, in.PromisedAt}); err != nil {
		return nil, err
	}
	who, err := s.bookingAudience(ctx, tx, b)
	if err != nil {
		return nil, err
	}
	if err := notifyDate(ctx, tx, actor.MemberID, b.ElementID, "promised", who, m.ID, m.Body, in.PromisedAt, nil, nil); err != nil {
		return nil, err
	}
	return s.oneBooking(ctx, tx, actor, bookingID)
}

// bookingAudience: chi aspetta l'esito, cioè chi ha prenotato e chi segue l'elemento.
func (s *Service) bookingAudience(ctx context.Context, tx pgx.Tx, b *Booking) ([]string, error) {
	return govsql.New(tx).BookingAudience(ctx, govsql.BookingAudienceParams{BookingID: b.ID, ElementID: b.ElementID})
}

// syncMilestone: se l'elemento è un progetto con un piano, la milestone «Esito <organo>» segue la data promessa.
func (s *Service) syncMilestone(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *Booking, day time.Time) error {
	if s.milestones == nil || b.TypeKey != "project" {
		return nil
	}
	q := govsql.New(tx)
	existing, err := q.BookingMilestone(ctx, b.ID)
	if err != nil {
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
	return q.SetBookingMilestone(ctx, govsql.SetBookingMilestoneParams{ID: b.ID, MilestoneID: &id})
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
	var page *string
	if p := strings.TrimSpace(in.Page); p != "" {
		pe, err := s.eng.Get(ctx, tx, actor, p)
		if err != nil {
			if errors.Is(err, engine.ErrNotFound) {
				return nil, engine.NotFound("page", "element", "pagina inesistente")
			}
			return nil, err
		}
		page = &pe.ID
	}
	if m.ByAdmin {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.deliver", ElementID: b.ElementID, InPlaceOf: m.Officers,
			Members: m.officers(), Reason: note, NeedReason: true, Extra: map[string]any{"meeting_id": m.ID, "body": m.Body}}); err != nil {
			return nil, err
		}
	}
	late, err := govsql.New(tx).DeliverBooking(ctx, govsql.DeliverBookingParams{ID: bookingID, DeliveredBy: sqlval.OptionalString(actor.MemberID), Note: note, PageID: page})
	if err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, b.ElementID, actor.MemberID, "booking", "deliver",
		struct {
			MeetingID string `json:"meeting_id"`
			Body      string `json:"body"`
			Late      bool   `json:"late"`
		}{m.ID, m.Body, late}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.deliver", bookingID, struct {
		MeetingID string `json:"meeting_id"`
		ElementID string `json:"element_id"`
		Late      bool   `json:"late"`
	}{m.ID, b.ElementID, late}); err != nil {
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
	if err := notifyDate(ctx, tx, actor.MemberID, b.ElementID, event, who, m.ID, m.Body, "", nil, nil); err != nil {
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
	lock, err := govsql.New(tx).LockBookingForOfficer(ctx, govsql.LockBookingForOfficerParams{ID: bookingID, MeetingID: meetingID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if lock.Status != BookingHeld {
		return nil, nil, engine.InvalidCode("validation.agenda.promise_after", "booking", "l'esito si promette e si consegna a seduta svolta")
	}
	if lock.Delivered {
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
	rows, err := govsql.New(tx).OfficerTodos(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out := make([]BookingTodo, len(rows))
	for i, r := range rows {
		out[i] = BookingTodo(r)
	}
	return out, nil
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
