package release

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/gate"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/plan"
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
func nextStep(ctx context.Context, tx pgx.Tx, p *plan.PlanView) (*NextStep, error) {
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
	ca, err := plan.ChangeAuthorization(ctx, tx, p.Change.Number)
	if err != nil {
		return nil, err
	}
	// Solo un change con la sua scheda in Regia si autorizza qui; un numero esterno o la chiave di una
	// richiesta li verifica il gate al momento del rilascio.
	if ca == nil || ca.Authorized() || ca.ElementID == nil {
		return ns, nil
	}
	ns.Kind = "authorize"
	q := releasesql.New(tx)
	if ns.ChangeState, err = q.ChangeStateName(ctx, *ca.ElementID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	// L'autorizzazione già chiesta: chi deve decidere i passi aperti.
	if ns.Who, err = q.PendingApprovers(ctx, *ca.ElementID); err != nil {
		return nil, err
	}
	if len(ns.Who) > 0 {
		ns.Pending = true
		return ns, nil
	}
	// Non ancora chiesta: la porta avanti il change manager.
	if ns.Who, err = q.ChangeManagerNames(ctx, *ca.ElementID); err != nil {
		return nil, err
	}
	if ns.Who == nil {
		ns.Who = []string{}
	}
	fields, err := q.ChangeWindowFields(ctx, *ca.ElementID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	start, rollback := fields.WindowStart, fields.Rollback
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
	out, err := releasesql.New(tx).ApplicationServiceNames(ctx, appID)
	if out == nil {
		out = []string{}
	}
	return out, err
}

// declareInfo prepara la registrazione a mano del piano ancora aperto.
func declareInfo(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *plan.PlanView) (*DeclareInfo, error) {
	if p.Status != "planned" {
		return nil, nil
	}
	di := &DeclareInfo{Services: []string{}, Service: sqlval.Deref(p.Service)}
	if p.ApplicationID == nil {
		di.NeedsApplication = true
		return di, nil
	}
	di.Can = plan.CanManageReleases(actor) && p.Asset == nil
	var err error
	if di.Services, err = appServices(ctx, tx, *p.ApplicationID); err != nil {
		return nil, err
	}
	row, err := releasesql.New(tx).PipelineSeen(ctx, releasesql.PipelineSeenParams{ApplicationID: *p.ApplicationID, ServiceID: sqlval.Deref(p.ServiceID)})
	if err != nil {
		return nil, err
	}
	seen := PipelineSeen{Releases: int(row.Releases), Service: row.Service, LastAt: *row.LastAt}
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
	if !plan.CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	if err := plan.TargetReadable(ctx, tx, id); err != nil {
		return nil, err
	}
	p, err := s.loadPlanToEdit(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	edit, err := parsePlanEdit(in, &p)
	if err != nil {
		return nil, err
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	changeID, number, err := s.PlanChangeOf(ctx, tx, actor, in.Change, in.Request, sqlval.Deref(p.ApplicationID), st)
	if err != nil {
		return nil, err
	}
	diff := planUpdateDiff(&p, edit, number)
	if len(diff) == 0 {
		return s.ReleaseDetailOf(ctx, tx, actor, id)
	}
	version := edit.version
	if err := checkPlanDuplicate(ctx, tx, id, version, &p); err != nil {
		return nil, err
	}
	update := releasesql.UpdatePlanParams{ID: id, Version: version, ChangeID: sqlval.OptionalString(changeID), PlannedFor: releasePlannedDate(edit.plannedFor), Note: edit.note,
		WindowStart: edit.startAt, WindowEnd: edit.endAt}
	if err := releasesql.New(tx).UpdatePlan(ctx, update); err != nil {
		return nil, err
	}
	if err := core.AuditEvent(ctx, tx, actor, "devsecops.release_plan.update", "release_plan", id, diff); err != nil {
		return nil, err
	}
	// Con la versione nuova il rilascio può essere già arrivato.
	if !strings.EqualFold(version, p.Version) {
		if err := s.AttachDeclared(ctx, tx, actor, id); err != nil {
			return nil, err
		}
	}
	return s.ReleaseDetailOf(ctx, tx, actor, id)
}

// loadPlanToEdit blocca e legge il piano da modificare: deve essere ancora pianificato e non far parte del
// rilascio di un asset.
func (s *Service) loadPlanToEdit(ctx context.Context, tx pgx.Tx, id string) (plan.PlanView, error) {
	if err := core.Lock(ctx, tx, "dso/plan/"+id); err != nil {
		return plan.PlanView{}, err
	}
	plans, err := s.LoadPlans(ctx, tx, "p.id = $1", id)
	if err != nil {
		return plan.PlanView{}, err
	}
	if len(plans) == 0 {
		return plan.PlanView{}, engine.ErrNotFound
	}
	p := plans[0]
	if p.Status != "planned" {
		return plan.PlanView{}, engine.InvalidCode("validation.devsecops.plan_not_open", "status", "il rilascio non è più pianificato: è già arrivato dalla pipeline o è stato annullato")
	}
	if p.Asset != nil {
		return plan.PlanView{}, engine.InvalidCode("validation.devsecops.plan_in_asset", "plan",
			"questo rilascio fa parte del rilascio di un asset: si modifica da «Modifica il rilascio» dell'asset")
	}
	return p, nil
}

// planEdit sono i campi del piano già validati: la finestra è nei parametri di una query (nil = tolta).
type planEdit struct {
	version    string
	plannedFor any
	startAt    *time.Time
	endAt      *time.Time
	note       string
}

// parsePlanEdit controlla i campi della modifica; la nota non indicata resta quella del piano.
func parsePlanEdit(in PlanUpdate, p *plan.PlanView) (planEdit, error) {
	version := core.Clip(strings.TrimSpace(in.Version), 200)
	if version == "" {
		return planEdit{}, engine.Required("version", "indica la versione o il nome del rilascio")
	}
	plannedFor, err := plan.PlanDate(in.PlannedFor)
	if err != nil {
		return planEdit{}, err
	}
	winStart, winEnd, err := plan.PlanWindow(in.WindowStart, in.WindowEnd)
	if err != nil {
		return planEdit{}, err
	}
	note := p.Note
	if in.Note != nil {
		if note, err = plan.PlanNote(*in.Note); err != nil {
			return planEdit{}, err
		}
	}
	startAt, endAt := manualPlanWindow(winStart, winEnd)
	return planEdit{version: version, plannedFor: plannedFor, startAt: startAt, endAt: endAt, note: note}, nil
}

// planUpdateDiff elenca che cosa cambia rispetto al piano, per il registro.
func planUpdateDiff(p *plan.PlanView, e planEdit, number string) map[string]any {
	diff := map[string]any{}
	oldNumber := ""
	if p.Change != nil {
		oldNumber = p.Change.Number
	}
	oldDay := sqlval.Deref(p.PlannedFor)
	newDay, _ := e.plannedFor.(string)
	if e.version != p.Version {
		diff["version"] = map[string]any{"from": p.Version, "to": e.version}
	}
	if number != oldNumber {
		diff["change"] = map[string]any{"from": oldNumber, "to": number}
	}
	if newDay != oldDay {
		diff["planned_for"] = map[string]any{"from": oldDay, "to": newDay}
	}
	if e.note != p.Note {
		diff["note"] = map[string]any{"from": p.Note, "to": e.note}
	}
	oldWin, newWin := "", ""
	if p.WindowStart != nil && p.WindowEnd != nil {
		oldWin = p.WindowStart.UTC().Format(time.RFC3339) + "/" + p.WindowEnd.UTC().Format(time.RFC3339)
	}
	if e.startAt != nil {
		newWin = e.startAt.Format(time.RFC3339) + "/" + e.endAt.Format(time.RFC3339)
	}
	if newWin != oldWin {
		diff["window"] = map[string]any{"from": oldWin, "to": newWin}
	}
	return diff
}

// checkPlanDuplicate rifiuta una versione già pianificata nello stesso ambiente; il solo cambio di maiuscole non conta.
func checkPlanDuplicate(ctx context.Context, tx pgx.Tx, id, version string, p *plan.PlanView) error {
	if strings.EqualFold(version, p.Version) {
		return nil
	}
	dup, err := releasesql.New(tx).PlanDuplicateExists(ctx, releasesql.PlanDuplicateExistsParams{ID: id, Version: version})
	if err != nil {
		return err
	}
	if dup {
		return engine.InvalidParams("validation.devsecops.plan_duplicate", "version", map[string]any{"version": version, "environment": p.Environment},
			"c'è già un rilascio pianificato %s in %s", version, p.Environment)
	}
	return nil
}

// manualPlanWindow porta gli estremi letti da planWindow (due istanti UTC oppure due nil) ai parametri di una query.
func manualPlanWindow(start, end any) (*time.Time, *time.Time) {
	s, ok := start.(time.Time)
	if !ok {
		return nil, nil
	}
	e, _ := end.(time.Time)
	return &s, &e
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
	if !plan.CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	if err := plan.TargetReadable(ctx, tx, id); err != nil {
		return nil, err
	}
	reason, at, err := s.parseDeclareInput(in)
	if err != nil {
		return nil, err
	}
	p, err := s.loadPlanToDeclare(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	svc, known, err := manualService(ctx, tx, &p, in.Service)
	if err != nil {
		return nil, err
	}
	number := ""
	if p.Change != nil {
		number = p.Change.Number
	}
	out, byAdmin, err := s.manualGate(ctx, tx, actor, &p, svc, known, number)
	if err != nil {
		return nil, err
	}
	rel := contract.Release{Service: contract.Service{Name: svc}, Version: p.Version, Environment: p.Environment, ChangeNumber: number, At: at}
	if !known {
		rel.Service.Application = sqlval.Deref(p.ApplicationKey)
	}
	rc, err := s.IngestReleaseAs(ctx, tx, actor, rel, true)
	if err != nil {
		return nil, err
	}
	if rc.Changed {
		if err := releasesql.New(tx).MarkReleaseManual(ctx, releasesql.MarkReleaseManualParams{ID: rc.ID, ManualBy: sqlval.OptionalString(actor.MemberID), ManualReason: reason}); err != nil {
			return nil, err
		}
	}
	if err := s.attachManualPlan(ctx, tx, actor, id, rc.ID); err != nil {
		return nil, err
	}
	if err := releaseAuditPayload(ctx, tx, actor, "devsecops.release.manual", "release", rc.ID, ReleaseManualAudit{Plan: id, Service: svc,
		Version: p.Version, Environment: p.Environment, Change: number, At: at.UTC(), Reason: reason,
		Gate: out.Result, Decision: out.DecisionID, ByAdmin: byAdmin, Created: rc.Created}); err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, rc.ID)
}

// parseDeclareInput controlla il motivo e l'istante di uscita (vuoto = adesso, mai nel futuro).
func (s *Service) parseDeclareInput(in DeclareInput) (string, time.Time, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return "", time.Time{}, engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	if len([]rune(reason)) > 1000 {
		return "", time.Time{}, engine.TooLong("reason", 1000, "il motivo è troppo lungo (al massimo 1000 caratteri)")
	}
	now := s.NowUTC()
	at := now
	if v := strings.TrimSpace(in.At); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return "", time.Time{}, engine.DateInvalid("at", "data e ora non valide (RFC 3339): %s", v)
		}
		at = t
	}
	if at.After(now.Add(5 * time.Minute)) {
		return "", time.Time{}, engine.InvalidCode("validation.devsecops.release_manual_future", "at", "la data è nel futuro: si registra un rilascio quando è uscito")
	}
	return reason, at, nil
}

// loadPlanToDeclare blocca e legge il piano da registrare a mano: ancora pianificato, con un'applicazione e
// fuori dal rilascio di un asset.
func (s *Service) loadPlanToDeclare(ctx context.Context, tx pgx.Tx, id string) (plan.PlanView, error) {
	if err := core.Lock(ctx, tx, "dso/plan/"+id); err != nil {
		return plan.PlanView{}, err
	}
	plans, err := s.LoadPlans(ctx, tx, "p.id = $1", id)
	if err != nil {
		return plan.PlanView{}, err
	}
	if len(plans) == 0 {
		return plan.PlanView{}, engine.ErrNotFound
	}
	p := plans[0]
	if p.Status != "planned" {
		return plan.PlanView{}, engine.InvalidCode("validation.devsecops.plan_not_open", "status", "il rilascio non è più pianificato: è già arrivato dalla pipeline o è stato annullato")
	}
	if p.ApplicationID == nil {
		return plan.PlanView{}, engine.InvalidCode("validation.devsecops.manual_needs_application", "application",
			"il rilascio pianificato non dice quale applicazione esce: per registrarlo a mano serve l'applicazione")
	}
	if p.Asset != nil {
		return plan.PlanView{}, engine.InvalidCode("validation.devsecops.plan_in_asset", "plan",
			"questo rilascio fa parte del rilascio di un asset: si modifica da «Modifica il rilascio» dell'asset")
	}
	return p, nil
}

// manualGate chiede il gate dell'ambiente, la stessa domanda che farebbe la pipeline (la decisione si
// registra); se è rosso lo supera solo chi amministra, d'ufficio.
func (s *Service) manualGate(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *plan.PlanView, svc string, known bool, number string) (*gate.GateOutcome, bool, error) {
	gin := gate.GateInput{Application: *p.ApplicationID, Environment: p.Environment, Change: number, Version: p.Version}
	if known {
		gin.Service = svc
	}
	out, err := s.Decide(ctx, tx, actor, gin)
	if err != nil {
		return nil, false, err
	}
	byAdmin := false
	if out.Result == "fail" {
		if !engine.ActsAsAdmin(actor) {
			return nil, false, gateRefused(ctx, out, p.Version, p.Environment)
		}
		// Chi amministra lo supera d'ufficio: con la motivazione, nella storia dell'applicazione e nell'audit.
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "devsecops.manual_release_gate", ElementID: *p.ApplicationID,
			InPlaceOf: "il gate di rilascio", NeedReason: true,
			Extra: map[string]any{"plan": p.ID, "version": p.Version, "environment": p.Environment, "decision": out.DecisionID}}); err != nil {
			return nil, false, err
		}
		byAdmin = true
	}
	return out, byAdmin, nil
}

