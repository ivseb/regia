package devsecops

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Portare avanti un rilascio pianificato (docs/releases.md, «Portare avanti un rilascio pianificato»):
//   - il prossimo passo, in una frase: che cosa manca, chi lo fa e con quale pulsante (NextStep);
//   - la modifica sul posto finché il rilascio è pianificato: change o richiesta, data, versione (UpdatePlan);
//   - la registrazione a mano, dove non c'è una pipeline (DeclarePlan). Passa dalla stessa strada della
//     pipeline: il gate dell'ambiente, l'ingest del rilascio e l'aggancio al piano. Il rilascio resta segnato
//     «dichiarato a mano», con chi, quando e il motivo, e l'audit devsecops.release.manual.

// NextStep è il prossimo passo di un rilascio pianificato, il primo che manca:
//   - change: manca il change o la richiesta;
//   - authorize: il change (con la sua scheda CHG-n) non è ancora autorizzato; Who dice chi lo autorizza;
//   - pipeline: si aspetta la versione nell'ambiente, dalla pipeline o registrata a mano;
//   - certify: il rilascio è arrivato, si prepara la certificazione del change.
type NextStep struct {
	Kind         string `json:"kind"`
	ChangeNumber string `json:"change_number,omitempty"`
	// ChangeKey: la scheda del change (CHG-12), se ce n'è una.
	ChangeKey   string `json:"change_key,omitempty"`
	ChangeState string `json:"change_state,omitempty"`
	// Pending: l'autorizzazione è già chiesta, si aspetta la decisione di Who.
	Pending bool     `json:"pending,omitempty"`
	Who     []string `json:"who"`
	// Missing: che cosa manca al change prima di chiedere l'autorizzazione: «window» (la finestra) e
	// «rollback» (la strategia di rollback). Chi pianifica deve sapere che il change non è compilato.
	Missing []string `json:"missing,omitempty"`
}

// DeclareInfo serve alla registrazione a mano di un rilascio pianificato.
type DeclareInfo struct {
	// Can: chi guarda può registrarlo (release manager, rilascio pianificato con un'applicazione).
	Can bool `json:"can"`
	// NeedsApplication: il piano ha solo lo spazio del team, non si sa quale applicazione esce.
	NeedsApplication bool `json:"needs_application"`
	// Service: il servizio del piano; Services: quelli dell'applicazione, fra cui scegliere se sono più d'uno.
	Service  string   `json:"service,omitempty"`
	Services []string `json:"services"`
	// Pipeline: l'applicazione ha già ricevuto rilasci da una pipeline (avviso: non è un modo di aggirarla).
	Pipeline *PipelineSeen `json:"pipeline,omitempty"`
}

// PipelineSeen dice quanti rilasci ha mandato la pipeline per i servizi dell'applicazione e l'ultimo.
type PipelineSeen struct {
	Releases int       `json:"releases"`
	Service  string    `json:"service"`
	LastAt   time.Time `json:"last_at"`
}

