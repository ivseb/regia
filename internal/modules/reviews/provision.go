package reviews

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/db"
	"regia/internal/platform/strictjson"
)

//go:embed starter/*.json
var starters embed.FS

// PackageFormat identifica il formato di export e import della configurazione delle valutazioni.
const PackageFormat = "regia.reviews/v1"

var roles = []struct{ key, name string }{
	{RoleOwner, "Responsabile della compilazione"},
	{RoleCompiler, "Compilatore"},
	{RoleTeam, "Team valutatore"},
	{RoleLead, "Responsabile del team valutatore"},
}

// Package è la configurazione delle valutazioni in JSON: gruppi da creare, competenze su cui si chiedono pareri,
// modelli di questionario, tipi e modifiche ai processi (regole e gate). È il formato del
// pacchetto di partenza e dell'export.
type Package struct {
	Format         string            `json:"format"`
	Name           string            `json:"name,omitempty"`
	Description    string            `json:"description,omitempty"`
	ExportedAt     string            `json:"exported_at,omitempty"`
	Groups         []string          `json:"groups,omitempty"`
	Teams          []PackageTeam     `json:"teams"`
	Templates      []PackageTemplate `json:"templates"`
	Types          []PackageType     `json:"types"`
	ProcessPatches []ProcessPatch    `json:"process_patches,omitempty"`
}

// PackageTeam è una competenza su cui si chiedono pareri (areas.go): la segue l'unità con lo stesso codice o nome, se
// c'è. Group, usato solo da Provision, elenca le persone da mettere nell'unità che crea; SLA e escalation sono i valori dei tipi che non ne indicano di propri.
type PackageTeam struct {
	Key            string `json:"key"`
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Group          string `json:"group,omitempty"`
	SLADays        int    `json:"sla_days,omitempty"`
	ReminderDays   int    `json:"reminder_days,omitempty"`
	EscalationDays int    `json:"escalation_days,omitempty"`
}

// PackageTemplate è un modello di questionario del pacchetto di partenza: chiave, note e definizione in JSON,
// che si valida come Definition.
type PackageTemplate struct {
	Key        string          `json:"key"`
	Notes      string          `json:"notes,omitempty"`
	Definition json.RawMessage `json:"definition"`
}

// PackageType è un tipo di valutazione del pacchetto di partenza: team che valuta (per codice), ambito,
// modello di questionario, obbligatorietà e, in giorni lavorativi, scadenza, sollecito ed escalation (0 =
// quelli dell'unità o di default).
type PackageType struct {
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Team        string    `json:"team"`
	Scope       string    `json:"scope"`
	TemplateKey string    `json:"template_key"`
	Mandatory   bool      `json:"mandatory"`
	Deciders    string    `json:"deciders,omitempty"`
	Outcomes    []Outcome `json:"outcomes,omitempty"`
	OwnerRoles  []string  `json:"owner_roles,omitempty"`
	// SLA, sollecito ed escalation del tipo, in giorni lavorativi (0 = valore dell'unità nel pacchetto o di default).
	SLADays        int `json:"sla_days,omitempty"`
	ReminderDays   int `json:"reminder_days,omitempty"`
	EscalationDays int `json:"escalation_days,omitempty"`
	// CompileDays: termine di chi compila; WatchDays e WatchRoles: chi altro si avvisa dei ritardi (0 = nessuno).
	CompileDays int      `json:"compile_days,omitempty"`
	WatchDays   int      `json:"watch_days,omitempty"`
	WatchRoles  []string `json:"watch_roles,omitempty"`
	// OutputFields: i campi che la valutazione scrive alla conclusione (exits.go); assenti = invariati.
	OutputFields []OutputField `json:"output_fields,omitempty"`
}

// ProcessPatch aggiunge gate, gate sui passaggi e regole a un processo esistente, come
// nuova versione pubblicata. Ciò che c'è già (stessa chiave) non si tocca.
type ProcessPatch struct {
	Process         string           `json:"process"`
	Notes           string           `json:"notes,omitempty"`
	Gates           []engine.Gate    `json:"gates,omitempty"`
	TransitionGates []TransitionGate `json:"transition_gates,omitempty"`
	Rules           []engine.Rule    `json:"rules,omitempty"`
}

