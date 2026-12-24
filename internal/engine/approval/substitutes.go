package approval

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Sostituti per assenza (docs/development/substitutes.md): chi si assenta nomina un sostituto per un
// periodo, e nel periodo il sostituto decide i passi di approvazione al suo posto (mayDecide e
// Inbox leggono delegations; la decisione finisce nell'audit con on_behalf_of).
//
// Il motore segue un solo passaggio (il CTE «who» di Inbox non è ricorsivo): se il sostituto è a
// sua volta assente con un sostituto, le approvazioni non arriverebbero a nessuno dei due. Per
// questo una sostituzione che crea una catena o un ciclo nello stesso periodo si rifiuta, e la
// stessa persona non ha due sostituti nello stesso periodo. Le date sono giorni interi nel fuso
// dell'organizzazione: dal primo all'ultimo giorno compresi.

const (
	delegationMaxDays = 366 // al massimo un anno
	delegationNoteMax = 500
)

// Delegation è una sostituzione da mostrare.
type Delegation struct {
	ID           string    `json:"id"`
	FromMemberID string    `json:"from_member_id"`
	FromName     string    `json:"from_name"`
	ToMemberID   string    `json:"to_member_id"`
	ToName       string    `json:"to_name"`
	Scope        string    `json:"scope"` // approvals | all
	ValidFrom    time.Time `json:"valid_from"`
	ValidTo      time.Time `json:"valid_to"`
	// FromDate e ToDate sono il primo e l'ultimo giorno (AAAA-MM-GG) nel fuso dell'organizzazione.
	FromDate  string     `json:"from_date"`
	ToDate    string     `json:"to_date"`
	Note      *string    `json:"note"`
	CreatedBy *string    `json:"created_by"` // nome di chi l'ha nominato, se diverso da chi si assenta
	CreatedAt *time.Time `json:"created_at"`
	// Status: future (non ancora iniziata), active (in corso) o past (finita o revocata).
	Status string `json:"status"`
}

// DelegationList sono le sostituzioni di una persona: le sue assenze e quelle in cui sostituisce
// qualcun altro. Le finite restano per 90 giorni.
type DelegationList struct {
	Absences     []Delegation `json:"absences"`
	Substituting []Delegation `json:"substituting"`
}

// NewDelegation è una sostituzione da creare.
type NewDelegation struct {
	ToMemberID string `json:"to_member_id"`
	Scope      string `json:"scope"` // approvals (predefinito) | all
	From       string `json:"from"`  // primo giorno, AAAA-MM-GG
	To         string `json:"to"`    // ultimo giorno compreso, AAAA-MM-GG
	Note       string `json:"note"`
}

// DelegationWarning è un avviso su una sostituzione accettata: il client lo traduce dal code
// (sostituti.warning.<code>) con i params; Text è il testo italiano.
type DelegationWarning struct {
	Code string `json:"code"`
	Text string `json:"text"`
	// Params: parametri di traduzione, diversi per ogni code: restano una mappa.
	Params map[string]any `json:"params"`
}

// CreatedDelegation è la sostituzione creata con gli eventuali avvisi.
type CreatedDelegation struct {
	Delegation Delegation          `json:"delegation"`
	Warnings   []DelegationWarning `json:"warnings"`
}

// canManageDelegations: ognuno le proprie; quelle degli altri chi amministra le persone
// (tenant.admin, lo stesso permesso di Configurazione → Organizzazione → Persone).
func canManageDelegations(actor engine.Actor, memberID string) bool {
	return (actor.MemberID != "" && actor.MemberID == memberID) || actor.Has(permTenantAdmin)
}

func tenantTZ(ctx context.Context, tx pgx.Tx) string {
	return engine.TenantLocation(ctx, tx).String()
}

