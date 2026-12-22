package architecture

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Impact è l'impatto di una richiesta su una applicazione: il perimetro di un team.
type Impact struct {
	ID             string   `json:"id"`
	Key            string   `json:"key"`
	Title          string   `json:"title"`
	State          string   `json:"state"`
	StateCategory  string   `json:"state_category"`
	RequestID      string   `json:"request_id"`
	RequestKey     string   `json:"request_key"`
	RequestTitle   string   `json:"request_title"`
	ApplicationID  string   `json:"application_id"`
	ApplicationKey string   `json:"application_key"`
	Application    string   `json:"application"`
	Criticality    *string  `json:"criticality"`
	CriticalFunc   bool     `json:"supports_critical_function"`
	TeamID         *string  `json:"team_id"`
	Team           *string  `json:"team"`
	ChangeKind     string   `json:"change_kind"`
	TechnicalNote  string   `json:"technical_note"`
	EffortDays     *float64 `json:"estimate_effort_days"`
	CostCents      *int64   `json:"estimate_cost_cents"`
	DependsOn      []string `json:"depends_on"`
	// Priority: il posto dell'area nell'ordine di priorità della richiesta (1 = la prima); vuoto = senza ordine
	// (impacts_order.go).
	Priority *int `json:"priority"`
	// EffortNeeded: solo nella scheda dell'impatto, se la stima in giornate non si può svuotare perché il processo
	// la chiede per una fase già raggiunta (engine/clear.go).
	EffortNeeded *engine.ClearNeed `json:"estimate_needed,omitempty"`
}

// impactRow è la riga di un impatto, uguale per la lettura di uno solo e per l'elenco di una richiesta.
type impactRow = archsql.ImpactByElementRow

func impactsFromRows[R archsql.ImpactByElementRow | archsql.ImpactsOfRequestRow](rows []R) []Impact {
	out := make([]Impact, len(rows))
	for i, raw := range rows {
		r := impactRow(raw)
		out[i] = Impact{ID: r.ID, Key: r.Ref, Title: r.Title, State: r.State, StateCategory: r.StateCategory, RequestID: r.RequestID,
			RequestKey: r.RequestKey, RequestTitle: r.RequestTitle, ApplicationID: r.ApplicationID, ApplicationKey: r.ApplicationKey,
			Application: r.Application, Criticality: r.Criticality, CriticalFunc: r.CriticalFunction, TeamID: r.TeamID, Team: r.Team,
			ChangeKind: r.ChangeKind, TechnicalNote: r.TechnicalNote, EffortDays: r.EffortDays, CostCents: r.CostCents,
			DependsOn: r.DependsOn, Priority: intPtr(r.Priority)}
	}
	return out
}