// TransitionGate aggiunge un gate ai passaggi (non di sistema) verso una fase.
type TransitionGate struct {
	To   string `json:"to"`
	Gate string `json:"gate"`
}

// ParsePackage legge un pacchetto rifiutando i campi sconosciuti.
func ParsePackage(raw []byte) (*Package, error) {
	p := &Package{}
	if err := strictjson.Unmarshal(raw, p); err != nil {
		return nil, engine.InvalidValue("package", "JSON non valido: %v", err)
	}
	if p.Format != PackageFormat {
		return nil, engine.InvalidValue("format", "formato %q non riconosciuto (atteso %s)", p.Format, PackageFormat)
	}
	return p, nil
}

// ImportResult riassume un import.
type ImportResult struct {
	Teams     []string `json:"teams"`
	Templates []string `json:"templates"`
	Types     []string `json:"types"`
	Processes []string `json:"processes"`
	Skipped   []string `json:"skipped"`
}

// Import porta un pacchetto nel tenant: crea i gruppi mancanti e le competenze su cui si chiedono pareri (areas.go),
// salva ogni modello come bozza e, con publish, la pubblica; crea
// o aggiorna i tipi; applica le modifiche ai processi come nuova versione (saltate se il
// processo ha già una bozza in lavorazione, per non sovrascriverla).
func (s *Service) Import(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *Package, publish bool) (*ImportResult, error) {
	if err := requireAdmin(ctx, tx, actor); err != nil {
		return nil, err
	}
	res := &ImportResult{Teams: []string{}, Templates: []string{}, Types: []string{}, Processes: []string{}, Skipped: []string{}}
	for _, g := range p.Groups {
		if err := reviewsql.New(tx).InsertGroup(ctx, reviewsql.InsertGroupParams{ID: db.NewID(), Name: strings.TrimSpace(g)}); err != nil {
			return nil, err
		}
	}
	teamSLA := map[string]PackageTeam{}
	for _, t := range p.Teams {
		if err := ensureArea(ctx, tx, t); err != nil {
			return nil, fmt.Errorf("team %s: %w", t.Key, err)
		}
		teamSLA[t.Key] = t
		res.Teams = append(res.Teams, t.Key)
	}
	if err := s.importTemplates(ctx, tx, actor, p, publish, res); err != nil {
		return nil, err
	}
	if err := s.importTypes(ctx, tx, actor, p, teamSLA, res); err != nil {
		return nil, err
	}
	for _, pp := range p.ProcessPatches {
		applied, err := s.applyPatch(ctx, tx, actor, pp)
		if err != nil {
			return nil, fmt.Errorf("processo %s: %w", pp.Process, err)
		}
		if applied {
			res.Processes = append(res.Processes, pp.Process)
		} else {
			res.Skipped = append(res.Skipped, pp.Process)
		}
	}
	return res, auditCfg(ctx, tx, actor, "review_config.import", "review_config", "", struct {
		Teams     int      `json:"teams"`
		Templates int      `json:"templates"`
		Types     int      `json:"types"`
		Processes []string `json:"processes"`
	}{len(res.Teams), len(res.Templates), len(res.Types), res.Processes})
}

// importTemplates salva ogni modello del pacchetto come bozza e, con publish, lo pubblica.
func (s *Service) importTemplates(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *Package, publish bool, res *ImportResult) error {
	for _, t := range p.Templates {
		d, err := DecodeDefinition(t.Definition)
		if err != nil {
			return fmt.Errorf("modello %s: %w", t.Key, err)
		}
		if !keyRe.MatchString(t.Key) {
			return engine.InvalidValue("templates", "chiave del modello %q non valida", t.Key)
		}
		notes := t.Notes
		if notes == "" {
			notes = "Importato"
		}
		if err := saveTemplateDraft(ctx, tx, actor, t.Key, d, notes); err != nil {
			return err
		}
		if publish {
			if _, err := s.PublishTemplate(ctx, tx, actor, t.Key, ""); err != nil {
				return fmt.Errorf("modello %s: %w", t.Key, err)
			}
		}
		res.Templates = append(res.Templates, t.Key)
	}
	return nil
}

