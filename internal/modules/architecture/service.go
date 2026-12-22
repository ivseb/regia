package architecture

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// PermWrite è il permesso di gestire il catalogo (asset, applicazioni, team, composizione).
const PermWrite = "architecture.write"

// Ruoli sulla richiesta che possono fare l'analisi tecnica (impatti e asset citati).
var analystRoles = []string{"demand_manager", "pmo", "project_manager", "architect", "technical_analyst"}

// EventAppSLAChange: evento del motore emesso quando cambia criticità, funzione critica o team
// proprietario di un'applicazione (l'id dell'elemento).
const EventAppSLAChange = "architecture.application_sla_change"

type Service struct {
	eng *engine.Service
}

// Register collega il modulo al motore: fatti per le condizioni di processo.
func Register(eng *engine.Service) *Service {
	s := &Service{eng: eng}
	eng.Facts(RequestType, s.requestFacts)
	eng.Facts(ImpactType, s.impactFacts)
	eng.Facts(AppType, s.appFacts)
	eng.PreviewLoader(AppType, []string{"code", "criticality", "critical_function", "data_classification", "hosting", "team", "asset"}, s.appPreview)
	eng.Action(ActionCreateImpact, s.actionCreateImpact, s.checkCreateImpact)
	eng.OnTransition(s.impactWithdrawn) // un'area toccata non si annulla a mano quando la richiesta è ferma (impacts.go)
	registerImpactAction(eng)
	registerQueryFields(eng) // team:, applicazione:, asset:, richiesta: (query.go)
	describeFacts(eng)
	for _, f := range []string{"logical_asset_standard.json", "application_standard.json", "impact_standard.json"} {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			panic(err)
		}
		eng.Starter(raw)
	}
	// Architettura enterprise: fatti, descrizioni e processo delle capability (ea_facts.go).
	registerEA(s, eng)
	return s
}

var critNames = engine.CriticalityValueNames

// normCriticality accetta i valori in italiano o in inglese.
func normCriticality(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for en, it := range critNames {
		if s == en || s == it {
			return en, true
		}
	}
	return "", s == ""
}

var changeKinds = map[string]string{"new": "nuova", "change": "modifica", "config": "configurazione", "decommission": "dismissione", "none": "nessuna", "verify": "solo verifica", "pending": "da valutare"}

// ---------------------------------------------------------------------------
// Team

type Team struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	LeadID *string `json:"lead_id"`
	Lead   *string `json:"lead"`
	Apps   int     `json:"applications"`
	// Capacity: giorni a settimana, calcolati dalle ore e dall'allocazione delle persone del team.
	Capacity *float64 `json:"capacity_days_week"`
	ParentID *string  `json:"parent_id"`
}

func (s *Service) Teams(ctx context.Context, tx pgx.Tx) ([]Team, error) {
	return s.TeamsSearch(ctx, tx, "", 0, []string{})
}

// TeamsSearch: come Teams, con ricerca nel nome (q già resa letterale per ilike), massimo di righe
// (0 = tutte) e restrizione a certi identificativi.
func (s *Service) TeamsSearch(ctx context.Context, tx pgx.Tx, q string, limit int, ids []string) ([]Team, error) {
	if ids == nil {
		ids = []string{} // NULL escluderebbe ogni riga
	}
	rows, err := archsql.New(tx).TeamsSearch(ctx, archsql.TeamsSearchParams{Q: q, Ids: ids, RowLimit: int32(limit)})
	if err != nil {
		return nil, err
	}
	teams := make([]Team, len(rows))
	for i, r := range rows {
		teams[i] = Team{ID: r.ID, Name: r.Name, LeadID: r.LeadID, Lead: r.Lead, Apps: int(r.Applications), Capacity: r.CapacityDaysWeek, ParentID: r.ParentID}
	}
	return teams, nil
}

// TeamInput: ParentID è l'unità dell'organigramma sotto cui sta il team (assente = invariata,
// vuota = nessuna).
type TeamInput struct {
	Name     string  `json:"name"`
	LeadID   string  `json:"lead_id"`
	ParentID *string `json:"parent_id"`
}

