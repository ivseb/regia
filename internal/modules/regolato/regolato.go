// Package regolato porta in un'organizzazione il modello di avvio «SDLC regolato»: demand annuale,
// valutazioni sul progetto, piano documentale per dimensione, change e CAB solo quando servono, sicurezza
// per classe. I contenuti sono d'esempio e generici (starter/*.json): l'organizzazione importa i propri
// questionari e il proprio catalogo e archivia questi.
//
// Il pacchetto non duplica la logica dei moduli: legge i suoi file nei formati che i moduli già importano
// (regia.fields/v1, regia.requirements/v1, regia.reviews/v1, regia.document-plan/v1, regia.process/v1) e
// chiama i servizi per ciò che non ha un formato. Ogni passo è idempotente («crea se manca, non tocca ciò
// che c'è»): riapplicato non duplica niente, e ciò che l'organizzazione ha già configurato resta com'è
// (nell'anteprima è «già presente»).
package regolato

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/governance"
	"regia/internal/modules/pianodoc"
	"regia/internal/modules/projects"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/sectest"
	"regia/internal/modules/testmgmt"
)

//go:embed starter/*.json
var starters embed.FS

// Chiave del modello e dei suoi oggetti principali.
const (
	ModelKey = "sdlc_regolato"
	// CatalogKey è il catalogo d'esempio dei requisiti.
	CatalogKey = "catalogo_regolato"
	// CorrectiveProcess è la variante del processo del progetto scelta dalla metodologia «Correttiva».
	CorrectiveProcess = "project_correttiva"
	// CascadeTemplate e CorrectiveTemplate sono i modelli di piano dell'organizzazione.
	CascadeTemplate    = "cascata_sdlc"
	CorrectiveTemplate = "correttiva"
)

// Deps sono i servizi dei moduli che il modello chiama. Li costruisce chi applica il modello (il server
// HTTP con i suoi, la riga di comando con servizi nuovi sullo stesso motore).
type Deps struct {
	Eng     *engine.Service
	Reviews *reviews.Service
	Req     *requirements.Service
	Proj    *projects.Service
	Pdoc    *pianodoc.Service
	// Servizi per chi approva, vulnerabilità e gate, test, modelli di change e agenda: se mancano
	// (server senza il modulo) il passo relativo si salta.
	Approvals *approval.Service
	Dso       *devsecops.Service
	Tm        *testmgmt.Service
	Sec       *sectest.Service
	Cab       *changemodel.Service
	Gov       *governance.Service
}

// Item è una voce dell'anteprima: ciò che il modello ha creato (New) o trovato già presente.
type Item struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Name   string `json:"name"`
	New    bool   `json:"new"`
	Detail int    `json:"detail,omitempty"`
}

// Result dice cosa ha fatto il modello.
type Result struct {
	Items []Item `json:"items"`
	// Skipped: processi lasciati com'erano perché hanno una bozza aperta.
	Skipped []string `json:"skipped,omitempty"`
}

func (r *Result) add(kind, key, name string, isNew bool, detail ...int) {
	it := Item{Kind: kind, Key: key, Name: name, New: isNew}
	if len(detail) > 0 {
		it.Detail = detail[0]
	}
	r.Items = append(r.Items, it)
}

func readFile(name string) ([]byte, error) { return starters.ReadFile("starter/" + name) }

func exists(ctx context.Context, tx pgx.Tx, sql string, args ...any) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, sql, args...).Scan(&ok)
	return ok, err
}

