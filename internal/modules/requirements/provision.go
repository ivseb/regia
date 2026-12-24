package requirements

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
	"regia/internal/engine/approval"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/modules/reviews"
	"regia/internal/platform/db"
	"regia/internal/platform/strictjson"
)

//go:embed starter/*.json
var starters embed.FS

// PackageFormat identifica il formato di export e import della configurazione dei requisiti.
const PackageFormat = "regia.requirements/v1"

var types = []struct{ key, name, ext string }{
	{TypeKey, "Requisito", "requirement"},
	{ExceptionType, "Deroga", "exception"},
}

var roles = []struct{ key, name string }{
	{RoleOwner, "Responsabile del requisito"},
	{RoleVerifier, "Verificatore del requisito"},
	{RoleRequester, "Richiedente della deroga"},
}

// Package è la configurazione dei requisiti in JSON: impostazioni delle deroghe, politica
// di approvazione, cataloghi e modifiche ai processi. È il formato del pacchetto di
// partenza e dell'export.
type Package struct {
	Format          string           `json:"format"`
	Name            string           `json:"name,omitempty"`
	Description     string           `json:"description,omitempty"`
	ExportedAt      string           `json:"exported_at,omitempty"`
	Settings        *Settings        `json:"settings,omitempty"`
	ExceptionPolicy []approval.Rule  `json:"exception_policy,omitempty"`
	Catalogs        []PackageCatalog `json:"catalogs"`
	ProcessPatches  []ProcessPatch   `json:"process_patches,omitempty"`
}

// PackageCatalog è un catalogo nel pacchetto.
type PackageCatalog struct {
	Key        string          `json:"key"`
	Notes      string          `json:"notes,omitempty"`
	Definition json.RawMessage `json:"definition"`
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
	Catalogs  []string `json:"catalogs"`
	Processes []string `json:"processes"`
	Skipped   []string `json:"skipped"`
	Settings  bool     `json:"settings"`
	Policy    bool     `json:"policy"`
}