// checkTeamParent verifica che l'unità padre esista e non sia a sua volta un team.
func checkTeamParent(ctx context.Context, tx pgx.Tx, parentID string) error {
	kind, err := archsql.New(tx).OrgUnitKind(ctx, parentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.NotFound("parent_id", "unit", "unità inesistente")
	}
	if err != nil {
		return err
	}
	if kind == "team" {
		return engine.InvalidValue("parent_id", "un team non può stare sotto un altro team")
	}
	return nil
}

// Anche un token limitato a tenant.admin conserva l'amministrazione dei team.
func CanManageTeams(actor engine.Actor) bool {
	return actor.Has(PermWrite) || actor.Has("tenant.admin")
}

func (s *Service) CreateTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, in TeamInput) (string, error) {
	if !CanManageTeams(actor) {
		return "", engine.ErrForbidden
	}
	return createTeam(ctx, tx, actor, in)
}

func createTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, in TeamInput) (string, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		return "", engine.TooLong("name", 120, "nome del team obbligatorio (massimo 120 caratteri)")
	}
	q := archsql.New(tx)
	exists, err := q.TeamNameTaken(ctx, name)
	if err != nil {
		return "", err
	}
	if exists {
		return "", engine.Duplicate("name", "esiste già un team %q", name)
	}
	var parent *string
	if in.ParentID != nil && strings.TrimSpace(*in.ParentID) != "" {
		if err := checkTeamParent(ctx, tx, strings.TrimSpace(*in.ParentID)); err != nil {
			return "", err
		}
		p := strings.TrimSpace(*in.ParentID)
		parent = &p
	}
	id := db.NewID()
	if err := q.InsertTeam(ctx, archsql.InsertTeamParams{ID: id, Name: name, LeadID: optionalNonBlank(in.LeadID), ParentID: parent}); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return "", engine.InvalidCode("validation.member_not_found", "lead_id", "membro inesistente")
		}
		return "", err
	}
	return id, audit.AppendPayload(ctx, tx, audit.Event{Action: "team.create", EntityType: "team", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Name string `json:"name"`
	}{name})
}