// delegationFromRow converte una riga delle query delle sostituzioni (tutte con le stesse colonne).
func delegationFromRow(r policysql.AbsenceDelegationsRow) Delegation {
	createdAt := r.CreatedAt
	return Delegation{ID: r.ID, FromMemberID: r.FromMemberID, FromName: r.FromName, ToMemberID: r.ToMemberID, ToName: r.ToName,
		Scope: r.Scope, ValidFrom: r.ValidFrom, ValidTo: r.ValidTo, FromDate: r.FromDate, ToDate: r.ToDate, Note: r.Note,
		CreatedBy: r.CreatedBy, CreatedAt: &createdAt, Status: r.Status}
}

// Delegations elenca le sostituzioni della persona (le sue assenze e chi sostituisce).
func (s *Service) Delegations(ctx context.Context, tx pgx.Tx, actor engine.Actor, memberID string) (DelegationList, error) {
	var out DelegationList
	if !canManageDelegations(actor, memberID) {
		return out, engine.ErrForbidden
	}
	if !isUUID(memberID) {
		return out, engine.ErrNotFound
	}
	q := policysql.New(tx)
	if exists, err := q.MemberExists(ctx, memberID); err != nil || !exists {
		if err == nil {
			err = engine.ErrNotFound
		}
		return out, err
	}
	tz := tenantTZ(ctx, tx)
	absences, err := q.AbsenceDelegations(ctx, policysql.AbsenceDelegationsParams{Tz: tz, MemberID: memberID})
	if err != nil {
		return out, err
	}
	out.Absences = make([]Delegation, 0, len(absences))
	for _, r := range absences {
		out.Absences = append(out.Absences, delegationFromRow(r))
	}
	subs, err := q.SubstitutingDelegations(ctx, policysql.SubstitutingDelegationsParams{Tz: tz, MemberID: memberID})
	if err != nil {
		return out, err
	}
	out.Substituting = make([]Delegation, 0, len(subs))
	for _, r := range subs {
		out.Substituting = append(out.Substituting, delegationFromRow(policysql.AbsenceDelegationsRow(r)))
	}
	return out, nil
}

// fmtDay è un giorno nella lingua della richiesta (i18n.Lang), per i messaggi e gli avvisi.
func fmtDay(ctx context.Context, iso string) string {
	d, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	if i18n.Lang(ctx) == i18n.En {
		return d.Format("2 Jan 2006")
	}
	return d.Format("02/01/2006")
}

// conflict è una sostituzione che si sovrappone a quella nuova.
type conflict struct {
	fromName, toName, fromDate, toDate string
}