// ImpactView restituisce i dati dell'impatto per il dettaglio dell'elemento (nil se non è un impatto).
func (s *Service) ImpactView(ctx context.Context, tx pgx.Tx, elementID string) (*Impact, error) {
	rows, err := archsql.New(tx).ImpactByElement(ctx, elementID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	list := impactsFromRows(rows)
	return &list[0], nil
}

// CitedAsset è un asset logico citato dalla richiesta.
type CitedAsset struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ProposedApp è un'applicazione suggerita dalla composizione degli asset citati.
type ProposedApp struct {
	ApplicationID string  `json:"application_id"`
	Key           string  `json:"key"`
	Name          string  `json:"name"`
	Via           string  `json:"via"`      // asset da cui arriva
	Relation      string  `json:"relation"` // composed_of | uses
	Team          *string `json:"team"`
}

// Analysis è la situazione dell'analisi tecnica di una richiesta.
type Analysis struct {
	Assets   []CitedAsset  `json:"assets"`
	Proposed []ProposedApp `json:"proposed"`
	Impacts  []Impact      `json:"impacts"`
	CanEdit  bool          `json:"can_edit"`
}

func (s *Service) request(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != RequestType {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// canAnalyse: chi può scrivere gli elementi o ha un ruolo di analisi sulla richiesta.
func (s *Service) canAnalyse(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	if engine.WritesOn(actor, el.UnitID, el.SharedWrite) {
		return true, nil
	}
	return engine.HasRole(ctx, tx, el.ID, actor.MemberID, analystRoles)
}

// canCite: in più il richiedente e il referente di business possono citare gli asset.
func (s *Service) canCite(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	if ok, err := s.canAnalyse(ctx, tx, actor, el); err != nil || ok {
		return ok, err
	}
	return engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{"requester", "business_owner"})
}

func (s *Service) Analysis(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Analysis, error) {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out := &Analysis{Assets: []CitedAsset{}, Proposed: []ProposedApp{}}
	if out.CanEdit, err = s.canAnalyse(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	q := archsql.New(tx)
	assets, err := q.CitedAssets(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range assets {
		out.Assets = append(out.Assets, CitedAsset{ID: a.ID, Key: a.Ref, Name: a.Title})
	}
	proposed, err := q.ProposedApplications(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, p := range proposed {
		out.Proposed = append(out.Proposed, ProposedApp{ApplicationID: p.ID, Key: p.Ref, Name: p.Title, Via: p.Via, Relation: p.Relation, Team: p.Team})
	}
	// In ordine di priorità: prima le aree che hanno un posto, poi le altre com'erano (impacts_order.go).
	impacts, err := q.ImpactsOfRequest(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out.Impacts = impactsFromRows(impacts)
	return out, nil
}

// CiteAsset collega la richiesta a un asset logico.
func (s *Service) CiteAsset(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, assetID string) error {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	if ok, err := s.canCite(ctx, tx, actor, el); err != nil || !ok {
		return firstErr(err, engine.ErrForbidden)
	}
	if err := s.eng.CheckContent(ctx, tx, actor, el); err != nil {
		return err // il perimetro della richiesta è fermo (engine/frozen_content.go)
	}
	if ok, err := isType(ctx, tx, assetID, AssetType); err != nil || !ok {
		return firstErr(err, engine.NotFound("asset_id", "asset", "asset logico inesistente"))
	}
	_, err = relate(ctx, tx, actor, RelConcerns, el.ID, assetID)
	return err
}

func (s *Service) UnciteAsset(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, assetID string) error {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	if ok, err := s.canCite(ctx, tx, actor, el); err != nil || !ok {
		return firstErr(err, engine.ErrForbidden)
	}
	if err := s.eng.CheckContent(ctx, tx, actor, el); err != nil {
		return err
	}
	return unrelate(ctx, tx, actor, []string{RelConcerns}, el.ID, assetID)
}

// ImpactInput crea o modifica un impatto.
type ImpactInput struct {
	ApplicationID string   `json:"application_id"`
	TeamID        *string  `json:"team_id"`
	ChangeKind    *string  `json:"change_kind"`
	TechnicalNote *string  `json:"technical_note"`
	EffortDays    *float64 `json:"estimate_effort_days"`
	CostCents     *int64   `json:"estimate_cost_cents"`
	DependsOn     []string `json:"depends_on"` // chiavi o id di altri impatti della stessa richiesta
	// Clear: le stime da svuotare, per nome (estimate_effort_days, estimate_cost_cents). Un numero che manca dalla
	// modifica resta com'è: per toglierlo va detto qui (engine/clear.go).
	Clear []string `json:"clear,omitempty"`
}

func (in ImpactInput) validate() error {
	if in.ChangeKind != nil {
		if _, ok := changeKinds[*in.ChangeKind]; !ok {
			return engine.InvalidValue("change_kind", "tipo di intervento non ammesso (new, change, config, decommission, none, pending, verify)")
		}
	}
	for _, name := range in.Clear {
		if name != "estimate_effort_days" && name != "estimate_cost_cents" {
			return engine.InvalidValue("clear", "si svuotano solo le stime (estimate_effort_days, estimate_cost_cents)")
		}
	}
	if (in.EffortDays != nil && slices.Contains(in.Clear, "estimate_effort_days")) || (in.CostCents != nil && slices.Contains(in.Clear, "estimate_cost_cents")) {
		return engine.InvalidValue("clear", "lo stesso dato non si scrive e si svuota insieme")
	}
	if in.EffortDays != nil && *in.EffortDays < 0 {
		return engine.InvalidCode("validation.not_negative", "estimate_effort_days", "non può essere negativa")
	}
	if in.CostCents != nil && *in.CostCents < 0 {
		return engine.InvalidCode("validation.not_negative", "estimate_cost_cents", "non può essere negativo")
	}
	return nil
}

// CreateImpact apre l'impatto della richiesta su una applicazione. Il team è quello
// owner dell'applicazione (se non indicato); il suo referente diventa "Referente del
// team" sull'impatto, chi lo crea "Analista tecnico".
func (s *Service) CreateImpact(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ImpactInput) (*Impact, error) {
	req, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canAnalyse(ctx, tx, actor, req); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	// Le aree toccate sono il perimetro della richiesta: quando il suo contenuto è fermo non se ne aggiungono
	// (engine/frozen_content.go). La stima di quelle che ci sono resta libera: serve al progetto.
	if err := s.eng.CheckContent(ctx, tx, actor, req); err != nil {
		return nil, err
	}
	return s.createImpact(ctx, tx, actor, req, in)
}

// impactWithdrawn: annullare a mano un'area toccata è toglierla dal perimetro della richiesta, e non si fa quando il
// contenuto della richiesta è fermo. I passaggi del motore e delle regole non passano da qui; chi amministra sì, d'ufficio.
func (s *Service) impactWithdrawn(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	el := ev.Element
	if ev.System || el.TypeKey != ImpactType || el.StateCategory != "cancelled" || el.ParentID == nil {
		return nil
	}
	if _, byRule := engine.RunOf(ctx); byRule {
		return nil
	}
	req, err := s.eng.Get(ctx, tx, engine.SystemReader, *el.ParentID)
	if errors.Is(err, engine.ErrNotFound) || (err == nil && req.TypeKey != RequestType) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.eng.CheckContent(ctx, tx, ev.Actor, req)
}

// impactCreated e impactAudit sono il contenuto dell'attività e della traccia di un impatto creato.
type impactCreated struct {
	Impact      string `json:"impact"`
	Application string `json:"application"`
}

type impactAudit struct {
	Request     string `json:"request"`
	Application string `json:"application"`
}

// createImpact è la creazione vera e propria, senza il controllo dei permessi: la usano
// anche le regole dei processi (azione create_impact), che agiscono per conto del motore.
func (s *Service) createImpact(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element, in ImpactInput) (*Impact, error) {
	if err := prepareNewImpactInput(&in); err != nil {
		return nil, err
	}
	app, err := s.Application(ctx, tx, in.ApplicationID)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, engine.NotFound("application_id", "application", "applicazione inesistente")
	}
	q := archsql.New(tx)
	dup, err := q.ImpactExists(ctx, archsql.ImpactExistsParams{RequestID: req.ID, ApplicationID: app.ID})
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.InvalidParams("validation.architecture.impact_exists", "application_id", map[string]any{"application": app.Name}, "la richiesta ha già un impatto su %s", app.Name)
	}
	teamID := app.TeamID
	if in.TeamID != nil {
		teamID = in.TeamID
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: RequestSpace, TypeKey: ImpactType,
		Title: app.Name + " · " + req.Title, ParentID: req.ID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	kind := "change"
	if in.ChangeKind != nil {
		kind = *in.ChangeKind
	}
	note := ""
	if in.TechnicalNote != nil {
		note = *in.TechnicalNote
	}
	// Se la richiesta ha già un ordine di priorità, la nuova area prende l'ultimo posto (impacts_order.go).
	last, err := nextPriority(ctx, tx, req.ID)
	if err != nil {
		return nil, err
	}
	if err := q.InsertImpact(ctx, archsql.InsertImpactParams{ElementID: el.ID, RequestID: req.ID, ApplicationID: app.ID,
		TeamID: optionalNonBlank(sqlval.Deref(teamID)), ChangeKind: kind, TechnicalNote: note, EffortDays: in.EffortDays, CostCents: in.CostCents,
		PriorityOrder: int32Ptr(last)}); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
		}
		return nil, err
	}
	if err := s.finishNewImpact(ctx, tx, actor, req, el, app, teamID, in.DependsOn); err != nil {
		return nil, err
	}
	return s.ImpactView(ctx, tx, el.ID)
}

// prepareNewImpactInput valida l'input e, per le aree non operative, ne azzera impegno e costo.
func prepareNewImpactInput(in *ImpactInput) error {
	if err := in.validate(); err != nil {
		return err
	}
	if in.ChangeKind != nil && !operational(*in.ChangeKind) {
		if err := decisionNote(*in.ChangeKind, in.TechnicalNote); err != nil {
			return err
		}
		if err := nonDeliveryInput(*in); err != nil {
			return err
		}
		in.EffortDays = nil
		in.CostCents = nil
	}
	return nil
}

// finishNewImpact completa la creazione: responsabili, dipendenze, avvio del processo, attività e traccia.
func (s *Service) finishNewImpact(ctx context.Context, tx pgx.Tx, actor engine.Actor, req, el *engine.Element, app *Application, teamID *string, dependsOn []string) error {
	if err := engine.SetStakeholder(ctx, tx, actor, el.ID, "technical_analyst", actor.MemberID, "", false); err != nil {
		return err
	}
	if err := setTeamLead(ctx, tx, actor, el.ID, teamID); err != nil {
		return err
	}
	if err := s.setDependencies(ctx, tx, actor, req.ID, el.ID, dependsOn); err != nil {
		return err
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, req.ID, actor.MemberID, "impact", "created", impactCreated{Impact: el.Key, Application: app.Name}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "impact.create", EntityType: ImpactType, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, impactAudit{Request: req.Key, Application: app.Key})
}

func setTeamLead(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID string, teamID *string) error {
	if teamID == nil || *teamID == "" {
		return nil
	}
	lead, err := archsql.New(tx).TeamManager(ctx, *teamID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
		}
		return err
	}
	if lead == nil {
		return nil
	}
	return engine.SetStakeholder(ctx, tx, actor, impactID, "team_lead", *lead, "", true)
}

func (s *Service) setDependencies(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, impactID string, refs []string) error {
	q := archsql.New(tx)
	for _, ref := range refs {
		depID, err := q.RequestImpactByRef(ctx, archsql.RequestImpactByRefParams{Ref: strings.TrimSpace(ref), RequestID: requestID})
		if errors.Is(err, pgx.ErrNoRows) {
			return engine.InvalidParams("validation.architecture.depends_on_unknown", "depends_on", map[string]any{"ref": ref}, "%q non è un impatto di questa richiesta", ref)
		}
		if err != nil {
			return err
		}
		if depID == impactID {
			return engine.InvalidCode("validation.architecture.depends_on_self", "depends_on", "un impatto non può dipendere da sé stesso")
		}
		cycle, err := q.DependencyWouldCycle(ctx, archsql.DependencyWouldCycleParams{DependencyID: depID, RequestID: requestID, ImpactID: impactID})
		if err != nil {
			return err
		}
		if cycle {
			return engine.InvalidParams("validation.planning.dependency_cycle", "depends_on", map[string]any{"key": ref}, "il legame con %s chiude un ciclo", ref)
		}
		if _, err := relate(ctx, tx, actor, RelDependsOn, impactID, depID); err != nil {
			return err
		}
	}
	return nil
}

// clearScheduleOfArea toglie le date a un'area che non è più operativa e ricalcola quelle della richiesta.
func clearScheduleOfArea(ctx context.Context, q *archsql.Queries, impactID, requestID string) error {
	scheduled, err := q.ElementIsScheduled(ctx, impactID)
	if err != nil || !scheduled {
		return err
	}
	if err := q.ClearElementSchedule(ctx, impactID); err != nil {
		return err
	}
	return q.RefreshRequestSchedule(ctx, requestID)
}

func operational(kind string) bool { return kind != "none" && kind != "verify" && kind != "pending" }

func decisionNote(kind string, note *string) error {
	if (kind == "none" || kind == "verify") && (note == nil || strings.TrimSpace(*note) == "") {
		return engine.InvalidValue("technical_note", "indica il motivo dell’esclusione o la verifica richiesta")
	}
	return nil
}

func nonDeliveryInput(in ImpactInput) error {
	if len(in.DependsOn) > 0 || (in.EffortDays != nil && *in.EffortDays > 0) || (in.CostCents != nil && *in.CostCents > 0) {
		return engine.InvalidValue("change_kind", "solo un intervento operativo può avere stime e dipendenze di piano")
	}
	return nil
}

// authorizeImpactUpdate verifica che l'attore possa modificare l'analisi e restituisce la richiesta.
func (s *Service) authorizeImpactUpdate(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID string) (*engine.Element, error) {
	cur, err := s.ImpactView(ctx, tx, impactID)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, engine.ErrNotFound
	}
	req, err := s.request(ctx, tx, actor, cur.RequestID)
	if err != nil {
		return nil, err
	}
	ok, err := s.canAnalyse(ctx, tx, actor, req)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Il referente del team può correggere la stima del suo perimetro.
		if ok, err = engine.HasRole(ctx, tx, impactID, actor.MemberID, []string{"team_lead", "technical_analyst"}); err != nil || !ok {
			return nil, firstErr(err, engine.ErrForbidden)
		}
	}
	return req, nil
}