func (s *Service) UpdateTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in TeamInput) error {
	if !CanManageTeams(actor) {
		return engine.ErrForbidden
	}
	setParent, parent := false, (*string)(nil)
	if in.ParentID != nil {
		setParent = true
		if v := strings.TrimSpace(*in.ParentID); v != "" {
			if err := checkTeamParent(ctx, tx, v); err != nil {
				return err
			}
			parent = &v
		}
	}
	updated, err := archsql.New(tx).UpdateTeam(ctx, archsql.UpdateTeamParams{ID: id, Name: in.Name, LeadID: optionalNonBlank(in.LeadID),
		SetParent: setParent, ParentID: parent})
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return engine.InvalidCode("validation.member_not_found", "lead_id", "membro inesistente")
		}
		if strings.Contains(err.Error(), "org_units_team_name_uq") {
			return engine.Duplicate("name", "esiste già un team con questo nome")
		}
		return err
	}
	if updated == 0 {
		return engine.ErrNotFound
	}
	return audit.Append(ctx, tx, audit.Event{Action: "team.update", EntityType: "team", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

func teamByName(ctx context.Context, tx pgx.Tx, name string) (string, error) {
	team, err := archsql.New(tx).ActiveTeamByName(ctx, strings.TrimSpace(name))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return team.ID, err
}

// ---------------------------------------------------------------------------
// Applicazioni

type Application struct {
	ID                 string  `json:"id"`
	Key                string  `json:"key"`
	Name               string  `json:"name"`
	Description        string  `json:"description"`
	State              string  `json:"state"`
	StateCategory      string  `json:"state_category"`
	Code               *string `json:"code"`
	Criticality        *string `json:"criticality"`
	CriticalFunction   bool    `json:"supports_critical_function"`
	DataClassification *string `json:"data_classification"`
	// DataKinds: i tipi di dati (datakinds.go); DataGuided è falso per un testo libero di prima,
	// letto per parole chiave e da rivedere nella scheda.
	DataKinds  []string `json:"data_kinds"`
	DataGuided bool     `json:"data_guided"`
	Hosting    *string  `json:"hosting"`
	RTOMinutes *int     `json:"rto_minutes"`
	RPOMinutes *int     `json:"rpo_minutes"`
	TeamID     *string  `json:"team_id"`
	Team       *string  `json:"team"`
	Assets     []string `json:"assets"`
	// Origin: internal (sviluppata da noi) o third_party (software di terze parti, per esempio quello
	// dichiarato da un inventario dei servizi).
	Origin string `json:"origin"`
	// JoinedInto: riunita in un'altra applicazione (devsecops, JoinProduct); vuota se no o se chi legge non la vede.
	JoinedInto      *string `json:"joined_into"`
	JoinedIntoTitle *string `json:"joined_into_title"`
}

// applicationRow è la riga di un'applicazione, uguale per l'elenco e per la lettura di una sola.
type applicationRow = archsql.ApplicationsPageRow

func applicationsFromRows[R archsql.ApplicationsPageRow | archsql.ApplicationByIDRow | archsql.ApplicationsByIDsRow](rows []R) []Application {
	out := make([]Application, len(rows))
	for i, raw := range rows {
		r := applicationRow(raw)
		a := Application{ID: r.ID, Key: r.Ref, Name: r.Title, Description: r.BodyText, State: r.State, StateCategory: r.StateCategory,
			Code: r.Code, Criticality: r.Criticality, CriticalFunction: r.SupportsCriticalFunction, DataClassification: r.DataClassification,
			Hosting: r.Hosting, RTOMinutes: r.RtoMinutes, RPOMinutes: intPtr(r.RpoMinutes), TeamID: r.OwnerTeamID, Team: r.Team,
			Assets: r.Assets, Origin: r.Origin, JoinedInto: r.JoinedInto, JoinedIntoTitle: r.JoinedIntoTitle}
		a.DataKinds, a.DataGuided = ParseDataKinds(sqlval.Deref(a.DataClassification))
		out[i] = a
	}
	return out
}

// Applications elenca il catalogo; q filtra per nome o codice.
func (s *Service) Applications(ctx context.Context, tx pgx.Tx, q string) ([]Application, error) {
	return s.ApplicationsSearch(ctx, tx, q, 500, []string{})
}

// ApplicationsSearch: come Applications, con massimo di righe (0 = tutte) e restrizione a certi
// identificativi (per leggere i nomi delle voci già scelte in un selettore).
func (s *Service) ApplicationsSearch(ctx context.Context, tx pgx.Tx, q string, limit int, ids []string) ([]Application, error) {
	return s.ApplicationsPage(ctx, tx, q, limit, ids, 0)
}

func (s *Service) ApplicationsPage(ctx context.Context, tx pgx.Tx, q string, limit int, ids []string, offset int) ([]Application, error) {
	if ids == nil {
		ids = []string{} // NULL escluderebbe ogni riga
	}
	rows, err := archsql.New(tx).ApplicationsPage(ctx, archsql.ApplicationsPageParams{Q: strings.TrimSpace(q), Ids: ids,
		RowLimit: int32(limit), RowOffset: int64(max(0, offset))})
	if err != nil {
		return nil, err
	}
	return applicationsFromRows(rows), nil
}

func (s *Service) Application(ctx context.Context, tx pgx.Tx, id string) (*Application, error) {
	rows, err := archsql.New(tx).ApplicationByID(ctx, id)
	if err != nil {
		return nil, err
	}
	list := applicationsFromRows(rows)
	if len(list) == 0 {
		return nil, nil
	}
	return &list[0], nil
}

type ApplicationInput struct {
	Name               *string `json:"name"`
	Description        *string `json:"description"`
	Code               *string `json:"code"`
	Criticality        *string `json:"criticality"`
	CriticalFunction   *bool   `json:"supports_critical_function"`
	DataClassification *string `json:"data_classification"`
	Hosting            *string `json:"hosting"`
	RTOMinutes         *int    `json:"rto_minutes"`
	RPOMinutes         *int    `json:"rpo_minutes"`
	TeamID             *string `json:"team_id"`
	// Origin: internal o third_party (vuoto = non cambia; una nuova applicazione è internal).
	Origin *string `json:"origin"`
	// Clear: campi da svuotare (rto_minutes, rpo_minutes, hosting, data_classification, criticality).
	// I testi si svuotano anche con la stringa vuota; i minuti solo così.
	Clear []string `json:"clear,omitempty"`
}

var clearable = []string{"rto_minutes", "rpo_minutes", "hosting", "data_classification", "criticality"}

func (in *ApplicationInput) clears(field string) bool { return slices.Contains(in.Clear, field) }

// continuityOnly: la modifica tocca solo RTO, RPO e funzione critica, i dati che il responsabile
// della continuità può scrivere anche senza architecture.write.
func (in *ApplicationInput) continuityOnly() bool {
	if in.Name != nil || in.Description != nil || in.Code != nil || in.Criticality != nil || in.DataClassification != nil || in.Hosting != nil || in.TeamID != nil || in.Origin != nil {
		return false
	}
	for _, c := range in.Clear {
		if c != "rto_minutes" && c != "rpo_minutes" {
			return false
		}
	}
	return true
}

func (in *ApplicationInput) validate() error {
	for _, c := range in.Clear {
		if !slices.Contains(clearable, c) {
			return engine.InvalidValue("clear", "campo %q non svuotabile", c)
		}
	}
	if in.DataClassification != nil {
		d, err := NormDataKinds(*in.DataClassification)
		if err != nil {
			return err
		}
		in.DataClassification = &d
	}
	if in.Hosting != nil {
		h := strings.TrimSpace(*in.Hosting)
		if len(h) > 60 {
			return engine.TooLong("hosting", 60, "hosting troppo lungo (massimo 60 caratteri)")
		}
		in.Hosting = &h
	}
	if in.Criticality != nil {
		c, ok := normCriticality(*in.Criticality)
		if !ok {
			return engine.InvalidValue("criticality", "valore non ammesso (bassa, media, alta, critica)")
		}
		in.Criticality = &c
	}
	if in.Code != nil {
		c := strings.TrimSpace(*in.Code)
		if len(c) > 60 {
			return engine.TooLong("code", 60, "codice troppo lungo (massimo 60 caratteri)")
		}
		in.Code = &c
	}
	if in.Origin != nil {
		o, ok := NormOrigin(*in.Origin)
		if !ok {
			return engine.InvalidValue("origin", "origine non ammessa (internal, third_party)")
		}
		in.Origin = &o
	}
	for name, v := range map[string]*int{"rto_minutes": in.RTOMinutes, "rpo_minutes": in.RPOMinutes} {
		if v != nil && *v < 0 {
			return engine.InvalidCode("validation.not_negative", name, "non può essere negativo")
		}
	}
	return nil
}

// NormOrigin accetta l'origine dell'applicazione in inglese o in italiano (per l'importazione).
func NormOrigin(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "internal", "interna", "interno", "sviluppata da noi", "sviluppata in casa":
		return "internal", true
	case "third_party", "terze parti", "di terze parti", "terza parte", "esterna", "esterno":
		return "third_party", true
	}
	return "", false
}

func (s *Service) CreateApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ApplicationInput) (*Application, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	id, err := CreateApplicationElement(ctx, tx, s.eng, actor, in)
	if err != nil {
		return nil, err
	}
	return s.Application(ctx, tx, id)
}