// Import porta un pacchetto nel tenant: impostazioni e politica (se presenti), ogni catalogo
// come bozza (pubblicata con publish), modifiche ai processi come nuova versione (saltate se
// il processo ha una bozza in lavorazione, per non sovrascriverla).
func (s *Service) Import(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *Package, publish bool) (*ImportResult, error) {
	if err := requireAdmin(ctx, tx, actor); err != nil {
		return nil, err
	}
	res := &ImportResult{Catalogs: []string{}, Processes: []string{}, Skipped: []string{}}
	if p.Settings != nil {
		if _, err := s.UpdateSettings(ctx, tx, actor, *p.Settings); err != nil {
			return nil, fmt.Errorf("impostazioni: %w", err)
		}
		res.Settings = true
	}
	if len(p.ExceptionPolicy) > 0 {
		if _, err := s.UpdatePolicy(ctx, tx, actor, p.ExceptionPolicy); err != nil {
			return nil, fmt.Errorf("politica delle deroghe: %w", err)
		}
		res.Policy = true
	}
	for _, c := range p.Catalogs {
		if !keyRe.MatchString(c.Key) {
			return nil, engine.InvalidValue("catalogs", "chiave del catalogo %q non valida", c.Key)
		}
		d, err := DecodeDefinition(c.Definition)
		if err != nil {
			return nil, fmt.Errorf("catalogo %s: %w", c.Key, err)
		}
		notes := c.Notes
		if notes == "" {
			notes = "Importato"
		}
		if err := saveDraft(ctx, tx, actor, c.Key, d, notes); err != nil {
			return nil, err
		}
		if publish {
			if _, err := s.Publish(ctx, tx, actor, c.Key, ""); err != nil {
				return nil, fmt.Errorf("catalogo %s: %w", c.Key, err)
			}
		}
		res.Catalogs = append(res.Catalogs, c.Key)
	}
	for _, pp := range p.ProcessPatches {
		// Le modifiche ai processi restano di chi configura i processi: chi ha solo
		// requirements.admin importa cataloghi e politica, i processi li salta.
		if !actor.Has(engine.PermProcessAdmin) {
			res.Skipped = append(res.Skipped, pp.Process)
			continue
		}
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
	return res, audited(ctx, tx, actor, "requirement_config.import", "requirement_config", "",
		configImportAudit{Catalogs: res.Catalogs, Processes: res.Processes, Settings: res.Settings, Policy: res.Policy})
}

// Export restituisce la configurazione corrente come pacchetto (senza le modifiche ai
// processi, che stanno nell'export dei processi).
func (s *Service) Export(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Package, error) {
	if err := requireAdmin(ctx, tx, actor); err != nil {
		return nil, err
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	pol, err := s.GetPolicy(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	p := &Package{Format: PackageFormat, ExportedAt: time.Now().UTC().Format(time.RFC3339), Settings: st, ExceptionPolicy: pol.Rules,
		Catalogs: []PackageCatalog{}}
	catalogs, err := reqsql.New(tx).PublishedCatalogs(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range catalogs {
		p.Catalogs = append(p.Catalogs, PackageCatalog{Key: c.Key, Notes: c.Notes, Definition: slices.Clone(c.Definition)})
	}
	return p, nil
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
		notes = "Requisiti"
	}
	if _, err := s.eng.SaveDraft(ctx, tx, adm, pi.ID, def, notes); err != nil {
		return false, err
	}
	if _, problems, err := s.eng.Publish(ctx, tx, adm, pi.ID, notes); err != nil {
		return false, fmt.Errorf("%w %v", err, problems)
	}
	return true, nil
}

// Provision configura il modulo in un tenant: tipi "requirement" ed "exception" nello spazio
// delle richieste, ruoli, relazione "nasce da", processi del requisito e della deroga e, la
// prima volta, il pacchetto di partenza (impostazioni, politica delle deroghe, catalogo con
// le baseline, regola delle baseline sulla domanda e gate di rilascio sull'impatto). È
// idempotente e va eseguito dopo demand, architecture e reviews.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	if err := ProvisionBase(ctx, tx, adminMemberID); err != nil {
		return err
	}
	return ProvisionStructure(ctx, tx, adminMemberID)
}

// ProvisionStructure porta il catalogo di partenza, che affida le verifiche agli uffici che valutano, e le regole e i
// gate che lo usano. Va dopo reviews e non fa nulla se l'organizzazione ha già un suo catalogo.
func ProvisionStructure(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	configured, err := reqsql.New(tx).AnyCatalog(ctx)
	if err != nil || configured {
		return err
	}
	p, err := starterPackage()
	if err != nil {
		return err
	}
	_, s := provisionEngine()
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	if _, err := s.Import(ctx, tx, actor, &Package{Format: p.Format, Catalogs: p.Catalogs, ProcessPatches: p.ProcessPatches}, true); err != nil {
		return fmt.Errorf("pacchetto dei requisiti: %w", err)
	}
	return nil
}

func starterPackage() (*Package, error) {
	raw, err := starters.ReadFile("starter/requirements_standard.json")
	if err != nil {
		return nil, err
	}
	return ParsePackage(raw)
}

// provisionEngine è un motore con tutti i moduli che le versioni dei processi citano (azioni e controlli), così la
// pubblicazione delle modifiche valida i riferimenti.
func provisionEngine() (*engine.Service, *Service) {
	eng := engine.New()
	ap := approval.Register(eng)
	reviews.Register(eng)
	return eng, Register(eng, ap)
}

// ProvisionBase prepara tipi, ruoli, processi, impostazioni e politica delle deroghe, senza catalogo dei requisiti.
func ProvisionBase(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	q := reqsql.New(tx)
	for _, t := range types {
		typeID, err := q.ElementTypeID(ctx, t.key)
		if errors.Is(err, pgx.ErrNoRows) {
			typeID = db.NewID()
			err = q.InsertElementType(ctx, reqsql.InsertElementTypeParams{ID: typeID, Key: t.key, Name: t.name, Extension: t.ext})
		}
		if err != nil {
			return err
		}
		if err := q.AddSpaceType(ctx, reqsql.AddSpaceTypeParams{SpaceKey: SpaceKey, TypeID: typeID}); err != nil {
			return err
		}
	}
	for _, r := range roles {
		if err := q.InsertObjectRole(ctx, reqsql.InsertObjectRoleParams{ID: db.NewID(), Key: r.key, Name: r.name}); err != nil {
			return err
		}
		// Se la chiave esiste già come ruolo di sistema, il ruolo diventa assegnabile anche sugli elementi.
		if err := q.AddObjectScope(ctx, r.key); err != nil {
			return err
		}
	}
	if err := q.InsertOriginRelationType(ctx, reqsql.InsertOriginRelationTypeParams{ID: db.NewID(), Key: RelOrigin}); err != nil {
		return err
	}
	eng, s := provisionEngine()
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	for _, f := range []string{"requirement_standard.json", "exception_standard.json"} {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			return err
		}
		b, err := engine.ParseBundle(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		has, err := q.ProcessExistsForType(ctx, b.Type)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, problems, err := eng.Import(ctx, tx, actor, b, true); err != nil {
			return fmt.Errorf("processo %s: %w %v", f, err, problems)
		}
	}
	configured, err := q.RequirementsConfigured(ctx)
	if err != nil {
		return err
	}
	if configured {
		return nil
	}
	p, err := starterPackage()
	if err != nil {
		return err
	}
	if _, err := s.Import(ctx, tx, actor, &Package{Format: p.Format, Settings: p.Settings, ExceptionPolicy: p.ExceptionPolicy}, true); err != nil {
		return fmt.Errorf("pacchetto dei requisiti: %w", err)
	}
	return nil
}