// Apply porta il modello nell'organizzazione. Va eseguito dopo le Provision dei moduli e dopo il modello
// snello (reviews.ApplyLean), di cui riusa i tipi di valutazione e le regole sui work package.
func Apply(ctx context.Context, tx pgx.Tx, d Deps, adminMemberID string) (*Result, error) {
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	res := &Result{}
	steps := []func() error{
		func() error { return applyFields(ctx, tx, d, actor, res) },
		func() error { return applyCriticality(ctx, tx, res) },
		func() error { return applyRequirements(ctx, tx, d, actor, res) },
		func() error { return applyReviews(ctx, tx, d, actor, res) },
		func() error { return applyPlans(ctx, tx, d, actor, res) },
		func() error { return applyProcesses(ctx, tx, d, actor, res) },
		func() error { return applyDocumentPlan(ctx, tx, d, actor, res) },
		func() error { return applyApprovals(ctx, tx, d, actor, res) },
		func() error { return applyVulnerabilities(ctx, tx, d, actor, res) },
		func() error { return applyTests(ctx, tx, d, actor, res) },
		func() error { return applyWaiverClasses(ctx, tx, actor, res) },
		func() error { return applyChangeModels(ctx, tx, d, actor, res) },
		func() error { return applyAgenda(ctx, tx, d, actor, res) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// ---------------------------------------------------------------------
// Campi

// interventionRenames: le opzioni di sistema del tipo di intervento si rinominano, senza aggiungerne di nuove.
var interventionRenames = [][2]string{
	{"Nuovo", "Prodotto nuovo"},
	{"Evolutivo maggiore", "Cambio maggiore"},
	{"Evolutivo minore", "Cambio minore"},
}

func applyFields(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	// Il tipo di intervento: si rinominano le opzioni di sistema, solo se ci sono ancora con il nome di partenza.
	renamed := 0
	for _, r := range interventionRenames {
		tag, err := tx.Exec(ctx, `update options o set name = $2 from field_defs f
			where f.key = 'tipo_intervento' and o.option_set_id = f.option_set_id and o.name = $1
			  and not exists (select 1 from options x where x.option_set_id = f.option_set_id and lower(x.name) = lower($2))`, r[0], r[1])
		if err != nil {
			return err
		}
		renamed += int(tag.RowsAffected())
	}
	if ok, err := exists(ctx, tx, `select exists (select 1 from field_defs where key = 'tipo_intervento')`); err != nil {
		return err
	} else if ok {
		res.add("field", "tipo_intervento", "Tipo di intervento", renamed > 0)
	}
	raw, err := readFile("campi.json")
	if err != nil {
		return err
	}
	fb, err := engine.ParseFieldsBundle(raw)
	if err != nil {
		return err
	}
	// Si creano solo i campi che mancano: quelli che l'organizzazione ha già (anche rinominati) non si toccano.
	todo := *fb
	todo.Fields = nil
	for _, f := range fb.Fields {
		ok, err := exists(ctx, tx, `select exists (select 1 from field_defs where key = $1)`, f.Key)
		if err != nil {
			return err
		}
		res.add("field", f.Key, f.Name, !ok)
		if !ok {
			todo.Fields = append(todo.Fields, f)
		}
	}
	if len(todo.Fields) == 0 {
		return nil
	}
	if _, err := d.Eng.ImportFields(ctx, tx, actor, &todo); err != nil {
		return fmt.Errorf("campi del processo regolato: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------
// Criticità delle applicazioni: quattro etichette d'esempio sui valori di sistema

var criticalityLabels = []struct{ value, label string }{
	{"low", "Marginale"}, {"medium", "Rilevante"}, {"high", "Importante"}, {"critical", "Vitale"},
}

func applyCriticality(ctx context.Context, tx pgx.Tx, res *Result) error {
	ok, err := exists(ctx, tx, `select exists (select 1 from criticality_labels)`)
	if err != nil {
		return err
	}
	if !ok {
		for i, c := range criticalityLabels {
			if _, err := tx.Exec(ctx, `insert into criticality_labels (tenant_id, system_value, label, ordinal) values (app_tenant(), $1, $2, $3)
				on conflict (tenant_id, system_value) do nothing`, c.value, c.label, i); err != nil {
				return err
			}
		}
	}
	res.add("setting", "criticita_etichette", "Nomi della criticità delle applicazioni", !ok, len(criticalityLabels))
	return nil
}

// ---------------------------------------------------------------------
// Requisiti: catalogo d'esempio e responsabile che segue il team del catalogo

func applyRequirements(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	raw, err := readFile("requisiti.json")
	if err != nil {
		return err
	}
	p, err := requirements.ParsePackage(raw)
	if err != nil {
		return err
	}
	var def struct {
		Name  string            `json:"name"`
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(p.Catalogs[0].Definition, &def); err != nil {
		return err
	}
	has, err := exists(ctx, tx, `select exists (select 1 from requirement_catalogs where key = $1)`, CatalogKey)
	if err != nil {
		return err
	}
	res.add("catalog", CatalogKey, def.Name, !has, len(def.Items))
	if has {
		return nil
	}
	// Impostazioni e catalogo si portano insieme, una volta sola: chi ha già un catalogo suo non li cambia.
	if _, err := d.Req.Import(ctx, tx, actor, p, true); err != nil {
		return fmt.Errorf("requisiti del processo regolato: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------
// Valutazioni: team, questionari, tipi e regole sul processo del progetto

func applyReviews(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	raw, err := readFile("valutazioni.json")
	if err != nil {
		return err
	}
	p, err := reviews.ParsePackage(raw)
	if err != nil {
		return err
	}
	todo := *p
	todo.Teams, todo.Templates, todo.Types = nil, nil, nil
	// Team, questionari e tipi che ci sono già non si toccano.
	for _, t := range p.Teams {
		if ok, err := exists(ctx, tx, `select exists (select 1 from review_teams where key = $1)`, t.Key); err != nil {
			return err
		} else if !ok {
			todo.Teams = append(todo.Teams, t)
		}
	}
	for _, t := range p.Templates {
		if ok, err := exists(ctx, tx, `select exists (select 1 from questionnaire_templates where key = $1)`, t.Key); err != nil {
			return err
		} else if !ok {
			todo.Templates = append(todo.Templates, t)
		}
	}
	for _, t := range p.Types {
		ok, err := exists(ctx, tx, `select exists (select 1 from review_types where key = $1)`, t.Key)
		if err != nil {
			return err
		}
		res.add("review_type", t.Key, t.Name, !ok)
		if !ok {
			todo.Types = append(todo.Types, t)
		}
	}
	ir, err := d.Reviews.Import(ctx, tx, actor, &todo, true)
	if err != nil {
		return fmt.Errorf("questionari del processo regolato: %w", err)
	}
	res.Skipped = append(res.Skipped, ir.Skipped...)
	return nil
}

// ---------------------------------------------------------------------
// Modelli di piano: cascata a sette fasi (predefinito) e correttiva

type planTemplateFile struct {
	Key         string                   `json:"key"`
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Phases      []projects.TemplatePhase `json:"phases"`
}

func applyPlans(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	raw, err := readFile("modelli_piano.json")
	if err != nil {
		return err
	}
	var list []planTemplateFile
	if err := json.Unmarshal(raw, &list); err != nil {
		return err
	}
	for _, t := range list {
		ok, err := exists(ctx, tx, `select exists (select 1 from plan_templates where key = $1)`, t.Key)
		if err != nil {
			return err
		}
		res.add("plan_template", t.Key, t.Name, !ok, len(t.Phases))
		if ok {
			continue
		}
		if _, err := d.Proj.SavePlanTemplate(ctx, tx, actor, projects.PlanTemplate{Key: t.Key, Name: t.Name, Description: t.Description, Phases: t.Phases}); err != nil {
			return fmt.Errorf("modello di piano %s: %w", t.Key, err)
		}
	}
	// Il modello predefinito dell'organizzazione diventa la cascata, ma solo se nessuno ha scelto un altro
	// predefinito (quello di sistema è «mixed»).
	st, err := projects.GetSettings(ctx, tx)
	if err != nil {
		return err
	}
	isNew := st.DefaultTemplate == "mixed"
	if isNew {
		dt := CascadeTemplate
		if _, err := d.Proj.SaveSettings(ctx, tx, actor, projects.SettingsInput{DefaultTemplate: &dt}); err != nil {
			return err
		}
	}
	res.add("setting", "modello_piano_predefinito", "Modello di piano predefinito: cascata a sette fasi", isNew)
	return nil
}

// ---------------------------------------------------------------------
// Processi: la variante correttiva del progetto

func applyProcesses(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	raw, err := readFile("project_correttiva.json")
	if err != nil {
		return err
	}
	b, err := engine.ParseBundle(raw)
	if err != nil {
		return fmt.Errorf("project_correttiva.json: %w", err)
	}
	ok, err := exists(ctx, tx, `select exists (select 1 from process_definitions where key = $1)`, b.Key)
	if err != nil {
		return err
	}
	res.add("process", b.Key, b.Name, !ok)
	if ok {
		return nil
	}
	if _, problems, err := d.Eng.Import(ctx, tx, actor, b, true); err != nil {
		return fmt.Errorf("processo %s: %w %v", b.Key, err, problems)
	}
	return nil
}

// ---------------------------------------------------------------------
// Piano documentale per dimensione

func applyDocumentPlan(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	raw, err := readFile("piano_documentale.json")
	if err != nil {
		return err
	}
	var file pianodoc.Package
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return fmt.Errorf("piano_documentale.json: %w", err)
	}
	// Si aggiungono solo le righe che mancano. Save archivia le righe che non sono nell'elenco, quindi si
	// rimanda l'elenco intero: le righe già presenti (anche archiviate) con la loro versione, le nuove in coda.
	// Le pagine dei documenti nascono nel primo spazio di documentazione: un'organizzazione nuova non ne ha, e senza
	// spazio il piano non crea documenti e il cancello non li controlla. Se manca, il modello ne crea uno.
	created, err := d.Pdoc.EnsureSpace(ctx, tx, actor, "PROG", "Documenti dei progetti")
	if err != nil {
		return fmt.Errorf("spazio dei documenti: %w", err)
	}
	res.add("space", "PROG", "Documenti dei progetti", created)
	cur, err := d.Pdoc.Config(ctx, tx, actor)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, r := range cur.Rows {
		have[r.Key] = true
	}
	rows := cur.Rows
	added := 0
	for _, r := range file.Rows {
		res.add("document_plan", r.Key, r.Name, !have[r.Key])
		if !have[r.Key] {
			rows = append(rows, r)
			added++
		}
	}
	if added == 0 {
		return nil
	}
	in := pianodoc.Package{Rows: rows}
	// Con il piano ancora vuoto il cancello blocca (predefinito) e lo spazio è il primo di documentazione.
	if _, err := d.Pdoc.Save(ctx, tx, actor, in); err != nil {
		return fmt.Errorf("piano documentale: %w", err)
	}
	return nil
}
