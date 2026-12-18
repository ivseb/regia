package approval

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	Code   string         `json:"code"`
	Text   string         `json:"text"`
	Params map[string]any `json:"params"`
}

// CreatedDelegation è la sostituzione creata con gli eventuali avvisi.
type CreatedDelegation struct {
	Delegation Delegation          `json:"delegation"`
	Warnings   []DelegationWarning `json:"warnings"`
}

// canManageDelegations: ognuno le proprie; quelle degli altri chi amministra le persone
// (tenant.admin, lo stesso permesso di Configurazione → Persone e accessi).
func canManageDelegations(actor engine.Actor, memberID string) bool {
	return (actor.MemberID != "" && actor.MemberID == memberID) || actor.Has(permTenantAdmin)
}

const delegationCols = `d.id::text, d.from_member_id::text, fm.display_name, d.to_member_id::text, tm.display_name, d.scope,
	d.valid_from, d.valid_to, to_char(d.valid_from at time zone $TZ, 'YYYY-MM-DD'), to_char(d.valid_to at time zone $TZ, 'YYYY-MM-DD'),
	d.note, case when d.created_by is distinct from d.from_member_id then cb.display_name end, d.created_at,
	case when d.valid_to <= now() then 'past' when d.valid_from > now() then 'future' else 'active' end
	from delegations d
	join members fm on fm.tenant_id = d.tenant_id and fm.id = d.from_member_id
	join members tm on tm.tenant_id = d.tenant_id and tm.id = d.to_member_id
	left join members cb on cb.tenant_id = d.tenant_id and cb.id = d.created_by`

func tenantTZ(ctx context.Context, tx pgx.Tx) string {
	return engine.TenantLocation(ctx, tx).String()
}