// CreateApplicationElement crea un'applicazione del catalogo senza controllare il permesso: lo
// stesso percorso di CreateApplication (spazio, tipo, chiave, processo), per chi ha già deciso
// che può farlo (l'inventario dei servizi, che il token della pipeline non scavalca). Restituisce
// l'id dell'elemento.
func CreateApplicationElement(ctx context.Context, tx pgx.Tx, eng *engine.Service, actor engine.Actor, in ApplicationInput) (string, error) {
	if in.Name == nil {
		return "", engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	if err := in.validate(); err != nil {
		return "", err
	}
	desc := ""
	if in.Description != nil {
		desc = *in.Description
	}
	el, err := eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: AppType, Title: *in.Name, BodyText: desc, DeferStart: true})
	if err != nil {
		return "", err
	}
	if err := archsql.New(tx).InsertApplication(ctx, el.ID); err != nil {
		return "", err
	}
	if err := writeApp(ctx, tx, el.ID, in); err != nil {
		return "", err
	}
	if _, err := eng.StartProcess(ctx, tx, actor, el); err != nil {
		return "", err
	}
	return el.ID, nil
}

func writeApp(ctx context.Context, tx pgx.Tx, id string, in ApplicationInput) error {
	// Testo vuoto = svuota; nil = lascia com'è. Per i minuti si svuota con Clear.
	text := func(p *string, field string) (*string, bool) {
		if in.clears(field) {
			return nil, true
		}
		if p == nil {
			return nil, false
		}
		return optionalNonBlank(*p), true
	}
	code, setCode := text(in.Code, "code")
	crit, setCrit := text(in.Criticality, "criticality")
	data, setData := text(in.DataClassification, "data_classification")
	host, setHost := text(in.Hosting, "hosting")
	rto, err := checkedInt32Ptr(in.RTOMinutes)
	if err != nil {
		return err
	}
	rpo, err := checkedInt32Ptr(in.RPOMinutes)
	if err != nil {
		return err
	}
	err = archsql.New(tx).WriteApplication(ctx, archsql.WriteApplicationParams{ElementID: id,
		SetCode: setCode, Code: code, SetCriticality: setCrit, Criticality: crit, CriticalFunction: in.CriticalFunction,
		SetData: setData, DataClassification: data, SetHosting: setHost, Hosting: host,
		ClearRto: in.clears("rto_minutes"), RtoMinutes: rto, ClearRpo: in.clears("rpo_minutes"), RpoMinutes: rpo,
		SetTeam: in.TeamID != nil, TeamID: optionalNonBlank(sqlval.Deref(in.TeamID)), Origin: in.Origin})
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "ext_application_code_uq"):
			return engine.Duplicate("code", "codice già usato da un'altra applicazione")
		case strings.Contains(err.Error(), "foreign key"):
			return engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
		}
	}
	return err
}

