package privacy

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Violazioni dei dati personali (art. 33 GDPR, da verificare): non una tabella, ma gli incidenti
// esistenti che toccano dati personali. Due insiemi distinti: le «violazioni» sono solo gli incidenti
// che il DPO ha segnato come tali (e solo per queste corre l'orologio delle 72 ore); gli incidenti
// collegati a un trattamento o che colpiscono un'applicazione con dati personali, e che il DPO non ha
// ancora valutato, sono «da valutare», senza orologio. «Non è una violazione» registra il segno con
// personal = false: l'incidente esce dall'elenco e la valutazione resta. La notifica all'autorità è dovuta senza ingiustificato ritardo e, ove possibile, entro 72 ore da
// quando se ne è venuti a conoscenza: qui si conta dalla rilevazione dell'incidente.

// TreatmentRef è un trattamento citato da una violazione o da un'applicazione.
type TreatmentRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Breach è un incidente visto dal DPO.
type Breach struct {
	ID            string     `json:"id"`
	Key           string     `json:"key"`
	Title         string     `json:"title"`
	Phase         string     `json:"phase"`
	PhaseCategory string     `json:"phase_category"`
	Major         bool       `json:"major"`
	DetectedAt    time.Time  `json:"detected_at"`
	ResolvedAt    *time.Time `json:"resolved_at"`
	// Personal: il DPO l'ha segnato come violazione. ToAssess: tocca dati personali (trattamento o
	// applicazione) ma il DPO non l'ha ancora valutato. Source: manual (valutato dal DPO), treatment,
	// application, none.
	Personal bool   `json:"personal"`
	ToAssess bool   `json:"to_assess"`
	Source   string `json:"source"`
	Note     string `json:"note"`
	// DeadlineAt: rilevazione + 72 ore. HoursLeft è negativo a scadenza passata.
	DeadlineAt time.Time `json:"deadline_at"`
	HoursLeft  float64   `json:"hours_left"`
	// Status: open (da notificare), overdue (scaduta e non notificata), notified, notified_late,
	// not_required; to_assess (da valutare, senza orologio); none (valutato: non è una violazione).
	Status      string         `json:"status"`
	NotifiedAt  *time.Time     `json:"notified_at"`
	NotRequired bool           `json:"not_required"`
	Reason      string         `json:"not_required_reason"`
	Closed      bool           `json:"closed"`
	Application []AppRef       `json:"applications"`
	Treatments  []TreatmentRef `json:"treatments"`
}

// BreachInput segna un incidente come violazione (o toglie il segno) e indica i trattamenti coinvolti.
type BreachInput struct {
	Personal     bool     `json:"personal"`
	Note         string   `json:"note"`
	TreatmentIDs []string `json:"treatment_ids"`
}

// NotifyInput registra la notifica all'autorità: inviata (NotifiedAt vuoto = adesso), non dovuta con il motivo, oppure da azzerare.
type NotifyInput struct {
	NotifiedAt  string `json:"notified_at"`
	NotRequired bool   `json:"not_required"`
	Reason      string `json:"reason"`
	Clear       bool   `json:"clear"`
}

// Breaches elenca le violazioni segnate dal DPO e gli incidenti da valutare (privacy.read); all = tutti
// gli incidenti, per segnarne uno che i criteri non hanno riconosciuto. Prima le violazioni da
// notificare, per scadenza, poi quelle da valutare.
func (s *Service) Breaches(ctx context.Context, tx pgx.Tx, actor engine.Actor, all bool) ([]Breach, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	return s.breaches(ctx, tx, all, "")
}

