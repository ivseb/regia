package devsecops

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Il fascicolo del change (ondata 3): la sezione «Change» della certificazione e la scheda del change.
// Si legge da tabelle generiche (elementi, approvazioni, sedute, condizioni, verifiche): il modulo dei
// change non serve, quindi la certificazione non lo importa. Un change dell'anagrafica senza elemento
// (le certificazioni di prima) non ha fascicolo: la sezione manca e il documento resta com'era.

// ChangeFile è il fascicolo di un change con elemento.
type ChangeFile struct {
	Key           string              `json:"key"`
	Title         string              `json:"title"`
	State         string              `json:"state"`
	Class         string              `json:"class,omitempty"`
	Impact        string              `json:"impact,omitempty"`
	Exposure      string              `json:"exposure,omitempty"`
	Risk          string              `json:"risk,omitempty"`
	Model         string              `json:"model,omitempty"`
	WindowStart   string              `json:"window_start,omitempty"`
	WindowEnd     string              `json:"window_end,omitempty"`
	Rollback      string              `json:"rollback,omitempty"`
	ObserveDays   *int                `json:"observation_days,omitempty"`
	Outcome       string              `json:"outcome,omitempty"`
	ChangeManager string              `json:"change_manager,omitempty"`
	AppOwner      string              `json:"application_owner,omitempty"`
	OpsOwner      string              `json:"operations_owner,omitempty"`
	Authorization *ChangeFileAuth     `json:"authorization,omitempty"`
	Decisions     []ChangeFileRequest `json:"decisions"`
	Meetings      []ChangeFileMeeting `json:"meetings"`
	Conditions    []ChangeFileCond    `json:"conditions"`
	Verifications []ChangeFileCheck   `json:"verifications"`
	RolledBack    bool                `json:"rolled_back"`
	HandedOver    *ChangeFileHandover `json:"handover,omitempty"`
}

// ChangeFileAuth: chi ha autorizzato il change, per quale via e quando. Ref è il modello standard
// (la sua chiave) o la richiesta di approvazione o la seduta («approvazione:…», «seduta:…»).
type ChangeFileAuth struct {
	Via     string     `json:"via"`
	ViaText string     `json:"via_text"`
	By      string     `json:"by,omitempty"`
	At      *time.Time `json:"at"`
	Ref     string     `json:"ref,omitempty"`
}

// ChangeFileRequest è una richiesta di autorizzazione con le decisioni dei suoi passi.
type ChangeFileRequest struct {
	Stage       string           `json:"stage"`
	Status      string           `json:"status"`
	RequestedBy string           `json:"requested_by,omitempty"`
	RequestedAt time.Time        `json:"requested_at"`
	ClosedAt    *time.Time       `json:"closed_at,omitempty"`
	Steps       []ChangeFileStep `json:"steps"`
}

// ChangeFileStep è la decisione di un passo: chi (ruolo, persona o organo), l'esito, in seduta o in linea.
type ChangeFileStep struct {
	Approver   string     `json:"approver"`
	Decision   string     `json:"decision"`
	DecidedBy  string     `json:"decided_by,omitempty"`
	DecidedAt  *time.Time `json:"decided_at,omitempty"`
	Comment    string     `json:"comment,omitempty"`
	Conditions string     `json:"conditions,omitempty"`
	MeetingAt  *time.Time `json:"meeting_at,omitempty"`
}

// ChangeFileMeeting è la voce del change nell'ordine del giorno di una seduta, con l'esito.
type ChangeFileMeeting struct {
	Body       string    `json:"body"`
	At         time.Time `json:"at"`
	Outcome    string    `json:"outcome,omitempty"`
	Note       string    `json:"note,omitempty"`
	Conditions string    `json:"conditions,omitempty"`
}

// ChangeFileCond è una condizione dell'approvazione e il suo stato (open o met).
type ChangeFileCond struct {
	Text   string     `json:"text"`
	Owner  string     `json:"owner,omitempty"`
	Due    *string    `json:"due,omitempty"`
	Status string     `json:"status"`
	MetAt  *time.Time `json:"met_at,omitempty"`
}

// ChangeFileCheck è una verifica dopo il rilascio.
type ChangeFileCheck struct {
	Item    string     `json:"item"`
	Outcome string     `json:"outcome"`
	Note    string     `json:"note,omitempty"`
	By      string     `json:"by,omitempty"`
	At      *time.Time `json:"at,omitempty"`
}

// ChangeFileHandover: chi ha preso in carico il change e quando.
type ChangeFileHandover struct {
	By string    `json:"by,omitempty"`
	At time.Time `json:"at"`
}