// UpdateApplication modifica l'applicazione (architecture.write). RTO, RPO e funzione critica li
// modifica anche chi ha continuity.write.
func (s *Service) UpdateApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ApplicationInput) (*Application, error) {
	if !actor.Has(PermWrite) && !(actor.Has(rbac.ContinuityWrite) && in.continuityOnly()) {
		return nil, engine.ErrForbidden
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	app, err := s.Application(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, engine.ErrNotFound
	}
	if in.Name != nil || in.Description != nil {
		if err := s.updateApplicationTitle(ctx, tx, actor, id, in); err != nil {
			return nil, err
		}
	}
	// I dati che le valutazioni leggono dal dossier (criticità, classificazione dei dati, hosting,
	// funzione critica): se cambiano, le valutazioni concluse che li usavano si segnano «da rivedere».
	watch := in.touchesDossierFacts()
	var beforeFacts engine.Facts
	var appEl *engine.Element
	if watch {
		if appEl, err = s.eng.Get(ctx, tx, engine.SystemReader, id); err != nil {
			return nil, err
		}
		if beforeFacts, err = s.eng.ElementFacts(ctx, tx, appEl); err != nil {
			return nil, err
		}
	}
	if err := writeApp(ctx, tx, id, in); err != nil {
		return nil, err
	}
	if watch {
		if err := s.notifyApplicationChanged(ctx, tx, actor, id, appEl, beforeFacts); err != nil {
			return nil, err
		}
	}
	// Criticità, funzione critica e team decidono le scadenze delle vulnerabilità: chi se ne
	// occupa (DevSecOps) le ricalcola subito, nella stessa transazione.
	if in.touchesSLA() {
		if err := s.eng.Emit(ctx, tx, EventAppSLAChange, id); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "field", "application", in, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "application.update", EntityType: AppType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return s.Application(ctx, tx, id)
}

// touchesDossierFacts dice se la modifica tocca dati che le valutazioni leggono dal dossier.
func (in ApplicationInput) touchesDossierFacts() bool {
	return in.Criticality != nil || in.clears("criticality") || in.CriticalFunction != nil ||
		in.DataClassification != nil || in.clears("data_classification") || in.Hosting != nil || in.clears("hosting")
}

// touchesSLA dice se la modifica tocca dati che decidono le scadenze delle vulnerabilità.
func (in ApplicationInput) touchesSLA() bool {
	return in.Criticality != nil || in.CriticalFunction != nil || in.TeamID != nil || in.clears("criticality")
}

// updateApplicationTitle aggiorna titolo e descrizione dell'elemento nel nucleo, con il controllo di versione.
func (s *Service) updateApplicationTitle(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ApplicationInput) error {
	el, err := s.eng.Get(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	_, err = s.eng.Update(ctx, tx, actor, id, engine.UpdateInput{Version: el.Version, Title: in.Name, BodyText: in.Description})
	return err
}

// notifyApplicationChanged confronta i dati prima e dopo la scrittura e avvisa il nucleo di quelli cambiati.
func (s *Service) notifyApplicationChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, appEl *engine.Element, beforeFacts engine.Facts) error {
	afterFacts, err := s.eng.ElementFacts(ctx, tx, appEl)
	if err != nil {
		return err
	}
	var changed []string
	for _, k := range []string{"criticality", "data_classification", "hosting", "critical_function"} {
		if fmt.Sprint(beforeFacts[k]) != fmt.Sprint(afterFacts[k]) {
			changed = append(changed, k)
		}
	}
	return s.eng.ApplicationChanged(ctx, tx, engine.ApplicationChangedEvent{ApplicationID: id, ApplicationKey: appEl.Key,
		Before: beforeFacts, After: afterFacts, Changed: changed, Actor: actor})
}

// ---------------------------------------------------------------------------
// Asset logici e composizione

type Component struct {
	ApplicationID string  `json:"application_id"`
	Key           string  `json:"key"`
	Code          *string `json:"code"` // codice di catalogo (APP-MOB): in evidenza nelle viste
	Name          string  `json:"name"`
	Relation      string  `json:"relation"` // composed_of | uses
	Team          *string `json:"team"`
	Criticality   *string `json:"criticality"`
}

type Asset struct {
	ID          string      `json:"id"`
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Kind        string      `json:"kind"`
	State       string      `json:"state"`
	OwnerUnitID *string     `json:"owner_unit_id"`
	OwnerUnit   *string     `json:"owner_unit"`
	Components  []Component `json:"components"`
}

func (s *Service) Assets(ctx context.Context, tx pgx.Tx) ([]Asset, error) {
	q := archsql.New(tx)
	rows, err := q.ListAssets(ctx)
	if err != nil || len(rows) == 0 {
		return []Asset{}, err
	}
	list := make([]Asset, len(rows))
	idx := map[string]int{}
	ids := make([]string, len(rows))
	for i, r := range rows {
		list[i] = Asset{ID: r.ID, Key: r.Ref, Name: r.Title, Description: r.BodyText, Kind: r.Kind, State: r.State,
			OwnerUnitID: r.OwnerUnitID, OwnerUnit: r.OwnerUnit, Components: []Component{}}
		idx[r.ID], ids[i] = i, r.ID
	}
	comps, err := q.AssetComponents(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range comps {
		a := &list[idx[c.AssetID]]
		a.Components = append(a.Components, Component{ApplicationID: c.ID, Key: c.Ref, Code: c.Code, Name: c.Title, Relation: c.Relation,
			Team: c.Team, Criticality: c.Criticality})
	}
	return list, nil
}

type AssetInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	OwnerUnitID string `json:"owner_unit_id"`
}

var assetKinds = map[string]bool{"product": true, "service": true, "channel": true, "capability": true, "other": true}

func (s *Service) CreateAsset(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AssetInput) (string, error) {
	if !actor.Has(PermWrite) {
		return "", engine.ErrForbidden
	}
	return s.createAsset(ctx, tx, actor, in)
}

func (s *Service) createAsset(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AssetInput) (string, error) {
	if in.Kind == "" {
		in.Kind = "product"
	}
	if !assetKinds[in.Kind] {
		return "", engine.InvalidValue("kind", "tipo non ammesso (product, service, channel, capability, other)")
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: AssetType, Title: in.Name, BodyText: in.Description, DeferStart: true})
	if err != nil {
		return "", err
	}
	if err := archsql.New(tx).InsertLogicalAsset(ctx, archsql.InsertLogicalAssetParams{ElementID: el.ID, Kind: in.Kind,
		OwnerUnitID: optionalNonBlank(in.OwnerUnitID)}); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return "", engine.InvalidCode("validation.org_unit_not_found", "owner_unit_id", "unità organizzativa inesistente")
		}
		return "", err
	}
	_, err = s.eng.StartProcess(ctx, tx, actor, el)
	return el.ID, err
}