// makeImpactNonOperational controlla e prepara l'input di un'area che non prevede intervento: niente stime né dipendenze.
func (s *Service) makeImpactNonOperational(ctx context.Context, tx pgx.Tx, impactID, requestID string, cur *Impact, kind string, changed bool, in *ImpactInput) error {
	if changed || in.TechnicalNote != nil {
		if err := decisionNote(kind, in.TechnicalNote); err != nil {
			return err
		}
	}
	if err := nonDeliveryInput(*in); err != nil {
		return err
	}
	if changed && operational(cur.ChangeKind) {
		linked, err := archsql.New(tx).ImpactHasDependents(ctx, archsql.ImpactHasDependentsParams{ImpactID: impactID, RequestID: requestID})
		if err != nil {
			return err
		}
		if linked {
			return engine.InvalidValue("depends_on", "rivedi prima le attività che dipendono da questo impatto")
		}
	}
	in.DependsOn = []string{}
	in.EffortDays = nil
	in.CostCents = nil
	in.Clear = []string{"estimate_effort_days", "estimate_cost_cents"}
	return nil
}

// clearableEstimates tiene le stime da togliere che esistono e che il processo consente di togliere.
// Una stima che il processo dell'impatto chiede per una fase già raggiunta si cambia, non si toglie.
func (s *Service) clearableEstimates(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID string, cur *Impact, names []string) ([]string, error) {
	clear := []string{}
	for _, name := range names {
		had, label, fact := cur.EffortDays != nil, "Stima in giornate", "person_days"
		if name == "estimate_cost_cents" {
			had, label, fact = cur.CostCents != nil, "Stima di costo", "cost"
		}
		if !had {
			continue
		}
		el, err := s.eng.Get(ctx, tx, actor, impactID)
		if err != nil {
			return nil, err
		}
		if err := s.eng.CheckClear(ctx, tx, actor, el, fact, label, fact); err != nil {
			return nil, err
		}
		clear = append(clear, name)
	}
	return clear, nil
}