// importTypes crea i tipi di valutazione mancanti e aggiorna quelli esistenti, con i tempi del tipo o dell'unità.
func (s *Service) importTypes(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *Package, teamSLA map[string]PackageTeam, res *ImportResult) error {
	for _, t := range p.Types {
		name, desc, team, scope, tk, mand := t.Name, t.Description, t.Team, t.Scope, t.TemplateKey, t.Mandatory
		in := TypeInput{Key: t.Key, Name: &name, Description: &desc, Team: &team, Scope: &scope, TemplateKey: &tk, Mandatory: &mand,
			Outcomes: t.Outcomes, OwnerRoles: t.OwnerRoles, OutputFields: t.OutputFields, WatchRoles: t.WatchRoles}
		if t.CompileDays > 0 {
			in.CompileDays = &t.CompileDays
		}
		if t.WatchDays > 0 {
			in.WatchDays = &t.WatchDays
		}
		if t.Deciders != "" {
			in.Deciders = &t.Deciders
		}
		in.SLADays, in.ReminderDays, in.EscalationDays = packageTimes(t, teamSLA[t.Team])
		if _, err := s.reviewType(ctx, tx, t.Key); errors.Is(err, engine.ErrNotFound) {
			if _, err := s.createType(ctx, tx, actor, in); err != nil {
				return fmt.Errorf("tipo %s: %w", t.Key, err)
			}
		} else if err != nil {
			return err
		} else if _, err := s.UpdateType(ctx, tx, actor, t.Key, in); err != nil {
			return fmt.Errorf("tipo %s: %w", t.Key, err)
		}
		res.Types = append(res.Types, t.Key)
	}
	return nil
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// packageTimes: i tempi del tipo, o in mancanza quelli dell'unità nel pacchetto.
func packageTimes(t PackageType, u PackageTeam) (sla, rem, esc *int) {
	pick := func(own, fallback int) *int {
		switch {
		case own != 0:
			return &own
		case fallback != 0:
			return &fallback
		}
		return nil
	}
	return pick(t.SLADays, u.SLADays), pick(t.ReminderDays, u.ReminderDays), pick(t.EscalationDays, u.EscalationDays)
}

// ensureTeamUnit trova l'unità con quel codice o la crea (di tipo department, per non finire negli elenchi dei team di consegna) senza padre; se il pacchetto
// indica un gruppo, le sue persone diventano membri di un'unità appena creata.
func ensureTeamUnit(ctx context.Context, tx pgx.Tx, t PackageTeam) error {
	if !keyRe.MatchString(t.Key) {
		return engine.InvalidValue("key", "chiave non valida (minuscole, cifre e _)")
	}
	if n := strings.TrimSpace(t.Name); n == "" || len(n) > 120 {
		return engine.TooLong("name", 120, "nome del team obbligatorio (massimo 120 caratteri)")
	}
	q := reviewsql.New(tx)
	_, err := q.UnitIDByCode(ctx, t.Key)
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// Un'unità con lo stesso nome c'è già: prende il codice, senza duplicati.
	_, err = q.AdoptUnitByName(ctx, reviewsql.AdoptUnitByNameParams{Code: t.Key, Name: strings.TrimSpace(t.Name)})
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	id := db.NewID()
	if err := q.InsertDepartment(ctx, reviewsql.InsertDepartmentParams{ID: id, Name: strings.TrimSpace(t.Name), Code: t.Key}); err != nil {
		return dbErr(err)
	}
	if t.Group == "" {
		return nil
	}
	return q.AddUnitMembersFromGroup(ctx, reviewsql.AddUnitMembersFromGroupParams{UnitID: id, GroupName: t.Group})
}

// applyPatch aggiunge al processo ciò che manca e pubblica una nuova versione. Non fa nulla
// se il processo non esiste, se ha una bozza aperta o se c'è già tutto; salta le regole su fasi che il processo non ha.
func (s *Service) applyPatch(ctx context.Context, tx pgx.Tx, actor engine.Actor, pp ProcessPatch) (bool, error) {
	adm := actor
	adm.Permissions = append(slices.Clone(actor.Permissions), engine.PermProcessAdmin)
	pi, err := s.eng.GetProcess(ctx, tx, adm, pp.Process)
	if errors.Is(err, engine.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if pi.Draft != nil || pi.Current == nil {
		return false, nil
	}
	raw, _ := json.Marshal(pi.Current)
	w, err := engine.DecodeDefinition(raw)
	if err != nil {
		return false, err
	}
	changed := false
	for _, g := range pp.Gates {
		if !slices.ContainsFunc(w.Gates, func(x engine.Gate) bool { return x.Key == g.Key }) {
			w.Gates = append(w.Gates, g)
			changed = true
		}
	}
	for _, tg := range pp.TransitionGates {
		for i := range w.Transitions {
			t := &w.Transitions[i]
			if t.System || !strings.EqualFold(t.To, tg.To) || slices.Contains(t.Gates, tg.Gate) {
				continue
			}
			t.Gates = append(t.Gates, tg.Gate)
			changed = true
		}
	}
	for _, r := range pp.Rules {
		if engine.RuleFits(w, r) && !slices.ContainsFunc(w.Rules, func(x engine.Rule) bool { return x.Key == r.Key }) {
			w.Rules = append(w.Rules, r)
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	def, _ := json.Marshal(w)
	notes := pp.Notes
	if notes == "" {
		notes = "Valutazioni"
	}
	if _, err := s.eng.SaveDraft(ctx, tx, adm, pi.ID, def, notes); err != nil {
		return false, err
	}
	if _, problems, err := s.eng.Publish(ctx, tx, adm, pi.ID, notes); err != nil {
		return false, fmt.Errorf("%w %v", err, problems)
	}
	return true, nil
}

// Export restituisce la configurazione corrente come pacchetto (senza le modifiche ai processi,
// che stanno nell'export dei processi).
func (s *Service) Export(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Package, error) {
	if err := requireAdmin(ctx, tx, actor); err != nil {
		return nil, err
	}
	p := &Package{Format: PackageFormat, ExportedAt: time.Now().UTC().Format(time.RFC3339), Teams: []PackageTeam{}, Templates: []PackageTemplate{}, Types: []PackageType{}}
	teams, err := s.Teams(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for _, t := range teams {
		if t.Archived {
			continue
		}
		p.Teams = append(p.Teams, PackageTeam{Key: t.Key, Name: t.Name})
	}
	templates, err := reviewsql.New(tx).PublishedTemplates(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range templates {
		p.Templates = append(p.Templates, PackageTemplate{Key: t.Key, Notes: t.Notes, Definition: slices.Clone(t.Definition)})
	}
	types, err := s.Types(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		if t.Archived {
			continue
		}
		var teamKey string
		for _, tm := range teams {
			if tm.ID == t.UnitID {
				teamKey = tm.Key
			}
		}
		p.Types = append(p.Types, PackageType{Key: t.Key, Name: t.Name, Description: t.Description, Team: teamKey, Scope: t.Scope,
			TemplateKey: t.TemplateKey, Mandatory: t.Mandatory, Deciders: t.Deciders, Outcomes: t.Outcomes, OwnerRoles: t.OwnerRoles,
			OutputFields: t.OutputFields, SLADays: t.SLADays, ReminderDays: t.ReminderDays, EscalationDays: derefInt(t.EscalationDays),
			CompileDays: derefInt(t.CompileDays), WatchDays: derefInt(t.WatchDays), WatchRoles: t.WatchRoles})
	}
	return p, nil
}

// Provision configura il modulo in un tenant: tipo "review" nello spazio delle richieste,
// ruoli, processo della valutazione e, la prima volta, il pacchetto di partenza (team,
// modelli, tipi, regole e gate nei processi della domanda e dell'impatto). È idempotente
// e va eseguito dopo demand e architecture. Crea anche un ufficio per ogni competenza, retto dall'amministratore: è la
// strada delle organizzazioni d'esempio e di prova; chi parte da «Inizia da qui» indica le sue unità.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	if err := ProvisionBase(ctx, tx, adminMemberID); err != nil {
		return err
	}
	configured, err := Configured(ctx, tx)
	if err != nil || configured {
		return err
	}
	p, err := starterAssessments()
	if err != nil {
		return err
	}
	q := reviewsql.New(tx)
	for _, g := range p.Groups {
		if err := q.InsertGroup(ctx, reviewsql.InsertGroupParams{ID: db.NewID(), Name: strings.TrimSpace(g)}); err != nil {
			return err
		}
	}
	for _, t := range p.Teams {
		if err := ensureTeamUnit(ctx, tx, t); err != nil {
			return fmt.Errorf("team %s: %w", t.Key, err)
		}
	}
	if err := Register(engine.New()).ProvisionStructure(ctx, tx, adminMemberID); err != nil {
		return err
	}
	return q.SetTeamManagers(ctx, adminMemberID)
}

func starterAssessments() (*Package, error) {
	raw, err := starters.ReadFile("starter/assessments_standard.json")
	if err != nil {
		return nil, err
	}
	return ParsePackage(raw)
}

// ProvisionBase prepara il tipo di elemento, i ruoli e il processo delle valutazioni, senza decidere chi valuta: le
// competenze su cui si chiedono pareri e le loro valutazioni arrivano con ProvisionStructure.
func ProvisionBase(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	q := reviewsql.New(tx)
	typeID, err := ensureElementType(ctx, q)
	if err != nil {
		return err
	}
	if err := q.InsertSpaceType(ctx, reviewsql.InsertSpaceTypeParams{TypeID: typeID, SpaceKey: SpaceKey}); err != nil {
		return err
	}
	for _, r := range roles {
		if err := q.InsertObjectRole(ctx, reviewsql.InsertObjectRoleParams{ID: db.NewID(), Key: r.key, Name: r.name}); err != nil {
			return err
		}
		// Se la chiave esiste già come ruolo di sistema, il ruolo diventa assegnabile anche sugli elementi.
		if err := q.AllowRoleOnObjects(ctx, r.key); err != nil {
			return err
		}
	}
	hasProcess, err := q.TypeHasProcess(ctx, typeID)
	if err != nil || hasProcess {
		return err
	}
	eng := engine.New()
	Register(eng)
	return importStarterProcess(ctx, tx, eng, engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}})
}

// Configured dice se l'organizzazione ha già delle valutazioni.
func Configured(ctx context.Context, tx pgx.Tx) (bool, error) {
	return reviewsql.New(tx).AnyReviewType(ctx)
}

// ProvisionStructure porta il pacchetto di partenza: le competenze su cui si chiedono pareri, i questionari, i tipi di
// valutazione e le regole che li attivano. Chi li dà lo dice poi l'organizzazione (areas.go). Non fa nulla se l'organizzazione ha già le sue valutazioni.
func (s *Service) ProvisionStructure(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	configured, err := Configured(ctx, tx)
	if err != nil || configured {
		return err
	}
	p, err := starterAssessments()
	if err != nil {
		return err
	}
	if _, err := s.Import(ctx, tx, actor, p, true); err != nil {
		return fmt.Errorf("pacchetto delle valutazioni: %w", err)
	}
	return nil
}

// ensureElementType trova il tipo di elemento «valutazione» o lo crea.
func ensureElementType(ctx context.Context, q *reviewsql.Queries) (string, error) {
	typeID, err := q.ReviewElementTypeID(ctx, TypeKey)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = q.InsertReviewElementType(ctx, reviewsql.InsertReviewElementTypeParams{ID: typeID, Key: TypeKey})
	}
	return typeID, err
}

// importStarterProcess porta nel tenant il processo di partenza della valutazione.
func importStarterProcess(ctx context.Context, tx pgx.Tx, eng *engine.Service, actor engine.Actor) error {
	raw, err := starters.ReadFile("starter/review_standard.json")
	if err != nil {
		return err
	}
	b, err := engine.ParseBundle(raw)
	if err != nil {
		return err
	}
	if _, problems, err := eng.Import(ctx, tx, actor, b, true); err != nil {
		return fmt.Errorf("processo della valutazione: %w %v", err, problems)
	}
	return nil
}