func assetByName(ctx context.Context, tx pgx.Tx, name string) (string, error) {
	id, err := archsql.New(tx).LogicalAssetByName(ctx, strings.TrimSpace(name))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// relate crea una relazione (idempotente) e la registra nella storia di entrambi gli elementi.
func relate(ctx context.Context, tx pgx.Tx, actor engine.Actor, relKey, sourceID, targetID string) (bool, error) {
	created, err := archsql.New(tx).InsertRelationByKey(ctx, archsql.InsertRelationByKeyParams{ID: db.NewID(), Key: relKey, SourceID: sourceID,
		TargetID: targetID, MemberID: optionalNonBlank(actor.MemberID)})
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return false, engine.ErrNotFound
		}
		return false, err
	}
	if created == 0 {
		return false, nil
	}
	if err := engine.AddActivity(ctx, tx, sourceID, actor.MemberID, "relation", relKey, struct {
		Target string `json:"target"`
	}{targetID}, nil); err != nil {
		return false, err
	}
	return true, engine.AddActivity(ctx, tx, targetID, actor.MemberID, "relation", relKey+".inverse", struct {
		Source string `json:"source"`
	}{sourceID}, nil)
}

func unrelate(ctx context.Context, tx pgx.Tx, actor engine.Actor, relKeys []string, sourceID, targetID string) error {
	deleted, err := archsql.New(tx).DeleteRelationsByKeys(ctx, archsql.DeleteRelationsByKeysParams{Keys: relKeys, SourceID: sourceID, TargetID: targetID})
	if err != nil {
		return err
	}
	if deleted == 0 {
		return engine.ErrNotFound
	}
	return engine.AddActivity(ctx, tx, sourceID, actor.MemberID, "relation", "removed", nil, struct {
		Target string `json:"target"`
	}{targetID})
}