// changesPlanScope dice se la modifica cambia team o dipendenze rispetto all'analisi attuale.
func (in ImpactInput) changesPlanScope(cur *Impact) bool {
	return in.TeamID != nil || (in.DependsOn != nil && !slices.Equal(in.DependsOn, cur.DependsOn))
}

// writeImpactUpdate scrive la modifica dell'analisi: riga, date, referente del team, dipendenze, versione, attività e traccia.
func (s *Service) writeImpactUpdate(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID string, req *engine.Element, cur *Impact, kind string, clear []string, in ImpactInput) error {
	q := archsql.New(tx)
	if err := q.UpdateImpact(ctx, archsql.UpdateImpactParams{ElementID: impactID, SetTeam: in.TeamID != nil,
		TeamID: optionalNonBlank(sqlval.Deref(in.TeamID)), ChangeKind: in.ChangeKind, TechnicalNote: in.TechnicalNote,
		EffortDays: in.EffortDays, CostCents: in.CostCents, Clear: clear}); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
		}
		return err
	}
	if !operational(kind) {
		if err := clearScheduleOfArea(ctx, q, impactID, req.ID); err != nil {
			return err
		}
	}
	if in.TeamID != nil {
		if err := setTeamLead(ctx, tx, actor, impactID, in.TeamID); err != nil {
			return err
		}
	}
	if in.DependsOn != nil {
		if err := q.DeleteDependsOn(ctx, impactID); err != nil {
			return err
		}
		if err := s.setDependencies(ctx, tx, actor, cur.RequestID, impactID, in.DependsOn); err != nil {
			return err
		}
	}
	if err := q.BumpElementVersion(ctx, archsql.BumpElementVersionParams{ID: impactID, MemberID: optionalNonBlank(actor.MemberID)}); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, impactID, actor.MemberID, "field", "impact", in, nil); err != nil {
		return err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "impact.update", EntityType: ImpactType, EntityID: impactID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return err
	}
	return nil
}