// nextStep calcola il prossimo passo del piano (nil se annullato).
func nextStep(ctx context.Context, tx pgx.Tx, p *PlanView) (*NextStep, error) {
	switch {
	case p.Status == "cancelled":
		return nil, nil
	case p.Status == "released":
		if p.Change == nil {
			return nil, nil
		}
		return &NextStep{Kind: "certify", ChangeNumber: p.Change.Number, ChangeKey: sqlval.Deref(p.Change.ElementKey), Who: []string{}}, nil
	case p.Change == nil:
		return &NextStep{Kind: "change", Who: []string{}}, nil
	}
	ns := &NextStep{Kind: "pipeline", ChangeNumber: p.Change.Number, ChangeKey: sqlval.Deref(p.Change.ElementKey), Who: []string{}}
	ca, err := ChangeAuthorization(ctx, tx, p.Change.Number)
	if err != nil {
		return nil, err
	}
	// Solo un change con la sua scheda in Regia si autorizza qui; un numero esterno o la chiave di una
	// richiesta li verifica il gate al momento del rilascio.
	if ca == nil || ca.Authorized() || ca.ElementID == nil {
		return ns, nil
	}
	ns.Kind = "authorize"
	if err := tx.QueryRow(ctx, `select coalesce(o.name, '') from elements e left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.id = $1`, *ca.ElementID).Scan(&ns.ChangeState); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	// L'autorizzazione già chiesta: chi deve decidere i passi aperti.
	rows, err := tx.Query(ctx, `select distinct coalesce(m.display_name, g.name, b.name) from approval_requests rq
		join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id and st.decision = 'pending'
		join approval_step_assignees a on a.tenant_id = st.tenant_id and a.step_id = st.id
		left join members m on m.tenant_id = a.tenant_id and m.id = a.member_id
		left join groups g on g.tenant_id = a.tenant_id and g.id = a.group_id
		left join governance_bodies b on b.tenant_id = a.tenant_id and b.id = a.body_id
		where rq.element_id = $1 and rq.status = 'pending' and coalesce(m.display_name, g.name, b.name) is not null
		order by 1 limit 4`, *ca.ElementID)
	if err != nil {
		return nil, err
	}
	if ns.Who, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}
	if len(ns.Who) > 0 {
		ns.Pending = true
		return ns, nil
	}
	// Non ancora chiesta: la porta avanti il change manager.
	rows, err = tx.Query(ctx, `select distinct coalesce(m.display_name, g.name) from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'change_manager'
		left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
		where sh.element_id = $1 and coalesce(m.display_name, g.name) is not null order by 1 limit 4`, *ca.ElementID)
	if err != nil {
		return nil, err
	}
	if ns.Who, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}
	if ns.Who == nil {
		ns.Who = []string{}
	}
	var start, rollback string
	if err := tx.QueryRow(ctx, `select coalesce(fields->>'finestra_inizio', ''), coalesce(fields->>'strategia_rollback', '') from elements where id = $1`,
		*ca.ElementID).Scan(&start, &rollback); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if start == "" {
		ns.Missing = append(ns.Missing, "window")
	}
	if strings.TrimSpace(rollback) == "" {
		ns.Missing = append(ns.Missing, "rollback")
	}
	return ns, nil
}