func scanDelegations(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]Delegation, error) {
	tz := tenantTZ(ctx, tx)
	args = append(args, tz)
	cols := strings.ReplaceAll(delegationCols, "$TZ", "$"+strconv.Itoa(len(args)))
	rows, err := tx.Query(ctx, "select "+cols+" where "+where, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Delegation, error) {
		var v Delegation
		var createdAt time.Time
		err := r.Scan(&v.ID, &v.FromMemberID, &v.FromName, &v.ToMemberID, &v.ToName, &v.Scope, &v.ValidFrom, &v.ValidTo,
			&v.FromDate, &v.ToDate, &v.Note, &v.CreatedBy, &createdAt, &v.Status)
		v.CreatedAt = &createdAt
		return v, err
	})
	if out == nil {
		out = []Delegation{}
	}
	return out, err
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
	var exists bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from members where id = $1)`, memberID).Scan(&exists); err != nil || !exists {
		if err == nil {
			err = engine.ErrNotFound
		}
		return out, err
	}
	var err error
	if out.Absences, err = scanDelegations(ctx, tx, `d.from_member_id = $1 and d.valid_to > now() - interval '90 days'
		order by d.valid_to <= now(), d.valid_from, d.id`, memberID); err != nil {
		return out, err
	}
	out.Substituting, err = scanDelegations(ctx, tx, `d.to_member_id = $1 and d.valid_to > now() - interval '90 days'
		order by d.valid_to <= now(), d.valid_from, d.id`, memberID)
	return out, err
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
// soddisfa cond, scritta con i parametri da $4 in poi (args).
func overlapping(ctx context.Context, tx pgx.Tx, tz string, vf, vt time.Time, cond string, args ...any) (*conflict, error) {
	var c conflict
	err := tx.QueryRow(ctx, `select fm.display_name, tm.display_name,
		to_char(d.valid_from at time zone $3, 'YYYY-MM-DD'), to_char(d.valid_to at time zone $3, 'YYYY-MM-DD')
		from delegations d
		join members fm on fm.tenant_id = d.tenant_id and fm.id = d.from_member_id
		join members tm on tm.tenant_id = d.tenant_id and tm.id = d.to_member_id
		where d.valid_from < $2 and d.valid_to > $1 and d.valid_to > now() and `+cond+`
		order by d.valid_from limit 1`, append([]any{vf, vt, tz}, args...)...).Scan(&c.fromName, &c.toName, &c.fromDate, &c.toDate)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// memberForDelegation legge nome, stato e tipo di un membro del tenant.
func memberForDelegation(ctx context.Context, tx pgx.Tx, id string) (name, status, kind string, err error) {
	err = tx.QueryRow(ctx, `select display_name, status, member_type from members where id = $1`, id).Scan(&name, &status, &kind)
	return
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
	fromName, fromStatus, _, err := memberForDelegation(ctx, tx, fromMemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, engine.ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if fromStatus != "active" {
		return out, engine.InvalidParams("validation.delegation.member_inactive", "member", map[string]any{"name": fromName},
			"%s non è attivo: non può nominare un sostituto", fromName)
	}
	in.ToMemberID = strings.TrimSpace(in.ToMemberID)
	if in.ToMemberID == "" {
		return out, engine.Required("to_member_id", "scegli il sostituto")
	}
	if in.ToMemberID == fromMemberID {
		return out, engine.InvalidCode("validation.delegation.self", "to_member_id", "non puoi essere il sostituto di te stesso")
	}
	if !isUUID(in.ToMemberID) {
		return out, engine.NotFound("to_member_id", "member", "il sostituto indicato non esiste")
	}
	toName, toStatus, toKind, err := memberForDelegation(ctx, tx, in.ToMemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, engine.NotFound("to_member_id", "member", "il sostituto indicato non esiste")
	}
	if err != nil {
		return out, err
	}
	if toStatus != "active" {
		return out, engine.InvalidParams("validation.delegation.member_inactive", "to_member_id", map[string]any{"name": toName},
			"%s non è attivo: non può fare da sostituto", toName)
	}
	if toKind == "requester" || toKind == "auditor" || toKind == "service" {
		return out, engine.InvalidParams("validation.delegation.not_eligible", "to_member_id", map[string]any{"name": toName},
			"%s non può fare da sostituto: usa solo il portale, è un revisore o un servizio", toName)
	}
	switch in.Scope {
	case "":
		in.Scope = "approvals"
	case "approvals", "all":
	default:
		return out, engine.InvalidValue("scope", "ambito non valido: approvals o all")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > delegationNoteMax {
		return out, engine.TooLong("note", delegationNoteMax, "la nota supera %d caratteri", delegationNoteMax)
	}

	// Periodo: giorni interi nel fuso dell'organizzazione, dal primo all'ultimo compreso. Un inizio
	// già passato (oggi) parte da adesso, così si può nominare un altro sostituto subito dopo una
	// revoca; vf è l'inizio per i controlli, quello scritto è greatest(primo giorno, now()).
	loc := engine.TenantLocation(ctx, tx)
	day0, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(in.From), loc)
	if err != nil {
		return out, engine.DateInvalid("from", "data di inizio non valida (AAAA-MM-GG)")
	}
	day1, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(in.To), loc)
	if err != nil {
		return out, engine.DateInvalid("to", "data di fine non valida (AAAA-MM-GG)")
	}
	if day1.Before(day0) {
		return out, engine.InvalidCode("validation.delegation.dates", "to", "l'ultimo giorno viene prima del primo")
	}
	now := time.Now()
	vf := day0
	vt := day1.AddDate(0, 0, 1).Add(-time.Microsecond)
	if !vt.After(now) {
		return out, engine.InvalidCode("validation.delegation.past", "to", "il periodo è già finito: scegli date da oggi in poi")
	}
	if vf.Before(now) {
		vf = now.Truncate(time.Microsecond)
	}
	if days := int(day1.Sub(day0).Hours()/24+0.5) + 1; days > delegationMaxDays {
		return out, engine.InvalidParams("validation.delegation.too_long", "to", map[string]any{"max": delegationMaxDays},
			"il periodo dura più di un anno (%d giorni al massimo)", delegationMaxDays)
	}

	// Un controllo alla volta per tenant: due nomine contemporanee non superano insieme i controlli.
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('regia.delegations:' || app_tenant()::text, 0))`); err != nil {
		return out, err
	}
	tz := loc.String()
	// La stessa persona non ha due sostituti nello stesso periodo.
	if c, err := overlapping(ctx, tx, tz, vf, vt, `d.from_member_id = $4`, fromMemberID); err != nil {
		return out, err
	} else if c != nil {
		return out, engine.InvalidParams("validation.delegation.overlap", "from", map[string]any{"name": c.toName, "from": fmtDay(ctx, c.fromDate), "to": fmtDay(ctx, c.toDate)},
			"%s ha già %s come sostituto dal %s al %s: revoca quella sostituzione o cambia le date", fromName, c.toName, fmtDay(ctx, c.fromDate), fmtDay(ctx, c.toDate))
	}
	// Ciclo: il sostituto ha nominato chi si assenta nello stesso periodo.
	if c, err := overlapping(ctx, tx, tz, vf, vt, `d.from_member_id = $4 and d.to_member_id = $5`, in.ToMemberID, fromMemberID); err != nil {
		return out, err
	} else if c != nil {
		return out, engine.InvalidParams("validation.delegation.cycle", "to_member_id", map[string]any{"name": toName, "from": fmtDay(ctx, c.fromDate), "to": fmtDay(ctx, c.toDate)},
			"%s è assente e ha nominato %s come sostituto dal %s al %s: non possono sostituirsi a vicenda", toName, fromName, fmtDay(ctx, c.fromDate), fmtDay(ctx, c.toDate))
	}
	// Catena: il sostituto è a sua volta assente con un sostituto nello stesso periodo.
	if c, err := overlapping(ctx, tx, tz, vf, vt, `d.from_member_id = $4`, in.ToMemberID); err != nil {
		return out, err
	} else if c != nil {
		return out, engine.InvalidParams("validation.delegation.chain", "to_member_id",
			map[string]any{"name": toName, "substitute": c.toName, "from": fmtDay(ctx, c.fromDate), "to": fmtDay(ctx, c.toDate)},
			"%s è assente dal %s al %s (lo sostituisce %s): scegli un'altra persona o cambia le date", toName, fmtDay(ctx, c.fromDate), fmtDay(ctx, c.toDate), c.toName)
	}
	// Avviso: chi si assenta sostituisce qualcuno nel periodo; quelle approvazioni restano a lui.
	rows, err := tx.Query(ctx, `select fm.display_name, to_char(d.valid_from at time zone $4, 'YYYY-MM-DD'), to_char(d.valid_to at time zone $4, 'YYYY-MM-DD')
		from delegations d join members fm on fm.tenant_id = d.tenant_id and fm.id = d.from_member_id
		where d.to_member_id = $3 and d.valid_from < $2 and d.valid_to > $1 and d.valid_to > now()
		order by d.valid_from`, vf, vt, fromMemberID, tz)
	if err != nil {
		return out, err
	}
	out.Warnings, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (DelegationWarning, error) {
		var name, f, t string
		err := r.Scan(&name, &f, &t)
		p := map[string]any{"name": name, "from": fmtDay(ctx, f), "to": fmtDay(ctx, t), "substitute": toName}
		return DelegationWarning{Code: "absent_is_substitute", Params: p,
			Text: fromName + " sostituisce " + name + " dal " + fmtDay(ctx, f) + " al " + fmtDay(ctx, t) +
				": in quei giorni le approvazioni di " + name + " restano a " + fromName + " e non passano a " + toName + ". Se serve, nomina un altro sostituto per " + name + "."}, err
	})
	if err != nil {
		return out, err
	}
	if out.Warnings == nil {
		out.Warnings = []DelegationWarning{}
	}
	// Avviso: il sostituto decide già un altro passo delle stesse approvazioni (substitutes_iteration.go).
	if w, err := sharedIterWarning(ctx, tx, fromMemberID, fromName, in.ToMemberID, toName); err != nil {
		return out, err
	} else if w != nil {
		out.Warnings = append(out.Warnings, *w)
	}

	var id string
	if err := tx.QueryRow(ctx, `insert into delegations (tenant_id, from_member_id, to_member_id, scope, valid_from, valid_to, created_by, note)
		values (app_tenant(), $1, $2, $3, greatest($4::timestamptz, now()), $5, $6, $7) returning id::text`,
		fromMemberID, in.ToMemberID, in.Scope, day0, vt, sqlval.Nullable(actor.MemberID), sqlval.Nullable(in.Note)).Scan(&id); err != nil {
		return out, err
	}
	list, err := scanDelegations(ctx, tx, `d.id = $1`, id)
	if err != nil {
		return out, err
	}
	out.Delegation = list[0]
	// Nel payload solo identificativi e date (regola dell'audit): i nomi li mette l'interfaccia.
	if err := audit.Append(ctx, tx, audit.Event{Action: "delegation.create", EntityType: "delegation", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"from_member_id": fromMemberID, "to_member_id": in.ToMemberID, "scope": in.Scope,
			"valid_from": out.Delegation.ValidFrom.UTC().Format(time.RFC3339), "valid_to": vt.UTC().Format(time.RFC3339),
			"from_date": out.Delegation.FromDate, "to_date": out.Delegation.ToDate}}); err != nil {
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
	var from, to, scope, status, fromName, fromDate, toDate string
	var vf, vt time.Time
	err := tx.QueryRow(ctx, `select d.from_member_id::text, d.to_member_id::text, d.scope, d.valid_from, d.valid_to,
		case when d.valid_to <= now() then 'past' when d.valid_from > now() then 'future' else 'active' end, m.display_name,
		to_char(d.valid_from at time zone $2, 'YYYY-MM-DD'), to_char(d.valid_to at time zone $2, 'YYYY-MM-DD')
		from delegations d join members m on m.tenant_id = d.tenant_id and m.id = d.from_member_id
		where d.id = $1 for update of d`, id, tenantTZ(ctx, tx)).Scan(&from, &to, &scope, &vf, &vt, &status, &fromName, &fromDate, &toDate)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && fromMemberID != "" && from != fromMemberID {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !canManageDelegations(actor, from) {
		return engine.ErrForbidden
	}
	switch status {
	case "past":
		return engine.InvalidCode("validation.delegation.ended", "id", "la sostituzione è già finita")
	case "future":
		if _, err := tx.Exec(ctx, `delete from delegations where id = $1`, id); err != nil {
			return err
		}
	default:
		if _, err := tx.Exec(ctx, `update delegations set valid_to = greatest(now(), valid_from + interval '1 microsecond') where id = $1`, id); err != nil {
			return err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "delegation.revoke", EntityType: "delegation", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"from_member_id": from, "to_member_id": to, "scope": scope, "was": status,
			"valid_from": vf.UTC().Format(time.RFC3339), "valid_to": vt.UTC().Format(time.RFC3339),
			"from_date": fromDate, "to_date": toDate}}); err != nil {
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
	var name string
	if err := tx.QueryRow(ctx, `select display_name from members where id = $1`, *from).Scan(&name); err != nil {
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
	var has bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from delegations d where d.to_member_id = $1
		and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to)`, actor.MemberID).Scan(&has); err != nil || !has {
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