// UpdateImpact modifica i dati dell'analisi tecnica. Le dipendenze indicate sostituiscono le precedenti.
func (s *Service) UpdateImpact(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID string, in ImpactInput) (*Impact, error) {
	req, err := s.authorizeImpactUpdate(ctx, tx, actor, impactID)
	if err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if err := lockRequestAreas(ctx, tx, req.ID); err != nil {
		return nil, err
	}
	cur, err := s.ImpactView(ctx, tx, impactID)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, engine.ErrNotFound
	}
	kind := cur.ChangeKind
	if in.ChangeKind != nil {
		kind = *in.ChangeKind
	}
	changed := kind != cur.ChangeKind
	if changed || in.changesPlanScope(cur) {
		if err := s.eng.CheckContent(ctx, tx, actor, req); err != nil {
			return nil, err
		}
	}
	if !operational(kind) {
		if err := s.makeImpactNonOperational(ctx, tx, impactID, req.ID, cur, kind, changed, &in); err != nil {
			return nil, err
		}
	}
	clear, err := s.clearableEstimates(ctx, tx, actor, impactID, cur, in.Clear)
	if err != nil {
		return nil, err
	}
	if err := s.writeImpactUpdate(ctx, tx, actor, impactID, req, cur, kind, clear, in); err != nil {
		return nil, err
	}
	return s.ImpactView(ctx, tx, impactID)
}