// appServices sono i servizi in esercizio dell'applicazione, per nome.
func appServices(ctx context.Context, tx pgx.Tx, appID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select name from application_release_services where application_element_id = $1 and archived_at is null order by lower(name)`, appID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if out == nil {
		out = []string{}
	}
	return out, err
}

// declareInfo prepara la registrazione a mano del piano ancora aperto.
func declareInfo(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *PlanView) (*DeclareInfo, error) {
	if p.Status != "planned" {
		return nil, nil
	}
	di := &DeclareInfo{Services: []string{}, Service: sqlval.Deref(p.Service)}
	if p.ApplicationID == nil {
		di.NeedsApplication = true
		return di, nil
	}
	di.Can = CanManageReleases(actor) && p.Asset == nil
	var err error
	if di.Services, err = appServices(ctx, tx, *p.ApplicationID); err != nil {
		return nil, err
	}
	var seen PipelineSeen
	err = tx.QueryRow(ctx, `select count(*)::int, coalesce(max(r.released_at), 'epoch'::timestamptz),
			coalesce((array_agg(sv.name order by r.released_at desc))[1], '')
		from releases r join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
		where r.manual_at is null and (sv.id::text = $2 or ($2 = '' and sv.application_element_id = $1))`,
		*p.ApplicationID, sqlval.Deref(p.serviceID)).Scan(&seen.Releases, &seen.LastAt, &seen.Service)
	if err != nil {
		return nil, err
	}
	if seen.Releases > 0 {
		seen.LastAt = seen.LastAt.UTC()
		di.Pipeline = &seen
	}
	return di, nil
}

// ---------------------------------------------------------------------------
// Modificare sul posto

// PlanUpdate è la modifica di un rilascio pianificato singolo: versione, change o richiesta, data e
// (se indicata) la nota. Sostituisce i valori di prima: un change e una richiesta vuoti tolgono il change.
type PlanUpdate struct {
	Version    string  `json:"version"`
	Change     string  `json:"change"`
	Request    string  `json:"request"`
	PlannedFor string  `json:"planned_for"`
	Note       *string `json:"note"`
	// WindowStart e WindowEnd: la finestra del rilascio (RFC 3339); vuote tolgono quella scritta sul piano.
	WindowStart string `json:"window_start"`
	WindowEnd   string `json:"window_end"`
}

// UpdatePlan modifica il rilascio pianificato finché la pipeline (o la registrazione a mano) non l'ha
// portato: si annota nel registro che cosa è cambiato. Il rilascio di un asset si modifica dal suo modulo.
func (s *Service) UpdatePlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in PlanUpdate) (*ReleaseDetail, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	if err := lock(ctx, tx, "dso/plan/"+id); err != nil {
		return nil, err
	}
	plans, err := s.loadPlans(ctx, tx, "p.id = $1", id)
	if err != nil {
		return nil, err
	}
	if len(plans) == 0 {
		return nil, engine.ErrNotFound
	}
	p := plans[0]
	if p.Status != "planned" {
		return nil, engine.InvalidCode("validation.devsecops.plan_not_open", "status", "il rilascio non è più pianificato: è già arrivato dalla pipeline o è stato annullato")
	}
	if p.Asset != nil {
		return nil, engine.InvalidCode("validation.devsecops.plan_in_asset", "plan",
			"questo rilascio fa parte del rilascio di un asset: si modifica da «Modifica il rilascio» dell'asset")
	}
	version := clip(strings.TrimSpace(in.Version), 200)
	if version == "" {
		return nil, engine.Required("version", "indica la versione o il nome del rilascio")
	}
	plannedFor, err := planDate(in.PlannedFor)
	if err != nil {
		return nil, err
	}
	winStart, winEnd, err := planWindow(in.WindowStart, in.WindowEnd)
	if err != nil {
		return nil, err
	}
	note := p.Note
	if in.Note != nil {
		if note, err = planNote(*in.Note); err != nil {
			return nil, err
		}
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	changeID, number, err := s.planChangeOf(ctx, tx, actor, in.Change, in.Request, sqlval.Deref(p.ApplicationID), st)
	if err != nil {
		return nil, err
	}
	// Che cosa cambia, per il registro.
	diff := map[string]any{}
	oldNumber := ""
	if p.Change != nil {
		oldNumber = p.Change.Number
	}
	oldDay := sqlval.Deref(p.PlannedFor)
	newDay, _ := plannedFor.(string)
	if version != p.Version {
		diff["version"] = map[string]any{"from": p.Version, "to": version}
	}
	if number != oldNumber {
		diff["change"] = map[string]any{"from": oldNumber, "to": number}
	}
	if newDay != oldDay {
		diff["planned_for"] = map[string]any{"from": oldDay, "to": newDay}
	}
	if note != p.Note {
		diff["note"] = map[string]any{"from": p.Note, "to": note}
	}
	oldWin, newWin := "", ""
	if p.WindowStart != nil && p.WindowEnd != nil {
		oldWin = p.WindowStart.UTC().Format(time.RFC3339) + "/" + p.WindowEnd.UTC().Format(time.RFC3339)
	}
	if ws, ok := winStart.(time.Time); ok {
		newWin = ws.Format(time.RFC3339) + "/" + winEnd.(time.Time).Format(time.RFC3339)
	}
	if newWin != oldWin {
		diff["window"] = map[string]any{"from": oldWin, "to": newWin}
	}
	if len(diff) == 0 {
		return s.ReleaseDetailOf(ctx, tx, actor, id)
	}
	if !strings.EqualFold(version, p.Version) {
		var dup bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from release_plans q, release_plans p where p.id = $1 and q.id <> p.id and q.status = 'planned'
			and lower(q.version) = lower($2) and coalesce(q.environment, '') = coalesce(p.environment, '')
			and q.application_id is not distinct from p.application_id and q.space_id is not distinct from p.space_id
			and q.service_id is not distinct from p.service_id)`, id, version).Scan(&dup); err != nil {
			return nil, err
		}
		if dup {
			return nil, engine.InvalidParams("validation.devsecops.plan_duplicate", "version", map[string]any{"version": version, "environment": p.Environment},
				"c'è già un rilascio pianificato %s in %s", version, p.Environment)
		}
	}
	if _, err := tx.Exec(ctx, `update release_plans set version = $2, change_id = $3, planned_for = $4::date, note = $5, window_start = $6, window_end = $7, updated_at = now() where id = $1`,
		id, version, sqlval.NullableTrim(changeID), plannedFor, note, winStart, winEnd); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.release_plan.update", "release_plan", id, diff); err != nil {
		return nil, err
	}
	// Con la versione nuova il rilascio può essere già arrivato.
	if !strings.EqualFold(version, p.Version) {
		if err := s.attachDeclared(ctx, tx, actor, id); err != nil {
			return nil, err
		}
	}
	return s.ReleaseDetailOf(ctx, tx, actor, id)
}

