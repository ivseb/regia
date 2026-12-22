package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// La configurazione delle valutazioni (team, tipi, modelli) la gestisce l'amministratore
// di processo: fa parte dell'SDLC configurabile. Leggerla basta element.read.

// requireAdmin: configura tutte le valutazioni (team, importazioni, nuovi modelli). Lo fa chi
// ha process.admin o è responsabile dell'area delle valutazioni (engine.CanConfigure).
func requireAdmin(ctx context.Context, tx pgx.Tx, a engine.Actor) error {
	return engine.RequireConfigure(ctx, tx, a, engine.AreaReviews, "", "")
}

// requireType: modifica il tipo di valutazione indicato. Lo fa anche il responsabile del team
// a cui il tipo appartiene, senza process.admin.
func requireType(ctx context.Context, tx pgx.Tx, a engine.Actor, typeKey string) error {
	return engine.RequireConfigure(ctx, tx, a, engine.AreaReviews, engine.KindReviewType, typeKey)
}

// requireTemplate: modifica o pubblica il modello di questionario con quella chiave. Il
// responsabile del team lo fa per i modelli usati solo dai suoi tipi; un modello nuovo (senza
// tipi) lo crea solo chi configura tutta l'area.
func requireTemplate(ctx context.Context, tx pgx.Tx, a engine.Actor, key string) error {
	return engine.RequireConfigure(ctx, tx, a, engine.AreaReviews, engine.KindReviewTemplate, key)
}

// requireRead: team, tipi e modelli di valutazione sono configurazione, non lavoro di un'unità; li legge
// anche chi legge gli elementi solo di alcune unità (le valutazioni stanno nelle sue richieste).
func requireRead(a engine.Actor) error {
	if !a.HasSomewhere(rbac.ElementRead) {
		return engine.ErrForbidden
	}
	return nil
}

func auditCfg(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entity, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// cfgKey e cfgKeyVersion sono il contenuto del registro per le modifiche alla configurazione.
type cfgKey struct {
	Key string `json:"key"`
}

type cfgKeyVersion struct {
	Key     string `json:"key"`
	Version int    `json:"version"`
}

// ---------------------------------------------------------------------------
// Team valutatori: unità dell'albero

// Team è un'unità dell'albero che valuta: il responsabile è quello dell'unità, chi valuta sono
// i suoi membri. Si gestiscono in Organizzazione, non qui.
type Team struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Name     string  `json:"name"`
	Members  int     `json:"members"`
	LeadID   *string `json:"lead_id"`
	Lead     *string `json:"lead"`
	Archived bool    `json:"archived"`
}

// Teams elenca le unità che valutano: quelle di un tipo di valutazione o di un requisito.
func (s *Service) Teams(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Team, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := reviewsql.New(tx).ListTeams(ctx)
	if err != nil {
		return nil, err
	}
	return convertRows(rows, func(r reviewsql.ListTeamsRow) Team { return teamOfRow(reviewsql.TeamByRefRow(r)) }), nil
}

// teamOfRow porta il numero dei membri, che il database dà a 32 bit, al tipo dell'interfaccia.
func teamOfRow(r reviewsql.TeamByRefRow) Team {
	return Team{ID: r.ID, Key: r.Key, Name: r.Name, Members: int(r.Members), LeadID: r.LeadID, Lead: r.Lead, Archived: r.Archived}
}

// teamOf cerca un'unità per id, codice o nome.
func teamOf(ctx context.Context, tx pgx.Tx, ref string) (*Team, error) {
	row, err := reviewsql.New(tx).TeamByRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t := teamOfRow(row)
	return &t, nil
}

func dbErr(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "review_types_key_uq"):
		return engine.Duplicate("key", "chiave già usata")
	case strings.Contains(msg, "foreign key"):
		return engine.NotFound("", "", "riferimento inesistente (unità o membro)")
	}
	return err
}

// requireTeamOrArea: chi configura tutta l'area, oppure il responsabile dell'unità indicata (id,
// codice o nome): così il responsabile crea e sposta tipi solo sulla propria unità.
func requireTeamOrArea(ctx context.Context, tx pgx.Tx, actor engine.Actor, unitID, team *string) error {
	c, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return err
	}
	if c.Can(engine.AreaReviews, "", "") {
		return nil
	}
	var ref string
	switch {
	case unitID != nil:
		ref = *unitID
	case team != nil:
		ref = *team
	default:
		return engine.ErrForbidden
	}
	t, err := teamOf(ctx, tx, ref)
	if errors.Is(err, engine.ErrNotFound) {
		return engine.ErrForbidden
	}
	if err != nil {
		return err
	}
	if !c.OwnsTeam(t.ID) {
		return engine.ErrForbidden
	}
	return nil
}