func (s *Service) breaches(ctx context.Context, tx pgx.Tx, all bool, only string) ([]Breach, error) {
	rows, err := tx.Query(ctx, `select e.id::text, coalesce(e.ref, ''), e.title, coalesce(o.name, ''), coalesce(o.category, ''),
		x.is_major, x.detected_at, x.resolved_at, mk.personal, coalesce(mk.note, ''), mk.notified_at, coalesce(mk.not_required, false),
		coalesce(mk.not_required_reason, '')
		from ext_incident x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join privacy_incident_marks mk on mk.tenant_id = x.tenant_id and mk.incident_id = x.element_id
		where ($1 = '' or e.id::text = $1)
		order by x.detected_at desc limit 500`, only)
	if err != nil {
		return nil, err
	}
	var list []Breach
	var marks []*bool
	for rows.Next() {
		var b Breach
		var mark *bool
		if err := rows.Scan(&b.ID, &b.Key, &b.Title, &b.Phase, &b.PhaseCategory, &b.Major, &b.DetectedAt, &b.ResolvedAt, &mark, &b.Note,
			&b.NotifiedAt, &b.NotRequired, &b.Reason); err != nil {
			rows.Close()
			return nil, err
		}
		b.Closed = b.PhaseCategory == "done" || b.PhaseCategory == "cancelled"
		b.Application, b.Treatments = []AppRef{}, []TreatmentRef{}
		list, marks = append(list, b), append(marks, mark)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return []Breach{}, nil
	}
	idx := map[string]int{}
	ids := make([]string, len(list))
	for i, b := range list {
		idx[b.ID], ids[i] = i, b.ID
	}
	// Applicazioni colpite.
	ar, err := tx.Query(ctx, `select r.source_id::text, e.id::text, coalesce(e.ref, ''), e.title, coalesce(a.data_classification, '')
		from relations r
		join elements e on e.tenant_id = r.tenant_id and e.id = r.target_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		where r.source_id = any($1::uuid[]) and r.type_id = (select id from relation_types where key = 'incident_impacts')
		order by e.title`, ids)
	if err != nil {
		return nil, err
	}
	for ar.Next() {
		var iid string
		var a AppRef
		if err := ar.Scan(&iid, &a.ID, &a.Key, &a.Name, &a.Classification); err != nil {
			ar.Close()
			return nil, err
		}
		a.Personal, a.Credentials, a.Financial = dataKinds(a.Classification)
		list[idx[iid]].Application = append(list[idx[iid]].Application, a)
	}
	ar.Close()
	if err := ar.Err(); err != nil {
		return nil, err
	}
	// Trattamenti coinvolti.
	tr, err := tx.Query(ctx, `select l.incident_id::text, t.id::text, t.name from privacy_incident_treatments l
		join privacy_treatments t on t.tenant_id = l.tenant_id and t.id = l.treatment_id
		where l.incident_id = any($1::uuid[]) order by lower(t.name)`, ids)
	if err != nil {
		return nil, err
	}
	for tr.Next() {
		var iid string
		var t TreatmentRef
		if err := tr.Scan(&iid, &t.ID, &t.Name); err != nil {
			tr.Close()
			return nil, err
		}
		list[idx[iid]].Treatments = append(list[idx[iid]].Treatments, t)
	}
	tr.Close()
	if err := tr.Err(); err != nil {
		return nil, err
	}
	now := s.now()
	out := []Breach{}
	for i := range list {
		b := list[i]
		appPersonal := slices.ContainsFunc(b.Application, func(a AppRef) bool { return a.Personal })
		switch {
		case marks[i] != nil:
			b.Personal, b.Source = *marks[i], "manual"
		case len(b.Treatments) > 0:
			b.ToAssess, b.Source = true, "treatment"
		case appPersonal:
			b.ToAssess, b.Source = true, "application"
		default:
			b.Source = "none"
		}
		if !b.Personal && !b.ToAssess && !all && only == "" {
			continue
		}
		b.DeadlineAt = b.DetectedAt.Add(BreachHours * time.Hour)
		b.HoursLeft = b.DeadlineAt.Sub(now).Hours()
		switch {
		case b.ToAssess:
			b.Status = "to_assess"
		case !b.Personal:
			b.Status = "none"
		case b.NotRequired:
			b.Status = "not_required"
		case b.NotifiedAt != nil && b.NotifiedAt.After(b.DeadlineAt):
			b.Status = "notified_late"
		case b.NotifiedAt != nil:
			b.Status = "notified"
		case b.HoursLeft < 0:
			b.Status = "overdue"
		default:
			b.Status = "open"
		}
		out = append(out, b)
	}
	rank := map[string]int{"overdue": 0, "open": 1, "notified_late": 2, "notified": 3, "not_required": 4, "to_assess": 5, "none": 6}
	slices.SortStableFunc(out, func(a, b Breach) int {
		if a.Personal != b.Personal {
			if a.Personal {
				return -1
			}
			return 1
		}
		if rank[a.Status] != rank[b.Status] {
			return rank[a.Status] - rank[b.Status]
		}
		if a.Status == "open" || a.Status == "overdue" {
			return a.DeadlineAt.Compare(b.DeadlineAt)
		}
		return b.DetectedAt.Compare(a.DetectedAt)
	})
	return out, nil
}