// ---------------------------------------------------------------------------
// Registrare a mano

// DeclareInput è la registrazione a mano: quando è uscita (RFC 3339, vuoto = adesso), perché la si
// registra a mano (obbligatorio) e, se l'applicazione ha più servizi, quale.
type DeclareInput struct {
	At      string `json:"at"`
	Reason  string `json:"reason"`
	Service string `json:"service"`
}

// DeclarePlan registra che la versione pianificata è uscita, senza pipeline. Valuta il gate dell'ambiente
// come farebbe la pipeline: con il gate rosso la registrazione è rifiutata con i motivi, tranne per chi
// amministra l'organizzazione, che lo supera d'ufficio con la motivazione (engine/by_admin.go); un override
// approvato vale come per la pipeline. Poi il rilascio entra con lo stesso ingest (deploy compreso, come
// una dichiarazione della pipeline) e si aggancia al piano.
func (s *Service) DeclarePlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in DeclareInput) (*ReleaseDetail, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	if len([]rune(reason)) > 1000 {
		return nil, engine.TooLong("reason", 1000, "il motivo è troppo lungo (al massimo 1000 caratteri)")
	}
	now := s.now()
	at := now
	if v := strings.TrimSpace(in.At); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return nil, engine.DateInvalid("at", "data e ora non valide (RFC 3339): %s", v)
		}
		at = t
	}
	if at.After(now.Add(5 * time.Minute)) {
		return nil, engine.InvalidCode("validation.devsecops.release_manual_future", "at", "la data è nel futuro: si registra un rilascio quando è uscito")
	}
	if err := lock(ctx, tx, "dso/plan/"+id); err != nil {
		return nil, err
	}
	plans, err := s.loadPlans(ctx, tx, "p.id = $1", id)
	if err != nil {
		return nil, err
	}
	if len(plans) == 0 {
		return nil, engine.ErrNotFound
	}
	p := plans[0]
	if p.Status != "planned" {
		return nil, engine.InvalidCode("validation.devsecops.plan_not_open", "status", "il rilascio non è più pianificato: è già arrivato dalla pipeline o è stato annullato")
	}
	if p.ApplicationID == nil {
		return nil, engine.InvalidCode("validation.devsecops.manual_needs_application", "application",
			"il rilascio pianificato non dice quale applicazione esce: per registrarlo a mano serve l'applicazione")
	}
	if p.Asset != nil {
		return nil, engine.InvalidCode("validation.devsecops.plan_in_asset", "plan",
			"questo rilascio fa parte del rilascio di un asset: si modifica da «Modifica il rilascio» dell'asset")
	}
	svc, known, err := manualService(ctx, tx, &p, in.Service)
	if err != nil {
		return nil, err
	}
	number := ""
	if p.Change != nil {
		number = p.Change.Number
	}
	// Il gate dell'ambiente, la stessa domanda che farebbe la pipeline (la decisione si registra).
	gin := GateInput{Application: *p.ApplicationID, Environment: p.Environment, Change: number, Version: p.Version}
	if known {
		gin.Service = svc
	}
	out, err := s.Decide(ctx, tx, actor, gin)
	if err != nil {
		return nil, err
	}
	byAdmin := false
	if out.Result == "fail" {
		if !engine.ActsAsAdmin(actor) {
			return nil, gateRefused(ctx, out, p.Version, p.Environment)
		}
		// Chi amministra lo supera d'ufficio: con la motivazione, nella storia dell'applicazione e nell'audit.
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "devsecops.manual_release_gate", ElementID: *p.ApplicationID,
			InPlaceOf: "il gate di rilascio", NeedReason: true,
			Extra: map[string]any{"plan": p.ID, "version": p.Version, "environment": p.Environment, "decision": out.DecisionID}}); err != nil {
			return nil, err
		}
		byAdmin = true
	}
	rel := contract.Release{Service: contract.Service{Name: svc}, Version: p.Version, Environment: p.Environment, ChangeNumber: number, At: at}
	if !known {
		rel.Service.Application = sqlval.Deref(p.ApplicationKey)
	}
	rc, err := s.ingestReleaseAs(ctx, tx, actor, rel, true)
	if err != nil {
		return nil, err
	}
	if rc.Changed {
		if _, err := tx.Exec(ctx, `update releases set manual_by = $2, manual_at = now(), manual_reason = $3, updated_at = now() where id = $1`,
			rc.ID, sqlval.NullableTrim(actor.MemberID), reason); err != nil {
			return nil, err
		}
	}
	// L'ingest aggancia il piano (matchPlan); se il rilascio era già di un altro piano, questo si aggancia lo stesso.
	var status string
	if err := tx.QueryRow(ctx, "select status from release_plans where id = $1", id).Scan(&status); err != nil {
		return nil, err
	}
	if status == "planned" {
		var taken bool
		if err := tx.QueryRow(ctx, "select exists (select 1 from release_plans where release_id = $1)", rc.ID).Scan(&taken); err != nil {
			return nil, err
		}
		if !taken {
			if err := s.attachPlan(ctx, tx, actor, id, rc.ID); err != nil {
				return nil, err
			}
		}
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.release.manual", "release", rc.ID, map[string]any{"plan": id, "service": svc,
		"version": p.Version, "environment": p.Environment, "change": number, "at": at.UTC(), "reason": reason,
		"gate": out.Result, "decision": out.DecisionID, "by_admin": byAdmin, "created": rc.Created}); err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, rc.ID)
}