func isType(ctx context.Context, tx pgx.Tx, id, typeKey string) (bool, error) {
	return archsql.New(tx).ElementHasType(ctx, archsql.ElementHasTypeParams{ID: id, TypeKey: typeKey})
}

// AddComponent collega un'applicazione a un asset logico (composto da / usa).
func (s *Service) AddComponent(ctx context.Context, tx pgx.Tx, actor engine.Actor, assetID, appID, rel string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	if rel == "" {
		rel = RelComposedOf
	}
	if rel != RelComposedOf && rel != RelUses {
		return engine.InvalidValue("relation", "relazione non ammessa (composed_of, uses)")
	}
	if ok, err := isType(ctx, tx, assetID, AssetType); err != nil || !ok {
		return firstErr(err, engine.ErrNotFound)
	}
	if ok, err := isType(ctx, tx, appID, AppType); err != nil || !ok {
		return firstErr(err, engine.NotFound("application_id", "application", "applicazione inesistente"))
	}
	// Una sola relazione tra asset e applicazione: si sostituisce l'altra.
	_ = archsql.New(tx).DeleteOtherCompositions(ctx, archsql.DeleteOtherCompositionsParams{KeepKey: rel, SourceID: assetID, TargetID: appID})
	_, err := relate(ctx, tx, actor, rel, assetID, appID)
	return err
}