// ---------------------------------------------------------------------------
// Fatti per le condizioni di processo

// requestFacts: asset citati, applicazioni e team impattati, criticità massima,
// funzione critica DORA, classificazione dei dati, impatti da stimare.
func (s *Service) requestFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	q := archsql.New(tx)
	assets, err := q.CitedAssetTitles(ctx, el.ID)
	if err != nil {
		return err
	}
	f.Set("asset", toAny(assets)...)
	sum, err := q.RequestImpactSummary(ctx, el.ID)
	if err != nil {
		return err
	}
	apps, teams, classes, crit, critical, total, toEstimate := sum.Applications, sum.Teams, sum.Classes, sum.Criticality, sum.Critical, int(sum.Total), int(sum.ToEstimate)
	f.Set("applications", toAny(apps)...)
	f.Set("team", toAny(teams)...)
	f.Set("data_classification", dataFacts(classes...)...)
	if crit != nil {
		f.Set("max_criticality", *crit, critNames[*crit])
	}
	f.Set("critical_function", critical)
	f.Set("impacts", total)
	f.Set("impacts_to_estimate", toEstimate)
	return nil
}

func (s *Service) impactFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	i, err := s.ImpactView(ctx, tx, el.ID)
	if err != nil || i == nil {
		return err
	}
	f.Set("application", i.Application, i.ApplicationKey)
	f.Set("team", i.Team)
	f.Set("tipo_intervento", i.ChangeKind, changeKinds[i.ChangeKind])
	f.Set("person_days", i.EffortDays)
	if i.CostCents != nil {
		f.Set("cost", float64(*i.CostCents)/100)
	}
	if i.Criticality != nil {
		f.Set("criticality", *i.Criticality, critNames[*i.Criticality])
	}
	f.Set("critical_function", i.CriticalFunc)
	f.Set("request", i.RequestKey)
	// Classificazione dei dati dell'applicazione: serve, per esempio, alle precompilazioni
	// dei questionari di valutazione per applicazione.
	class, err := archsql.New(tx).ApplicationDataClassification(ctx, i.ApplicationID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	f.Set("data_classification", dataFacts(sqlval.Deref(class))...)
	return nil
}

func (s *Service) appFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	a, err := s.Application(ctx, tx, el.ID)
	if err != nil || a == nil {
		return err
	}
	setAppFacts(f, a)
	return nil
}
func (s *Service) appPreview(ctx context.Context, tx pgx.Tx, ids []string, byID map[string]engine.Facts) error {
	rows, err := archsql.New(tx).ApplicationsByIDs(ctx, ids)
	if err != nil {
		return err
	}
	apps := applicationsFromRows(rows)
	for i := range apps {
		setAppFacts(byID[apps[i].ID], &apps[i])
	}
	return nil
}
func setAppFacts(f engine.Facts, a *Application) {
	f.Set("code", a.Code)
	if a.Criticality != nil {
		f.Set("criticality", *a.Criticality, critNames[*a.Criticality])
	}
	f.Set("critical_function", a.CriticalFunction)
	f.Set("data_classification", dataFacts(sqlval.Deref(a.DataClassification))...)
	f.Set("hosting", a.Hosting)
	f.Set("team", a.Team)
	f.Set("asset", toAny(a.Assets)...)
}

func toAny(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}