// manualService sceglie il servizio del rilascio registrato a mano: quello del piano, quello scelto fra i
// servizi dell'applicazione, l'unico che ha; senza servizi ne nasce uno con il codice dell'applicazione
// (known falso: lo crea l'ingest, come farebbe la pipeline al primo rilascio).
func manualService(ctx context.Context, tx pgx.Tx, p *PlanView, chosen string) (name string, known bool, err error) {
	if p.Service != nil && *p.Service != "" {
		return *p.Service, true, nil
	}
	list, err := appServices(ctx, tx, *p.ApplicationID)
	if err != nil {
		return "", false, err
	}
	if c := strings.TrimSpace(chosen); c != "" {
		for _, n := range list {
			if strings.EqualFold(n, c) {
				return n, true, nil
			}
		}
		return "", false, engine.InvalidParams("validation.devsecops.service_unknown", "service", map[string]any{"service": c}, "servizio sconosciuto: %s", c)
	}
	switch len(list) {
	case 1:
		return list[0], true, nil
	case 0:
	default:
		return "", false, engine.InvalidParams("validation.devsecops.manual_service_required", "service", map[string]any{"services": strings.Join(list, ", ")},
			"l'applicazione ha più servizi (%s): scegli quale è uscito", strings.Join(list, ", "))
	}
	var code *string
	if err := tx.QueryRow(ctx, `select a.code from elements e left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id where e.id = $1`,
		*p.ApplicationID).Scan(&code); err != nil {
		return "", false, err
	}
	name = strings.ToLower(strings.TrimSpace(sqlval.Deref(code)))
	if name == "" {
		name = strings.ToLower(sqlval.Deref(p.ApplicationKey))
	}
	// Un servizio con quel nome di un'altra applicazione non si prende: si distingue con la chiave.
	var other bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from services where lower(name) = $1 and application_element_id is distinct from $2)`,
		name, *p.ApplicationID).Scan(&other); err != nil {
		return "", false, err
	}
	if other {
		name += "-" + strings.ToLower(sqlval.Deref(p.ApplicationKey))
	}
	return name, false, nil
}

// gateRefused è il rifiuto della registrazione a mano con i motivi del gate: in italiano nel dettaglio,
// nella lingua di chi legge nel parametro reasons (errors.validation.devsecops.manual_gate_failed).
func gateRefused(ctx context.Context, out *GateOutcome, version, env string) error {
	it := []string{}
	for _, r := range out.Reasons {
		if r.Status == "fail" && !r.Overridden {
			it = append(it, r.Message)
		}
	}
	tr := make([]string, len(it))
	for i, m := range it {
		tr[i] = i18n.Phrase(i18n.Lang(ctx), m)
	}
	return engine.InvalidParams("validation.devsecops.manual_gate_failed", "gate",
		map[string]any{"version": version, "environment": env, "reasons": strings.Join(tr, " ")},
		"%s", fmt.Sprintf("il gate di rilascio blocca %s in %s: %s", version, env, strings.Join(it, " ")))
}