// attachManualPlan: l'ingest aggancia il piano (matchPlan); se il rilascio era già di un altro piano, questo si aggancia lo stesso.
func (s *Service) attachManualPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, releaseID string) error {
	status, err := releasesql.New(tx).PlanStatus(ctx, id)
	if err != nil {
		return err
	}
	if status == "planned" {
		taken, err := releasesql.New(tx).ReleasePlanTaken(ctx, &releaseID)
		if err != nil {
			return err
		}
		if !taken {
			if err := s.AttachPlan(ctx, tx, actor, id, releaseID); err != nil {
				return err
			}
		}
	}
	return nil
}

// manualService sceglie il servizio del rilascio registrato a mano: quello del piano, quello scelto fra i
// servizi dell'applicazione, l'unico che ha; senza servizi ne nasce uno con il codice dell'applicazione
// (known falso: lo crea l'ingest, come farebbe la pipeline al primo rilascio).
func manualService(ctx context.Context, tx pgx.Tx, p *plan.PlanView, chosen string) (name string, known bool, err error) {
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
	code, err := releasesql.New(tx).ApplicationCode(ctx, *p.ApplicationID)
	if err != nil {
		return "", false, err
	}
	name = strings.ToLower(strings.TrimSpace(sqlval.Deref(code)))
	if name == "" {
		name = strings.ToLower(sqlval.Deref(p.ApplicationKey))
	}
	// Un servizio con quel nome di un'altra applicazione non si prende: si distingue con la chiave.
	other, err := releasesql.New(tx).ServiceNameTaken(ctx, releasesql.ServiceNameTakenParams{Name: name, ApplicationID: *p.ApplicationID})
	if err != nil {
		return "", false, err
	}
	if other {
		name += "-" + strings.ToLower(sqlval.Deref(p.ApplicationKey))
	}
	return name, false, nil
}

// gateRefused è il rifiuto della registrazione a mano con i motivi del gate: in italiano nel dettaglio,
// nella lingua di chi legge nel parametro reasons (errors.validation.devsecops.manual_gate_failed).
func gateRefused(ctx context.Context, out *gate.GateOutcome, version, env string) error {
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