func (s *Service) RemoveComponent(ctx context.Context, tx pgx.Tx, actor engine.Actor, assetID, appID string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	return unrelate(ctx, tx, actor, []string{RelComposedOf, RelUses}, assetID, appID)
}

func firstErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}

// describeFacts dà nomi e valori suggeriti ai fatti del modulo, per l'editor dei processi.
func describeFacts(eng *engine.Service) {
	crit := []string{"low", "medium", "high", "critical"}
	eng.DescribeFacts(RequestType,
		engine.FactInfo{Key: "asset", Name: "Asset citati", Kind: "text"},
		engine.FactInfo{Key: "applications", Name: "Applicazioni impattate", Kind: "text"},
		engine.FactInfo{Key: "team", Name: "Team coinvolti", Kind: "text"},
		engine.FactInfo{Key: "data_classification", Name: "Classificazione dei dati", Kind: "text", Values: DataKinds, ValueNames: dataKindValueNames},
		engine.FactInfo{Key: "max_criticality", Name: "Criticità massima delle applicazioni", Kind: "text", Values: crit, ValueNames: critNames},
		engine.FactInfo{Key: "critical_function", Name: "Tocca una funzione critica (DORA)", Kind: "bool"},
		engine.FactInfo{Key: "impacts", Name: "Impatti sulle applicazioni", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "impacts_to_estimate", Name: "Impatti ancora da stimare", Kind: "number", Example: "0"},
	)
	eng.DescribeFacts(ImpactType,
		engine.FactInfo{Key: "application", Name: "Applicazione", Kind: "text"},
		engine.FactInfo{Key: "team", Name: "Team", Kind: "text"},
		engine.FactInfo{Key: "tipo_intervento", Name: "Tipo di intervento", Kind: "text",
			Values: []string{"new", "change", "config", "decommission", "none", "verify", "pending"}, ValueNames: changeKinds},
		engine.FactInfo{Key: "person_days", Name: "Giornate stimate", Kind: "number"},
		engine.FactInfo{Key: "cost", Name: "Costo (euro)", Kind: "number"},
		engine.FactInfo{Key: "criticality", Name: "Criticità dell'applicazione", Kind: "text", Values: crit, ValueNames: critNames},
		engine.FactInfo{Key: "critical_function", Name: "Funzione critica (DORA)", Kind: "bool"},
		engine.FactInfo{Key: "request", Name: "Richiesta", Kind: "text"},
	)
	eng.DescribeFacts(AppType,
		engine.FactInfo{Key: "code", Name: "Codice", Kind: "text"},
		engine.FactInfo{Key: "criticality", Name: "Criticità", Kind: "text", Values: crit, ValueNames: critNames},
		engine.FactInfo{Key: "critical_function", Name: "Funzione critica (DORA)", Kind: "bool"},
		engine.FactInfo{Key: "data_classification", Name: "Classificazione dei dati", Kind: "text", Values: DataKinds, ValueNames: dataKindValueNames},
		engine.FactInfo{Key: "hosting", Name: "Hosting", Kind: "text"},
		engine.FactInfo{Key: "team", Name: "Team", Kind: "text"},
		engine.FactInfo{Key: "asset", Name: "Asset", Kind: "text"},
	)
}

// SetAssetKind cambia il tipo (prodotto, servizio, canale...) di un asset logico. Stesso permesso della creazione.
func (s *Service) SetAssetKind(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, kind string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	if !assetKinds[kind] {
		return engine.InvalidValue("kind", "tipo non ammesso (product, service, channel, capability, other)")
	}
	q := archsql.New(tx)
	old, err := q.LogicalAssetKind(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if old == kind {
		return nil
	}
	if err := q.SetLogicalAssetKind(ctx, archsql.SetLogicalAssetKindParams{ElementID: id, Kind: kind}); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "field", "kind", kind, old); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "architecture.asset.kind", EntityType: AssetType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		From string `json:"from"`
		To   string `json:"to"`
	}{old, kind})
}