// Breach legge una violazione (privacy.read), anche se non è ancora segnata come personale.
func (s *Service) Breach(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Breach, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if !isUUID(id) {
		return nil, engine.ErrNotFound
	}
	list, err := s.breaches(ctx, tx, true, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// SetBreach segna un incidente come violazione di dati personali (o ne toglie il segno) e ne collega i
// trattamenti (privacy.write).
func (s *Service) SetBreach(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in BreachInput) (*Breach, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if !isUUID(id) {
		return nil, engine.ErrNotFound
	}
	if err := checkElements(ctx, tx, "id", "element", []string{id}, "incident"); err != nil {
		return nil, engine.ErrNotFound
	}
	in.Note = strings.TrimSpace(in.Note)
	if err := checkLen("note", in.Note, 2000); err != nil {
		return nil, err
	}
	ids := uniq(in.TreatmentIDs)
	for _, t := range ids {
		if !isUUID(t) {
			return nil, engine.NotFound("treatment_ids", "", "trattamento non trovato")
		}
	}
	if len(ids) > 0 {
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from privacy_treatments where id = any($1::uuid[])`, ids).Scan(&n); err != nil {
			return nil, err
		}
		if n != len(ids) {
			return nil, engine.NotFound("treatment_ids", "", "trattamento non trovato")
		}
	}
	if _, err := tx.Exec(ctx, `insert into privacy_incident_marks (tenant_id, incident_id, personal, note, marked_by)
		values (app_tenant(), $1, $2, $3, $4)
		on conflict (tenant_id, incident_id) do update set personal = excluded.personal, note = excluded.note, marked_by = excluded.marked_by, marked_at = now()`,
		id, in.Personal, in.Note, sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `delete from privacy_incident_treatments where incident_id = $1`, id); err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		if _, err := tx.Exec(ctx, `insert into privacy_incident_treatments (tenant_id, incident_id, treatment_id)
			select app_tenant(), $1, t from unnest($2::uuid[]) t`, id, ids); err != nil {
			return nil, err
		}
	}
	if err := auditEv(ctx, tx, actor, "privacy.breach.mark", "incident", id, map[string]any{"personal": in.Personal, "treatments": len(ids)}); err != nil {
		return nil, err
	}
	return s.Breach(ctx, tx, actor, id)
}

// NotifyBreach registra la notifica all'autorità di controllo, oppure che non è dovuta (con il motivo),
// oppure la azzera (privacy.write). Segna anche l'incidente come violazione di dati personali.
func (s *Service) NotifyBreach(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotifyInput) (*Breach, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if !isUUID(id) {
		return nil, engine.ErrNotFound
	}
	if err := checkElements(ctx, tx, "id", "element", []string{id}, "incident"); err != nil {
		return nil, engine.ErrNotFound
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if err := checkLen("reason", in.Reason, 2000); err != nil {
		return nil, err
	}
	var at *time.Time
	switch {
	case in.Clear:
	case in.NotRequired:
		if in.Reason == "" {
			return nil, engine.InvalidCode("validation.privacy.reason_required", "reason", "indica perché la notifica non è dovuta")
		}
	default:
		t := s.now()
		if strings.TrimSpace(in.NotifiedAt) != "" {
			p, err := time.Parse(time.RFC3339, strings.TrimSpace(in.NotifiedAt))
			if err != nil {
				return nil, engine.DateInvalid("notified_at", "data e ora non valide (formato RFC 3339)")
			}
			t = p
		}
		if t.After(s.now().Add(5 * time.Minute)) {
			return nil, engine.InvalidCode("validation.privacy.notified_future", "notified_at", "la notifica non può essere nel futuro")
		}
		at = &t
	}
	reason := in.Reason
	if !in.NotRequired {
		reason = ""
	}
	if _, err := tx.Exec(ctx, `insert into privacy_incident_marks (tenant_id, incident_id, personal, notified_at, notified_by, not_required, not_required_reason, marked_by)
		values (app_tenant(), $1, true, $2, $3, $4, $5, $3)
		on conflict (tenant_id, incident_id) do update set notified_at = excluded.notified_at, notified_by = excluded.notified_by,
			not_required = excluded.not_required, not_required_reason = excluded.not_required_reason`,
		id, at, sqlval.Nullable(actor.MemberID), in.NotRequired && !in.Clear, reason); err != nil {
		return nil, err
	}
	if err := auditEv(ctx, tx, actor, "privacy.breach.notify", "incident", id, map[string]any{"not_required": in.NotRequired && !in.Clear, "cleared": in.Clear}); err != nil {
		return nil, err
	}
	return s.Breach(ctx, tx, actor, id)
}

// ---------------------------------------------------------------------------
// La violazione vista da chi gestisce l'incidente

// EventBreachPossible: evento della notifica al DPO per un incidente che tocca dati personali.
const EventBreachPossible = "privacy_breach_possible"

// EventBreachToAssess: evento della notifica al DPO per un incidente da valutare (nessuna scadenza).
const EventBreachToAssess = "privacy_breach_to_assess"

// IncidentNotice è la fascia «Possibile violazione di dati personali» della scheda dell'incidente:
// la vede chi vede l'incidente, senza i permessi della privacy (i trattamenti non si mostrano).
type IncidentNotice struct {
	// Source: manual (segnato dal DPO), treatment, application.
	Source string `json:"source"`
	// Applications: le applicazioni colpite che dichiarano dati personali.
	Applications []string   `json:"applications"`
	DeadlineAt   time.Time  `json:"deadline_at"`
	HoursLeft    float64    `json:"hours_left"`
	Status       string     `json:"status"` // open, overdue, notified, notified_late, not_required, to_assess
	NotifiedAt   *time.Time `json:"notified_at"`
	// DPOs: chi ha il ruolo con privacy.write e riceve l'avviso; AlertedAt: quando è partito.
	DPOs      []string   `json:"dpos"`
	AlertedAt *time.Time `json:"alerted_at"`
}

// IncidentPrivacy restituisce la fascia della violazione per un incidente, nil se non tocca dati
// personali (o se il DPO l'ha escluso). Per un incidente ancora da valutare lo stato è to_assess. Nessun controllo di permesso: lo fa chi mostra l'incidente.
func IncidentPrivacy(ctx context.Context, tx pgx.Tx, incidentID string) (*IncidentNotice, error) {
	list, err := New().breaches(ctx, tx, false, incidentID)
	if err != nil || len(list) == 0 || (!list[0].Personal && !list[0].ToAssess) {
		return nil, err
	}
	b := list[0]
	n := &IncidentNotice{Source: b.Source, Applications: []string{}, DeadlineAt: b.DeadlineAt, HoursLeft: b.HoursLeft, Status: b.Status, NotifiedAt: b.NotifiedAt}
	for _, a := range b.Application {
		if a.Personal {
			n.Applications = append(n.Applications, a.Name)
		}
	}
	_, names, err := dpos(ctx, tx)
	if err != nil {
		return nil, err
	}
	n.DPOs = names
	if err := tx.QueryRow(ctx, `select min(created_at) from notifications where element_id = $1 and kind = $2 and payload ->> 'event' in ($3, $4)`,
		incidentID, notify.KindRisk, EventBreachPossible, EventBreachToAssess).Scan(&n.AlertedAt); err != nil {
		return nil, err
	}
	return n, nil
}

// dpos: i membri attivi con un ruolo d'organizzazione che dà privacy.write (non chi ha tutto per
// amministrazione: l'avviso va a chi tiene la privacy).
func dpos(ctx context.Context, tx pgx.Tx) (ids, names []string, err error) {
	return membersWith(ctx, tx, rbac.PrivacyWrite)
}

// IncidentManagers: chi apre e gestisce gli incidenti (un ruolo d'organizzazione con
// incident.manage). La Vista DPO lo nomina a chi non può aprire un incidente da sé:
// una violazione dei dati si registra su un incidente.
func IncidentManagers(ctx context.Context, tx pgx.Tx) ([]string, error) {
	_, names, err := membersWith(ctx, tx, rbac.IncidentManage)
	return names, err
}

// membersWith: i membri attivi con un ruolo d'organizzazione che dà il permesso (non chi ha tutto
// per amministrazione).
func membersWith(ctx context.Context, tx pgx.Tx, perm string) (ids, names []string, err error) {
	rows, err := tx.Query(ctx, `select m.id::text, m.display_name from members m
		where m.status = 'active' and exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and $1 = any(r.permissions) and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))))
		order by lower(m.display_name)`, perm)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, nil, err
		}
		ids, names = append(ids, id), append(names, name)
	}
	if names == nil {
		names = []string{}
	}
	return ids, names, rows.Err()
}

// AlertDPO avvisa il DPO, una volta sola, quando un incidente risulta toccare dati personali e la
// notifica al Garante non è ancora registrata. La chiama il modulo degli incidenti dopo la
// creazione e dopo ogni collegamento di un'applicazione.
func AlertDPO(ctx context.Context, tx pgx.Tx, actor engine.Actor, incidentID string) error {
	n, err := IncidentPrivacy(ctx, tx, incidentID)
	if err != nil || n == nil || n.AlertedAt != nil || (n.Status != "open" && n.Status != "overdue" && n.Status != "to_assess") {
		return err
	}
	ids, _, err := dpos(ctx, tx)
	if err != nil || len(ids) == 0 {
		return err
	}
	payload := map[string]any{"event": EventBreachPossible, "due": n.DeadlineAt.In(rome()).Format("02/01/2006 15:04")}
	if n.Status == "to_assess" {
		payload = map[string]any{"event": EventBreachToAssess}
	}
	_, err = notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindRisk, ElementID: incidentID, ActorID: actor.MemberID, Members: ids, Payload: payload})
	return err
}

// rome: il fuso delle scadenze nelle notifiche, come per le notifiche normative degli incidenti.
func rome() *time.Location {
	if l, err := time.LoadLocation("Europe/Rome"); err == nil {
		return l
	}
	return time.UTC
}

func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.risk." + EventBreachPossible: {
			It: "Possibile violazione di dati personali: incidente {key}, notifica al Garante entro {due}",
			En: "Possible personal data breach: incident {key}, notify the supervisory authority by {due}"},
		"notify.risk." + EventBreachToAssess: {
			It: "Incidente {key} su dati personali: da valutare se è una violazione",
			En: "Incident {key} involves personal data: assess whether it is a breach"},
	})
}