// changeViaText dice la via dell'autorizzazione in una frase per non tecnici.
func changeViaText(via, ref string) string {
	switch via {
	case ChangeViaStandard:
		if ref != "" {
			return "modello standard " + ref
		}
		return "modello standard"
	case ChangeViaResponsabile:
		if ref == "amministratore" {
			return "amministratore d’ufficio"
		}
		return "responsabile dell'applicazione"
	case ChangeViaCAB:
		return "CAB"
	case ChangeViaCABRistretto:
		return "CAB ristretto"
	case ChangeViaEsterno:
		return "sistema esterno"
	}
	return via
}

// LoadChangeFile legge il fascicolo del change di un elemento; nil se l'elemento non è un change dell'anagrafica.
func LoadChangeFile(ctx context.Context, tx pgx.Tx, changeID string) (*ChangeFile, error) {
	var elementID *string
	if err := tx.QueryRow(ctx, `select element_id::text from changes where id = $1`, changeID).Scan(&elementID); err != nil || elementID == nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	f := &ChangeFile{Decisions: []ChangeFileRequest{}, Meetings: []ChangeFileMeeting{}, Conditions: []ChangeFileCond{}, Verifications: []ChangeFileCheck{}}
	var days *int
	err := tx.QueryRow(ctx, `select coalesce(e.ref, ''), e.title, coalesce(so.name, ''),
			coalesce((select name from options where id::text = e.fields->>'classe_change'), ''),
			coalesce((select name from options where id::text = e.fields->>'impatto_change'), ''),
			coalesce((select name from options where id::text = e.fields->>'esposizione_change'), ''),
			coalesce(e.fields->>'rischio_change', ''), coalesce(e.fields->>'modello_standard', ''),
			coalesce(e.fields->>'finestra_inizio', ''), coalesce(e.fields->>'finestra_fine', ''), coalesce(e.fields->>'strategia_rollback', ''),
			case when e.fields->>'giorni_osservazione' ~ '^[0-9]+$' then (e.fields->>'giorni_osservazione')::int end,
			coalesce((select name from options where id::text = e.fields->>'esito_change'), '')
		from elements e left join options so on so.tenant_id = e.tenant_id and so.id = e.state_id
		where e.id = $1`, *elementID).Scan(&f.Key, &f.Title, &f.State, &f.Class, &f.Impact, &f.Exposure, &f.Risk, &f.Model,
		&f.WindowStart, &f.WindowEnd, &f.Rollback, &days, &f.Outcome)
	if err != nil {
		return nil, err
	}
	f.ObserveDays = days
	f.RolledBack = f.State == "Rollback eseguito"

	// Ruoli.
	rows, err := tx.Query(ctx, `select r.key, string_agg(coalesce(m.display_name, g.name, ''), ', ' order by coalesce(m.display_name, g.name, ''))
		from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
		where sh.element_id = $1 and r.key in ('change_manager', 'application_owner', 'operations_owner') group by r.key`, *elementID)
	if err != nil {
		return nil, err
	}
	var key, who string
	if _, err := pgx.ForEachRow(rows, []any{&key, &who}, func() error {
		switch key {
		case "change_manager":
			f.ChangeManager = who
		case "application_owner":
			f.AppOwner = who
		case "operations_owner":
			f.OpsOwner = who
		}
		return nil
	}); err != nil {
		return nil, err
	}

	// Autorizzazione.
	var at *time.Time
	var by, via, ref string
	if err := tx.QueryRow(ctx, `select c.authorized_at, coalesce(m.display_name, ''), coalesce(c.authorized_via, ''), coalesce(c.authorization_ref, '')
		from changes c left join members m on m.tenant_id = c.tenant_id and m.id = c.authorized_by where c.id = $1`, changeID).Scan(&at, &by, &via, &ref); err != nil {
		return nil, err
	}
	if at != nil {
		f.Authorization = &ChangeFileAuth{Via: via, ViaText: changeViaText(via, ref), By: by, At: at, Ref: ref}
	}

	// Richieste di autorizzazione e decisioni dei passi.
	rq, err := tx.Query(ctx, `select rq.id::text, rq.stage, rq.status, coalesce(m.display_name, ''), rq.requested_at, rq.closed_at
		from approval_requests rq left join members m on m.tenant_id = rq.tenant_id and m.id = rq.requested_by
		where rq.element_id = $1 and rq.subject = 'stage_gate' order by rq.requested_at`, *elementID)
	if err != nil {
		return nil, err
	}
	type reqRow struct {
		id string
		r  ChangeFileRequest
	}
	reqs, err := pgx.CollectRows(rq, func(r pgx.CollectableRow) (reqRow, error) {
		var x reqRow
		x.r.Steps = []ChangeFileStep{}
		err := r.Scan(&x.id, &x.r.Stage, &x.r.Status, &x.r.RequestedBy, &x.r.RequestedAt, &x.r.ClosedAt)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	for _, x := range reqs {
		steps, err := tx.Query(ctx, `select coalesce(m.display_name, b.name, r.name, st.approver_role_key, ''), st.decision, coalesce(d.display_name, ''), st.decided_at,
				coalesce(st.comment, ''), coalesce(st.conditions, ''), mt.scheduled_at
			from approval_steps st
			left join members m on m.tenant_id = st.tenant_id and m.id = st.approver_member_id
			left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
			left join stakeholder_roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
			left join members d on d.tenant_id = st.tenant_id and d.id = st.decided_by
			left join meetings mt on mt.tenant_id = st.tenant_id and mt.id = st.meeting_id
			where st.request_id = $1 order by st.ordinal, st.id`, x.id)
		if err != nil {
			return nil, err
		}
		x.r.Steps, err = pgx.CollectRows(steps, func(r pgx.CollectableRow) (ChangeFileStep, error) {
			var s ChangeFileStep
			err := r.Scan(&s.Approver, &s.Decision, &s.DecidedBy, &s.DecidedAt, &s.Comment, &s.Conditions, &s.MeetingAt)
			return s, err
		})
		if err != nil {
			return nil, err
		}
		f.Decisions = append(f.Decisions, x.r)
		conds, err := tx.Query(ctx, `select c.text, coalesce(o.display_name, ''), c.due_date::text, c.status, c.met_at
			from approval_conditions c left join members o on o.tenant_id = c.tenant_id and o.id = c.owner_id
			where c.request_id = $1 order by c.ordinal`, x.id)
		if err != nil {
			return nil, err
		}
		list, err := pgx.CollectRows(conds, func(r pgx.CollectableRow) (ChangeFileCond, error) {
			var c ChangeFileCond
			err := r.Scan(&c.Text, &c.Owner, &c.Due, &c.Status, &c.MetAt)
			return c, err
		})
		if err != nil {
			return nil, err
		}
		f.Conditions = append(f.Conditions, list...)
	}

	// Sedute: le voci dell'elemento nell'ordine del giorno.
	ms, err := tx.Query(ctx, `select b.name, m.scheduled_at, coalesce(mi.outcome, ''), coalesce(mi.note, ''), coalesce(mi.conditions, '')
		from meeting_items mi join meetings m on m.tenant_id = mi.tenant_id and m.id = mi.meeting_id
		join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
		where mi.element_id = $1 order by m.scheduled_at`, *elementID)
	if err != nil {
		return nil, err
	}
	if f.Meetings, err = pgx.CollectRows(ms, func(r pgx.CollectableRow) (ChangeFileMeeting, error) {
		var x ChangeFileMeeting
		err := r.Scan(&x.Body, &x.At, &x.Outcome, &x.Note, &x.Conditions)
		return x, err
	}); err != nil {
		return nil, err
	}

	// Verifiche dopo il rilascio.
	vs, err := tx.Query(ctx, `select v.item, v.outcome, v.note, coalesce(m.display_name, ''), v.decided_at
		from change_verifications v left join members m on m.tenant_id = v.tenant_id and m.id = v.decided_by
		where v.change_id = $1 order by v.ordinal`, changeID)
	if err != nil {
		return nil, err
	}
	if f.Verifications, err = pgx.CollectRows(vs, func(r pgx.CollectableRow) (ChangeFileCheck, error) {
		var x ChangeFileCheck
		err := r.Scan(&x.Item, &x.Outcome, &x.Note, &x.By, &x.At)
		return x, err
	}); err != nil {
		return nil, err
	}

	// Consegna all'esercizio: l'ultimo passaggio in quella fase.
	var h ChangeFileHandover
	err = tx.QueryRow(ctx, `select coalesce(m.display_name, ''), a.created_at from activities a
		left join members m on m.tenant_id = a.tenant_id and m.id = a.actor_id
		where a.element_id = $1 and a.kind = 'state' and a.field_key = 'state' and a.added->>'name' = 'Consegnato all''esercizio'
		order by a.id desc limit 1`, *elementID).Scan(&h.By, &h.At)
	switch {
	case err == nil:
		h.At = h.At.UTC()
		f.HandedOver = &h
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	}
	return f, nil
}