// ---------------------------------------------------------------------------
// Tipi di valutazione

// Outcome è un esito ammesso. Polarity: positive (favorevole, senza prescrizioni),
// conditional (servono prescrizioni accettate), negative (non favorevole: blocca il gate).
type Outcome struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Polarity string `json:"polarity"`
}

// DefaultOutcomes sono gli esiti di default.
var DefaultOutcomes = []Outcome{
	{"favorable", "Favorevole", "positive"},
	{"favorable_with_directives", "Favorevole con prescrizioni", "conditional"},
	{"unfavorable", "Non favorevole", "negative"},
}

// ReviewType è un tipo di valutazione.
type ReviewType struct {
	ID          string    `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	UnitID      string    `json:"unit_id"`
	UnitKey     string    `json:"unit_key"` // codice dell'unità, o il suo id se non ne ha
	Unit        string    `json:"unit"`
	UnitLead    *string   `json:"unit_lead"`
	UnitMembers int       `json:"unit_members"`
	Scope       string    `json:"scope"` // request | impact | project | work_package
	TemplateKey string    `json:"template_key"`
	Template    *string   `json:"template"`         // nome della versione corrente
	TemplateVer *int      `json:"template_version"` // numero della versione corrente
	Mandatory   bool      `json:"mandatory"`
	Outcomes    []Outcome `json:"outcomes"`
	Deciders    string    `json:"deciders"` // team | lead
	OwnerRoles  []string  `json:"owner_roles"`
	// SLA e sollecito in giorni lavorativi; EscalationDays nil = nessuna escalation.
	SLADays        int  `json:"sla_days"`
	ReminderDays   int  `json:"reminder_days"`
	EscalationDays *int `json:"escalation_days"`
	// OutputFields: cosa scrive la valutazione sull'elemento quando si conclude (exits.go).
	OutputFields []OutputField `json:"output_fields"`
	Archived     bool          `json:"archived"`
	LeadID       *string       `json:"-"`
	TemplateIDCu *string       `json:"-"`
	// CanEdit: l'attore può modificare questo tipo (process.admin, responsabile dell'area o del team).
	CanEdit bool `json:"can_edit"`
}

// intOf porta a int i numeri a 32 bit del database, lasciando l'assenza.
func intOf(n *int32) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}

func typesOf(rows []reviewsql.ReviewTypesRow) ([]ReviewType, error) {
	out := make([]ReviewType, 0, len(rows))
	for _, r := range rows {
		t := ReviewType{ID: r.ID, Key: r.Key, Name: r.Name, Description: r.Description, UnitID: r.UnitID, UnitKey: r.UnitKey, Unit: r.Unit,
			UnitLead: r.UnitLead, UnitMembers: int(r.UnitMembers), Scope: r.Scope, TemplateKey: r.TemplateKey, Template: r.Template,
			TemplateVer: intOf(r.TemplateVersion), Mandatory: r.Mandatory, Deciders: r.Deciders, OwnerRoles: r.OwnerRoles,
			SLADays: int(r.SlaDays), ReminderDays: int(r.ReminderDays), EscalationDays: intOf(r.EscalationDays),
			Archived: r.Archived, LeadID: r.LeadID, TemplateIDCu: r.TemplateID, OutputFields: []OutputField{}}
		if err := json.Unmarshal(r.Outcomes, &t.Outcomes); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(r.OutputFields, &t.OutputFields); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *Service) Types(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]ReviewType, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	rows, err := reviewsql.New(tx).ReviewTypes(ctx, nil)
	if err != nil {
		return nil, err
	}
	out, err := typesOf(rows)
	for i := range out {
		out[i].CanEdit = scope.Can(engine.AreaReviews, engine.KindReviewType, out[i].Key)
	}
	return out, err
}

func (s *Service) reviewType(ctx context.Context, tx pgx.Tx, ref string) (*ReviewType, error) {
	rows, err := reviewsql.New(tx).ReviewTypes(ctx, &ref)
	if err != nil {
		return nil, err
	}
	list, err := typesOf(rows)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// TypeInput crea o modifica un tipo di valutazione. Team è il codice o il nome dell'unità che valuta (o UnitID).
// EscalationDays 0 = nessuna escalation.
type TypeInput struct {
	Key         string    `json:"key"`
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	UnitID      *string   `json:"unit_id"`
	Team        *string   `json:"team"`
	Scope       *string   `json:"scope"`
	TemplateKey *string   `json:"template_key"`
	Mandatory   *bool     `json:"mandatory"`
	Outcomes    []Outcome `json:"outcomes"`
	Deciders    *string   `json:"deciders"`
	OwnerRoles  []string  `json:"owner_roles"`
	Archived    *bool     `json:"archived"`
	// SLADays, ReminderDays, EscalationDays: tempi di esame dell'unità; assenti = invariati (5, 1, nessuna alla creazione).
	SLADays        *int `json:"sla_days"`
	ReminderDays   *int `json:"reminder_days"`
	EscalationDays *int `json:"escalation_days"`
	// OutputFields: i campi che la valutazione scrive alla conclusione (exits.go); nil = invariati.
	OutputFields []OutputField `json:"output_fields"`
}

func validateOutcomes(os []Outcome) error {
	if len(os) == 0 {
		return engine.Required("outcomes", "serve almeno un esito")
	}
	seen := map[string]bool{}
	pos := false
	for i, o := range os {
		if !keyRe.MatchString(o.Key) {
			return engine.InvalidCode("validation.reviews.outcome_key_invalid", fmt.Sprintf("outcomes[%d].key", i), "chiave non valida (minuscole, cifre e _)")
		}
		if seen[o.Key] {
			return engine.InvalidParams("validation.reviews.outcome_repeated", fmt.Sprintf("outcomes[%d].key", i), map[string]any{"key": o.Key}, "esito %q ripetuto", o.Key)
		}
		seen[o.Key] = true
		if strings.TrimSpace(o.Label) == "" {
			return engine.Required(fmt.Sprintf("outcomes[%d].label", i), "etichetta obbligatoria")
		}
		switch o.Polarity {
		case "positive", "conditional":
			pos = true
		case "negative":
		default:
			return engine.InvalidCode("validation.reviews.polarity_invalid", fmt.Sprintf("outcomes[%d].polarity", i), "polarità non ammessa (positive, conditional, negative)")
		}
	}
	if !pos {
		return engine.Required("outcomes", "serve almeno un esito favorevole")
	}
	return nil
}

func (in *TypeInput) check(ctx context.Context, tx pgx.Tx) error {
	if err := in.resolveUnit(ctx, tx); err != nil {
		return err
	}
	if err := in.checkBounds(); err != nil {
		return err
	}
	if in.Outcomes != nil {
		if err := validateOutcomes(in.Outcomes); err != nil {
			return err
		}
	}
	if in.TemplateKey != nil {
		ok, err := reviewsql.New(tx).TemplateKeyExists(ctx, *in.TemplateKey)
		if err != nil {
			return err
		}
		if !ok {
			return engine.NotFound("template_key", "template", "modello di questionario %q inesistente", *in.TemplateKey)
		}
	}
	for i, r := range in.OwnerRoles {
		ok, err := reviewsql.New(tx).ObjectRoleExists(ctx, r)
		if err != nil {
			return err
		}
		if !ok {
			return engine.NotFound(fmt.Sprintf("owner_roles[%d]", i), "role", "ruolo %q inesistente", r)
		}
	}
	return nil
}

// resolveUnit porta l'unità che valuta (indicata per codice o per id) al suo id.
func (in *TypeInput) resolveUnit(ctx context.Context, tx pgx.Tx) error {
	if in.Team != nil && in.UnitID == nil {
		t, err := teamOf(ctx, tx, *in.Team)
		if errors.Is(err, engine.ErrNotFound) {
			return engine.NotFound("team", "unit", "unità %q inesistente", *in.Team)
		}
		if err != nil {
			return err
		}
		in.UnitID = &t.ID
	} else if in.UnitID != nil {
		t, err := teamOf(ctx, tx, *in.UnitID)
		if errors.Is(err, engine.ErrNotFound) {
			return engine.NotFound("unit_id", "unit", "unità %q inesistente", *in.UnitID)
		}
		if err != nil {
			return err
		}
		in.UnitID = &t.ID
	}
	return nil
}

// checkBounds controlla i limiti dei numeri, la lunghezza del nome, l'ambito e chi decide.
func (in *TypeInput) checkBounds() error {
	if in.SLADays != nil && (*in.SLADays < 1 || *in.SLADays > 250) {
		return engine.OutOfRange("sla_days", 1, 250, "lo SLA va da 1 a 250 giorni lavorativi")
	}
	if in.ReminderDays != nil && (*in.ReminderDays < 0 || *in.ReminderDays > 60) {
		return engine.OutOfRange("reminder_days", 0, 60, "il sollecito va da 0 a 60 giorni lavorativi prima della scadenza")
	}
	if in.EscalationDays != nil && (*in.EscalationDays < 0 || *in.EscalationDays > 120) {
		return engine.OutOfRange("escalation_days", 1, 120, "l'escalation va da 1 a 120 giorni lavorativi di ritardo (0 = nessuna)")
	}
	if in.Name != nil {
		if n := strings.TrimSpace(*in.Name); n == "" || len(n) > 120 {
			return engine.TooLong("name", 120, "nome obbligatorio (massimo 120 caratteri)")
		}
	}
	if in.Scope != nil && !slices.Contains([]string{ScopeRequest, ScopeImpact, ScopeProject, ScopeWorkPackage}, *in.Scope) {
		return engine.InvalidValue("scope", "ambito non ammesso (request, impact, project, work_package)")
	}
	if in.Deciders != nil && *in.Deciders != "team" && *in.Deciders != "lead" {
		return engine.InvalidCode("validation.reviews.deciders", "deciders", "chi decide: team oppure lead")
	}
	return nil
}

func defaultOwnerRoles(scope string) []string {
	if scope == "impact" {
		return []string{"team_lead", "technical_analyst", "project_manager", "demand_manager"}
	}
	return []string{"project_manager", "demand_manager"}
}

func (s *Service) CreateType(ctx context.Context, tx pgx.Tx, actor engine.Actor, in TypeInput) (*ReviewType, error) {
	if err := requireTeamOrArea(ctx, tx, actor, in.UnitID, in.Team); err != nil {
		return nil, err
	}
	return s.createType(ctx, tx, actor, in)
}

func (s *Service) createType(ctx context.Context, tx pgx.Tx, actor engine.Actor, in TypeInput) (*ReviewType, error) {
	if !keyRe.MatchString(in.Key) {
		return nil, engine.InvalidValue("key", "chiave non valida (minuscole, cifre e _)")
	}
	if in.Name == nil || in.Scope == nil || in.TemplateKey == nil || (in.UnitID == nil && in.Team == nil) {
		return nil, engine.Required("", "servono nome, unità che valuta, ambito e modello di questionario")
	}
	if err := in.check(ctx, tx); err != nil {
		return nil, err
	}
	if in.Outcomes == nil {
		in.Outcomes = DefaultOutcomes
	}
	if in.OutputFields == nil {
		in.OutputFields = []OutputField{}
	}
	if err := s.validateOutputs(ctx, tx, *in.Scope, *in.TemplateKey, in.Outcomes, in.OutputFields); err != nil {
		return nil, err
	}
	outputs, _ := json.Marshal(in.OutputFields)
	if in.OwnerRoles == nil {
		in.OwnerRoles = defaultOwnerRoles(*in.Scope)
	}
	outcomes, _ := json.Marshal(in.Outcomes)
	row := reviewsql.InsertReviewTypeParams{ID: db.NewID(), Key: in.Key, Name: strings.TrimSpace(*in.Name), Description: sqlval.Deref(in.Description),
		UnitID: *in.UnitID, Scope: *in.Scope, TemplateKey: *in.TemplateKey, Mandatory: true, Outcomes: outcomes, Deciders: "team",
		OwnerRoles: in.OwnerRoles, OutputFields: outputs, SlaDays: 5, ReminderDays: 1}
	if in.SLADays != nil {
		row.SlaDays = int32(*in.SLADays)
	}
	if in.ReminderDays != nil {
		row.ReminderDays = int32(*in.ReminderDays)
	}
	if in.EscalationDays != nil && *in.EscalationDays > 0 {
		esc := int32(*in.EscalationDays)
		row.EscalationDays = &esc
	}
	if in.Mandatory != nil {
		row.Mandatory = *in.Mandatory
	}
	if in.Deciders != nil {
		row.Deciders = *in.Deciders
	}
	if err := reviewsql.New(tx).InsertReviewType(ctx, row); err != nil {
		return nil, dbErr(err)
	}
	id := row.ID
	if err := auditCfg(ctx, tx, actor, "review_type.create", "review_type", id, cfgKey{in.Key}); err != nil {
		return nil, err
	}
	return s.reviewType(ctx, tx, id)
}

func (s *Service) UpdateType(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in TypeInput) (*ReviewType, error) {
	t, err := s.reviewType(ctx, tx, ref)
	if errors.Is(err, engine.ErrNotFound) {
		if aerr := requireAdmin(ctx, tx, actor); aerr != nil {
			return nil, aerr
		}
	}
	if err != nil {
		return nil, err
	}
	if err := requireType(ctx, tx, actor, t.Key); err != nil {
		return nil, err
	}
	// Spostare il tipo su un'altra unità vuol dire esserne responsabili anche lì.
	if in.UnitID != nil || in.Team != nil {
		if err := requireTeamOrArea(ctx, tx, actor, in.UnitID, in.Team); err != nil {
			return nil, err
		}
	}
	if err := in.check(ctx, tx); err != nil {
		return nil, err
	}
	outcomes, outputs, err := s.checkTypeOutputs(ctx, tx, t, in)
	if err != nil {
		return nil, err
	}
	row := reviewsql.UpdateReviewTypeParams{ID: t.ID, Name: in.Name, Description: in.Description, UnitID: in.UnitID, Scope: in.Scope,
		TemplateKey: in.TemplateKey, Mandatory: in.Mandatory, Outcomes: outcomes, Deciders: in.Deciders, OwnerRoles: in.OwnerRoles,
		Archived: in.Archived, OutputFields: outputs, SlaDays: int32Of(in.SLADays), ReminderDays: int32Of(in.ReminderDays),
		SetEscalation: in.EscalationDays != nil}
	if in.EscalationDays != nil && *in.EscalationDays > 0 {
		row.EscalationDays = int32Of(in.EscalationDays)
	}
	if err := reviewsql.New(tx).UpdateReviewType(ctx, row); err != nil {
		return nil, dbErr(err)
	}
	// Le valutazioni già aperte conservano il loro esito e la versione del modello.
	if err := auditCfg(ctx, tx, actor, "review_type.update", "review_type", t.ID, cfgKey{t.Key}); err != nil {
		return nil, err
	}
	return s.reviewType(ctx, tx, t.ID)
}

// ---------------------------------------------------------------------------
// Modelli di questionario, versionati come i processi e le scorecard

// TemplateVersion è una versione di un modello.
type TemplateVersion struct {
	ID          string      `json:"id"`
	Key         string      `json:"key"`
	Version     int         `json:"version"`
	Status      string      `json:"status"` // draft | published | superseded
	Name        string      `json:"name"`
	Notes       string      `json:"notes"`
	CreatedAt   time.Time   `json:"created_at"`
	PublishedAt *time.Time  `json:"published_at"`
	PublishedBy *string     `json:"published_by"`
	Reviews     int         `json:"reviews"` // valutazioni legate a questa versione
	Definition  *Definition `json:"definition,omitempty"`
}

// templateVersions legge le versioni dei modelli, tutte o quelle di una chiave (e di un numero).
func templateVersions(ctx context.Context, tx pgx.Tx, key *string, version *int32) ([]*TemplateVersion, error) {
	rows, err := reviewsql.New(tx).TemplateVersions(ctx, reviewsql.TemplateVersionsParams{Key: key, Version: version})
	if err != nil {
		return nil, err
	}
	var out []*TemplateVersion
	for _, r := range rows {
		v := &TemplateVersion{ID: r.ID, Key: r.Key, Version: int(r.Version), Status: r.Status, Name: r.Name, Notes: r.Notes, CreatedAt: r.CreatedAt,
			PublishedAt: r.PublishedAt, PublishedBy: r.PublishedBy, Reviews: int(r.Reviews), Definition: &Definition{}}
		if err := json.Unmarshal(r.Definition, v.Definition); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// Template è un modello con versione corrente, bozza e storia delle versioni.
type Template struct {
	Key           string             `json:"key"`
	Name          string             `json:"name"`
	Current       *TemplateVersion   `json:"current"`
	Draft         *TemplateVersion   `json:"draft"`
	DraftProblems []Problem          `json:"draft_problems,omitempty"`
	Versions      []*TemplateVersion `json:"versions"` // dalla più recente, senza definizione
	CanEdit       bool               `json:"can_edit"`
}

// Templates elenca i modelli (senza le definizioni).
func (s *Service) Templates(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Template, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	vs, err := templateVersions(ctx, tx, nil, nil)
	if err != nil {
		return nil, err
	}
	out := []Template{}
	for _, v := range vs {
		if len(out) == 0 || out[len(out)-1].Key != v.Key {
			out = append(out, Template{Key: v.Key, Name: v.Name, Versions: []*TemplateVersion{}, CanEdit: scope.Can(engine.AreaReviews, engine.KindReviewTemplate, v.Key)})
		}
		t := &out[len(out)-1]
		light := *v
		light.Definition = nil
		t.Versions = append(t.Versions, &light)
		switch v.Status {
		case "published":
			t.Current, t.Name = &light, v.Name
		case "draft":
			t.Draft = &light
		}
	}
	return out, nil
}

// Template restituisce un modello con le definizioni della versione corrente e della bozza.
func (s *Service) Template(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Template, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	canEdit, err := engine.CanConfigure(ctx, tx, actor, engine.AreaReviews, engine.KindReviewTemplate, key)
	if err != nil {
		return nil, err
	}
	vs, err := templateVersions(ctx, tx, &key, nil)
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, engine.ErrNotFound
	}
	t := &Template{Key: key, Name: vs[0].Name, Versions: []*TemplateVersion{}, CanEdit: canEdit}
	for _, v := range vs {
		switch v.Status {
		case "published":
			t.Current, t.Name = v, v.Name
		case "draft":
			t.Draft = v
			t.DraftProblems = v.Definition.Validate()
			more, err := s.configProblems(ctx, tx, v.Definition)
			if err != nil {
				return nil, err
			}
			t.DraftProblems = append(t.DraftProblems, more...)
		}
		light := *v
		light.Definition = nil
		t.Versions = append(t.Versions, &light)
	}
	return t, nil
}

// TemplateVersionByNumber restituisce una versione per numero (per vedere quelle precedenti).
func (s *Service) TemplateVersionByNumber(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, n int) (*TemplateVersion, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	number, err := sqlval.Int32(n)
	if err != nil {
		return nil, err
	}
	vs, err := templateVersions(ctx, tx, &key, &number)
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, engine.ErrNotFound
	}
	return vs[0], nil
}

// SaveTemplateDraft crea o sostituisce la bozza del modello (una chiave nuova crea il
// modello). Salva anche con errori, che tornano in DraftProblems: la pubblicazione li rifiuta.
func (s *Service) SaveTemplateDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, raw []byte, notes string) (*Template, error) {
	if err := requireTemplate(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	if !keyRe.MatchString(key) {
		return nil, engine.InvalidValue("key", "chiave del modello non valida (minuscole, cifre e _)")
	}
	d, err := DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	if err := saveTemplateDraft(ctx, tx, actor, key, d, notes); err != nil {
		return nil, err
	}
	return s.Template(ctx, tx, actor, key)
}

func saveTemplateDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, d *Definition, notes string) error {
	def, _ := json.Marshal(d)
	name := strings.TrimSpace(d.Name)
	if name == "" {
		name = key
	}
	q := reviewsql.New(tx)
	by := sqlval.OptionalString(actor.MemberID)
	n, err := q.UpdateTemplateDraft(ctx, reviewsql.UpdateTemplateDraftParams{Key: key, Definition: def, Name: name, Description: d.Description, Notes: notes, CreatedBy: by})
	if err != nil {
		return err
	}
	if n == 0 {
		if err := q.InsertTemplateDraft(ctx, reviewsql.InsertTemplateDraftParams{ID: db.NewID(), Key: key, Name: name, Description: d.Description,
			Definition: def, Notes: notes, CreatedBy: by}); err != nil {
			return err
		}
	}
	return auditCfg(ctx, tx, actor, "questionnaire.draft", "questionnaire_template", "", cfgKey{key})
}

// DiscardTemplateDraft scarta la bozza.
func (s *Service) DiscardTemplateDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) error {
	if err := requireTemplate(ctx, tx, actor, key); err != nil {
		return err
	}
	n, err := reviewsql.New(tx).DeleteTemplateDraft(ctx, key)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return auditCfg(ctx, tx, actor, "questionnaire.discard", "questionnaire_template", "", cfgKey{key})
}

// PublishTemplate pubblica la bozza: le nuove valutazioni useranno questa versione, quelle
// già aperte restano sulla loro.
func (s *Service) PublishTemplate(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, notes string) (*Template, error) {
	if err := requireTemplate(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	q := reviewsql.New(tx)
	draft, err := q.LockTemplateDraft(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidCode("validation.no_draft", "draft", "non c'è una bozza da pubblicare")
	}
	if err != nil {
		return nil, err
	}
	id := draft.ID
	d, err := DecodeDefinition(draft.Definition)
	if err != nil {
		return nil, err
	}
	ps := d.Validate()
	more, err := s.configProblems(ctx, tx, d)
	if err != nil {
		return nil, err
	}
	if ps = append(ps, more...); hasErrors(ps) {
		return nil, &InvalidDefinition{Problems: ps}
	}
	if err := q.SupersedePublishedTemplate(ctx, key); err != nil {
		return nil, err
	}
	if notes != "" {
		if err := q.SetTemplateNotes(ctx, reviewsql.SetTemplateNotesParams{ID: id, Notes: notes}); err != nil {
			return nil, err
		}
	}
	if err := q.PublishTemplateDraft(ctx, reviewsql.PublishTemplateDraftParams{ID: id, PublishedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := auditCfg(ctx, tx, actor, "questionnaire.publish", "questionnaire_template", id, cfgKeyVersion{key, int(draft.Version)}); err != nil {
		return nil, err
	}
	return s.Template(ctx, tx, actor, key)
}

// loadTemplateVersion legge la definizione di una versione. Le versioni pubblicate sono
// immutabili: si tengono in memoria (l'id è unico tra i tenant e arriva da una query
// già filtrata dalla RLS, come per i processi).
func loadTemplateVersion(ctx context.Context, tx pgx.Tx, id string) (*Definition, int, error) {
	if c, ok := templateCache.Load(id); ok {
		e := c.(cachedTemplate)
		return e.def, e.version, nil
	}
	row, err := reviewsql.New(tx).TemplateDefinition(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	d := &Definition{}
	if err := json.Unmarshal(row.Definition, d); err != nil {
		return nil, 0, err
	}
	version := int(row.Version)
	if row.Status != "draft" {
		templateCache.Store(id, cachedTemplate{def: d, version: version})
	}
	return d, version, nil
}

// int32Of porta a 32 bit un numero opzionale dell'interfaccia, lasciando l'assenza.
func int32Of(n *int) *int32 {
	if n == nil {
		return nil
	}
	v := int32(*n)
	return &v
}

// checkTypeOutputs controlla i campi di uscita con l'ambito, gli esiti e il modello che il tipo avrà dopo la modifica e restituisce esiti e campi da scrivere (nil se non cambiano).
func (s *Service) checkTypeOutputs(ctx context.Context, tx pgx.Tx, t *ReviewType, in TypeInput) ([]byte, []byte, error) {
	var outcomes, outputs []byte
	if in.Outcomes != nil {
		outcomes, _ = json.Marshal(in.Outcomes)
	}
	// I campi di uscita si controllano con l'ambito e gli esiti che il tipo avrà dopo la modifica.
	finalScope, finalOutcomes, finalOuts, finalTemplate := t.Scope, t.Outcomes, t.OutputFields, t.TemplateKey
	if in.TemplateKey != nil {
		finalTemplate = *in.TemplateKey
	}
	if in.Scope != nil {
		finalScope = *in.Scope
	}
	if in.Outcomes != nil {
		finalOutcomes = in.Outcomes
	}
	if in.OutputFields != nil {
		finalOuts = in.OutputFields
		outputs, _ = json.Marshal(in.OutputFields)
	}
	if in.OutputFields != nil || in.Scope != nil || in.Outcomes != nil || in.TemplateKey != nil {
		if err := s.validateOutputs(ctx, tx, finalScope, finalTemplate, finalOutcomes, finalOuts); err != nil {
			return nil, nil, err
		}
	}
	return outcomes, outputs, nil
}