// overlapping cerca la prima sostituzione non finita che si sovrappone al periodo [vf, vt] e
// ha come titolare fromID; se toID non è vuoto, anche come sostituto toID.
func overlapping(ctx context.Context, tx pgx.Tx, tz string, vf, vt time.Time, fromID, toID string) (*conflict, error) {
	q := policysql.New(tx)
	start, end := pgtype.Timestamptz{Time: vf, Valid: true}, pgtype.Timestamptz{Time: vt, Valid: true}
	var c conflict
	if toID == "" {
		r, err := q.OverlapByFrom(ctx, policysql.OverlapByFromParams{Tz: tz, PeriodStart: start, PeriodEnd: end, FromMemberID: fromID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		c = conflict{r.FromName, r.ToName, r.FromDate, r.ToDate}
		return &c, nil
	}
	r, err := q.OverlapByPair(ctx, policysql.OverlapByPairParams{Tz: tz, PeriodStart: start, PeriodEnd: end, FromMemberID: fromID, ToMemberID: toID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c = conflict{r.FromName, r.ToName, r.FromDate, r.ToDate}
	return &c, nil
}

// memberForDelegation legge nome, stato e tipo di un membro del tenant.
func memberForDelegation(ctx context.Context, tx pgx.Tx, id string) (name, status, kind string, err error) {
	r, err := policysql.New(tx).DelegationMember(ctx, id)
	return r.DisplayName, r.Status, r.MemberType, err
}

// checkDelegationMembers controlla titolare e sostituto (esistono, sono attivi, il sostituto può farlo) e ne restituisce i nomi.
func checkDelegationMembers(ctx context.Context, tx pgx.Tx, fromMemberID string, in *NewDelegation) (fromName, toName string, err error) {
	fromName, fromStatus, _, err := memberForDelegation(ctx, tx, fromMemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", engine.ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	if fromStatus != "active" {
		return "", "", engine.InvalidParams("validation.delegation.member_inactive", "member", map[string]any{"name": fromName},
			"%s non è attivo: non può nominare un sostituto", fromName)
	}
	in.ToMemberID = strings.TrimSpace(in.ToMemberID)
	if in.ToMemberID == "" {
		return "", "", engine.Required("to_member_id", "scegli il sostituto")
	}
	if in.ToMemberID == fromMemberID {
		return "", "", engine.InvalidCode("validation.delegation.self", "to_member_id", "non puoi essere il sostituto di te stesso")
	}
	if !isUUID(in.ToMemberID) {
		return "", "", engine.NotFound("to_member_id", "member", "il sostituto indicato non esiste")
	}
	toName, toStatus, toKind, err := memberForDelegation(ctx, tx, in.ToMemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", engine.NotFound("to_member_id", "member", "il sostituto indicato non esiste")
	}
	if err != nil {
		return "", "", err
	}
	if toStatus != "active" {
		return "", "", engine.InvalidParams("validation.delegation.member_inactive", "to_member_id", map[string]any{"name": toName},
			"%s non è attivo: non può fare da sostituto", toName)
	}
	if toKind == "requester" || toKind == "service" {
		return "", "", engine.InvalidParams("validation.delegation.not_eligible", "to_member_id", map[string]any{"name": toName},
			"%s non può fare da sostituto: usa solo il portale o è un servizio", toName)
	}
	return fromName, toName, nil
}

// normalizeDelegationExtras completa l'ambito di default e controlla ambito e lunghezza della nota.
func normalizeDelegationExtras(in *NewDelegation) error {
	switch in.Scope {
	case "":
		in.Scope = "approvals"
	case "approvals", "all":
	default:
		return engine.InvalidValue("scope", "ambito non valido: approvals o all")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > delegationNoteMax {
		return engine.TooLong("note", delegationNoteMax, "la nota supera %d caratteri", delegationNoteMax)
	}
	return nil
}

// delegationPeriod calcola il periodo: giorni interi nel fuso dell'organizzazione, dal primo all'ultimo compreso. Un inizio
// già passato (oggi) parte da adesso, così si può nominare un altro sostituto subito dopo una
// revoca; vf è l'inizio per i controlli, quello scritto è greatest(primo giorno, now()).
func delegationPeriod(in NewDelegation, loc *time.Location) (day0, vf, vt time.Time, err error) {
	day0, err = time.ParseInLocation("2006-01-02", strings.TrimSpace(in.From), loc)
	if err != nil {
		return day0, vf, vt, engine.DateInvalid("from", "data di inizio non valida (AAAA-MM-GG)")
	}
	day1, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(in.To), loc)
	if err != nil {
		return day0, vf, vt, engine.DateInvalid("to", "data di fine non valida (AAAA-MM-GG)")
	}
	if day1.Before(day0) {
		return day0, vf, vt, engine.InvalidCode("validation.delegation.dates", "to", "l'ultimo giorno viene prima del primo")
	}
	now := time.Now()
	vf = day0
	vt = day1.AddDate(0, 0, 1).Add(-time.Microsecond)
	if !vt.After(now) {
		return day0, vf, vt, engine.InvalidCode("validation.delegation.past", "to", "il periodo è già finito: scegli date da oggi in poi")
	}
	if vf.Before(now) {
		vf = now.Truncate(time.Microsecond)
	}
	if days := int(day1.Sub(day0).Hours()/24+0.5) + 1; days > delegationMaxDays {
		return day0, vf, vt, engine.InvalidParams("validation.delegation.too_long", "to", map[string]any{"max": delegationMaxDays},
			"il periodo dura più di un anno (%d giorni al massimo)", delegationMaxDays)
	}
	return day0, vf, vt, nil
}

// checkDelegationOverlaps rifiuta la nomina se si sovrappone a un'altra del titolare, se crea un ciclo con il sostituto
// o una catena (il sostituto è a sua volta assente con un sostituto).
func checkDelegationOverlaps(ctx context.Context, tx pgx.Tx, tz string, vf, vt time.Time, fromMemberID, toMemberID, fromName, toName string) error {
	// La stessa persona non ha due sostituti nello stesso periodo.
	if c, err := overlapping(ctx, tx, tz, vf, vt, fromMemberID, ""); err != nil {
		return err
	} else if c != nil {
		return engine.InvalidParams("validation.delegation.overlap", "from", map[string]any{"name": c.toName, "from": fmtDay(ctx, c.fromDate), "to": fmtDay(ctx, c.toDate)},
			"%s ha già %s come sostituto dal %s al %s: revoca quella sostituzione o cambia le date", fromName, c.toName, fmtDay(ctx, c.fromDate), fmtDay(ctx, c.toDate))
	}
	// Ciclo: il sostituto ha nominato chi si assenta nello stesso periodo.
	if c, err := overlapping(ctx, tx, tz, vf, vt, toMemberID, fromMemberID); err != nil {
		return err
	} else if c != nil {
		return engine.InvalidParams("validation.delegation.cycle", "to_member_id", map[string]any{"name": toName, "from": fmtDay(ctx, c.fromDate), "to": fmtDay(ctx, c.toDate)},
			"%s è assente e ha nominato %s come sostituto dal %s al %s: non possono sostituirsi a vicenda", toName, fromName, fmtDay(ctx, c.fromDate), fmtDay(ctx, c.toDate))
	}
	// Catena: il sostituto è a sua volta assente con un sostituto nello stesso periodo.
	if c, err := overlapping(ctx, tx, tz, vf, vt, toMemberID, ""); err != nil {
		return err
	} else if c != nil {
		return engine.InvalidParams("validation.delegation.chain", "to_member_id",
			map[string]any{"name": toName, "substitute": c.toName, "from": fmtDay(ctx, c.fromDate), "to": fmtDay(ctx, c.toDate)},
			"%s è assente dal %s al %s (lo sostituisce %s): scegli un'altra persona o cambia le date", toName, fmtDay(ctx, c.fromDate), fmtDay(ctx, c.toDate), c.toName)
	}
	return nil
}

// delegationWarnings raccoglie gli avvisi della nomina: chi si assenta sostituisce qualcuno nel periodo, o il sostituto
// decide già un altro passo delle stesse approvazioni. Con un errore restituisce comunque gli avvisi già raccolti.
func delegationWarnings(ctx context.Context, tx pgx.Tx, q *policysql.Queries, tz string, vf, vt time.Time, fromMemberID, fromName, toMemberID, toName string) ([]DelegationWarning, error) {
	// Avviso: chi si assenta sostituisce qualcuno nel periodo; quelle approvazioni restano a lui.
	held, err := q.SubstitutionsHeldBy(ctx, policysql.SubstitutionsHeldByParams{Tz: tz, MemberID: fromMemberID,
		PeriodStart: pgtype.Timestamptz{Time: vf, Valid: true}, PeriodEnd: pgtype.Timestamptz{Time: vt, Valid: true}})
	if err != nil {
		return nil, err
	}
	var warnings []DelegationWarning
	for _, h := range held {
		name, f, t := h.DisplayName, h.FromDate, h.ToDate
		p := map[string]any{"name": name, "from": fmtDay(ctx, f), "to": fmtDay(ctx, t), "substitute": toName}
		warnings = append(warnings, DelegationWarning{Code: "absent_is_substitute", Params: p,
			Text: fromName + " sostituisce " + name + " dal " + fmtDay(ctx, f) + " al " + fmtDay(ctx, t) +
				": in quei giorni le approvazioni di " + name + " restano a " + fromName + " e non passano a " + toName + ". Se serve, nomina un altro sostituto per " + name + "."})
	}
	if warnings == nil {
		warnings = []DelegationWarning{}
	}
	// Avviso: il sostituto decide già un altro passo delle stesse approvazioni (substitutes_iteration.go).
	if w, err := sharedIterWarning(ctx, tx, fromMemberID, fromName, toMemberID, toName); err != nil {
		return warnings, err
	} else if w != nil {
		warnings = append(warnings, *w)
	}
	return warnings, nil
}

// CreateDelegation nomina il sostituto di fromMemberID. Controlla permessi, persone, date,
// sovrapposizioni, catene e cicli; scrive l'audit (delegation.create) e avvisa il sostituto.
func (s *Service) CreateDelegation(ctx context.Context, tx pgx.Tx, actor engine.Actor, fromMemberID string, in NewDelegation) (CreatedDelegation, error) {
	var out CreatedDelegation
	if !canManageDelegations(actor, fromMemberID) {
		return out, engine.ErrForbidden
	}
	if !isUUID(fromMemberID) {
		return out, engine.ErrNotFound
	}
	fromName, toName, err := checkDelegationMembers(ctx, tx, fromMemberID, &in)
	if err != nil {
		return out, err
	}
	if err := normalizeDelegationExtras(&in); err != nil {
		return out, err
	}
	loc := engine.TenantLocation(ctx, tx)
	day0, vf, vt, err := delegationPeriod(in, loc)
	if err != nil {
		return out, err
	}

	// Un controllo alla volta per tenant: due nomine contemporanee non superano insieme i controlli.
	q := policysql.New(tx)
	if err := q.LockDelegations(ctx); err != nil {
		return out, err
	}
	tz := loc.String()
	if err := checkDelegationOverlaps(ctx, tx, tz, vf, vt, fromMemberID, in.ToMemberID, fromName, toName); err != nil {
		return out, err
	}
	out.Warnings, err = delegationWarnings(ctx, tx, q, tz, vf, vt, fromMemberID, fromName, in.ToMemberID, toName)
	if err != nil {
		return out, err
	}

	id, err := q.InsertDelegation(ctx, policysql.InsertDelegationParams{FromMemberID: fromMemberID, ToMemberID: in.ToMemberID, Scope: in.Scope,
		FirstDay: pgtype.Timestamptz{Time: day0, Valid: true}, ValidTo: vt,
		CreatedBy: sqlval.OptionalString(actor.MemberID), Note: sqlval.OptionalString(in.Note)})
	if err != nil {
		return out, err
	}
	created, err := q.DelegationByID(ctx, policysql.DelegationByIDParams{Tz: tz, ID: id})
	if err != nil {
		return out, err
	}
	out.Delegation = delegationFromRow(policysql.AbsenceDelegationsRow(created))
	// Nel payload solo identificativi e date (regola dell'audit): i nomi li mette l'interfaccia.
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "delegation.create", EntityType: "delegation", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		delegationAudit{FromMemberID: fromMemberID, ToMemberID: in.ToMemberID, Scope: in.Scope,
			ValidFrom: out.Delegation.ValidFrom.UTC().Format(time.RFC3339), ValidTo: vt.UTC().Format(time.RFC3339),
			FromDate: out.Delegation.FromDate, ToDate: out.Delegation.ToDate}); err != nil {
		return out, err
	}
	err = notify.DelegationNamed(ctx, tx, notify.DelegationNotice{ActorID: actor.MemberID, FromID: fromMemberID, FromName: fromName,
		ToID: in.ToMemberID, Scope: in.Scope, From: out.Delegation.FromDate, To: out.Delegation.ToDate})
	return out, err
}

// RevokeDelegation revoca una sostituzione: se è in corso la chiude adesso, se è futura la
// cancella; una già finita non si tocca. fromMemberID, se non vuoto, è la persona della rotta
// (la sostituzione deve essere sua).
func (s *Service) RevokeDelegation(ctx context.Context, tx pgx.Tx, actor engine.Actor, fromMemberID, id string) error {
	if !isUUID(id) {
		return engine.ErrNotFound
	}
	q := policysql.New(tx)
	d, err := q.DelegationForRevoke(ctx, policysql.DelegationForRevokeParams{ID: id, Tz: tenantTZ(ctx, tx)})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && fromMemberID != "" && d.FromMemberID != fromMemberID {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	from, to, scope, status, fromName, fromDate, toDate := d.FromMemberID, d.ToMemberID, d.Scope, d.Status, d.DisplayName, d.FromDate, d.ToDate
	vf, vt := d.ValidFrom, d.ValidTo
	if !canManageDelegations(actor, from) {
		return engine.ErrForbidden
	}
	switch status {
	case "past":
		return engine.InvalidCode("validation.delegation.ended", "id", "la sostituzione è già finita")
	case "future":
		if err := q.DeleteDelegation(ctx, id); err != nil {
			return err
		}
	default:
		if err := q.EndDelegationNow(ctx, id); err != nil {
			return err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "delegation.revoke", EntityType: "delegation", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		delegationRevokeAudit{delegationAudit: delegationAudit{FromMemberID: from, ToMemberID: to, Scope: scope,
			ValidFrom: vf.UTC().Format(time.RFC3339), ValidTo: vt.UTC().Format(time.RFC3339), FromDate: fromDate, ToDate: toDate}, Was: status}); err != nil {
		return err
	}
	return notify.DelegationRevoked(ctx, tx, notify.DelegationNotice{ActorID: actor.MemberID, FromID: from, FromName: fromName,
		ToID: to, Scope: scope, From: fromDate, To: toDate})
}

// isUUID evita che un identificativo malformato arrivi al database come errore interno.
func isUUID(s string) bool {
	if len(s) != 36 || strings.Count(s, "-") != 4 {
		return false
	}
	for _, r := range s {
		if !(r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

// delegatorName è il nome di chi l'attore sostituisce (from di mayDecide), nullo se decide per sé.
func delegatorName(ctx context.Context, tx pgx.Tx, from *string) (*string, error) {
	if from == nil {
		return nil, nil
	}
	name, err := policysql.New(tx).MemberDisplayName(ctx, *from)
	if err != nil {
		return nil, err
	}
	return &name, nil
}

// markOnBehalf scrive in OnBehalfOf il nome di chi l'attore sostituisce, per i passi della casella
// che arrivano solo per sostituzione. Toglie i passi che l'attore, anche da sostituto, non può decidere
// perché ne ha già deciso un altro (separazione dei passi, approval.go), salvo che amministri. Senza sostituzioni in corso non
// costa nulla: l'esclusione diretta la fa già la query della casella.
func markOnBehalf(ctx context.Context, tx pgx.Tx, actor engine.Actor, items []InboxItem) ([]InboxItem, error) {
	if len(items) == 0 {
		return items, nil
	}
	if has, err := policysql.New(tx).HasActiveSubstitution(ctx, actor.MemberID); err != nil || !has {
		return items, err
	}
	names := map[string]*string{}
	out := items[:0]
	for i := range items {
		it := items[i]
		ok, from, why, err := mayDecideWhy(ctx, tx, it.StepID, actor.MemberID)
		if err != nil {
			return nil, err
		}
		if why != "" {
			if !AdminDecides(actor) {
				continue
			}
			it.ByAdmin = true // chi amministra lo decide lo stesso, d'ufficio
		}
		if ok && from != nil {
			if n, seen := names[*from]; seen {
				it.OnBehalfOf = n
			} else {
				n, err := delegatorName(ctx, tx, from)
				if err != nil {
					return nil, err
				}
				names[*from], it.OnBehalfOf = n, n
			}
		}
		out = append(out, it)
	}
	return out, nil
}
