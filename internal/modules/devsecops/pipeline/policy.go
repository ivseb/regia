package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Politica centrale della pipeline: quali controlli sono
// obbligatori, e in quale modalità (off, warn, block), per ogni classe di applicazione. La
// classe dipende da criticità, funzione critica DORA, classificazione dei dati ed esposizione
// dell'applicazione. La definizione è un documento JSON versionato (tabelle pipeline_policy e
// pipeline_policy_versions, migrazione 0034): ogni salvataggio con una definizione diversa è
// una nuova versione. Si modifica da Configurazione → DevSecOps → Politica della pipeline.

// PolicyFormat identifica il formato della definizione.
const PolicyFormat = "regia.pipeline-policy/v1"

// Modalità di un controllo, dalla più debole alla più forte.
var modeRank = map[string]int{"off": 0, "warn": 1, "block": 2}

// Control è un controllo del catalogo della politica. Aliases sono i nomi con cui le pipeline
// lo riportano nei check_runs (es. il controllo «sast» arriva come «semgrep» o «codeql»).
type Control struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Help    string   `json:"help,omitempty"`
	Aliases []string `json:"aliases,omitempty"`
}

// Class è una classe di applicazione. Le condizioni sono in AND tra loro; dentro una
// condizione i valori sono in OR; una condizione vuota vale per tutte le applicazioni. La
// prima classe che corrisponde decide.
type Class struct {
	Key              string            `json:"key"`
	Name             string            `json:"name"`
	Criticality      []string          `json:"criticality,omitempty"`
	CriticalFunction string            `json:"critical_function,omitempty"` // "" | yes | no
	Data             []string          `json:"data,omitempty"`
	Exposure         []string          `json:"exposure,omitempty"`
	Modes            map[string]string `json:"modes"`
}

// PolicyDef è la definizione di una versione della politica.
type PolicyDef struct {
	Format string `json:"format"`
	// ExposureField è la chiave del campo personalizzato dell'applicazione con l'esposizione
	// (es. «interna», «internet»); vuoto = l'esposizione non è una condizione.
	ExposureField string    `json:"exposure_field,omitempty"`
	Controls      []Control `json:"controls"`
	Classes       []Class   `json:"classes"`
	// Fallback vale per le applicazioni che nessuna classe riconosce.
	Fallback Class `json:"fallback"`
}

var (
	keyRe     = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	classKey  = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	critLevel = []string{"low", "medium", "high", "critical"}
)

// DefaultPolicy è la politica di partenza proposta nell'editor: valori ragionevoli, che ogni
// organizzazione adatta.
func DefaultPolicy() PolicyDef {
	return PolicyDef{
		Format: PolicyFormat,
		Controls: []Control{
			{Key: "test", Name: "Test automatici", Help: "Esegue i test dell'applicazione a ogni modifica.", Aliases: []string{"tests", "unit", "unit_tests"}},
			{Key: "lint", Name: "Qualità del codice", Help: "Controlli di stile e qualità statica.", Aliases: []string{"linter", "format"}},
			{Key: "secrets", Name: "Segreti nel codice", Help: "Cerca chiavi e password committate per errore.", Aliases: []string{"secret_scan", "gitleaks"}},
			{Key: "dependencies", Name: "Dipendenze vulnerabili", Help: "Analisi delle dipendenze (SCA) e delle CVE note.", Aliases: []string{"cves", "sca", "dependency_scan", "grype", "osv"}},
			{Key: "sast", Name: "Analisi statica della sicurezza", Help: "SAST sul codice sorgente.", Aliases: []string{"semgrep", "codeql", "sonar"}},
			{Key: "image", Name: "Immagine del container", Help: "Scansione dell'immagine prima della pubblicazione.", Aliases: []string{"container", "trivy"}},
		},
		Classes: []Class{
			{Key: "critical_function", Name: "Funzione critica DORA", CriticalFunction: "yes",
				Modes: map[string]string{"test": "block", "lint": "warn", "secrets": "block", "dependencies": "block", "sast": "block", "image": "block"}},
			{Key: "high_criticality", Name: "Criticità alta", Criticality: []string{"high", "critical"},
				Modes: map[string]string{"test": "block", "lint": "warn", "secrets": "block", "dependencies": "block", "sast": "warn", "image": "warn"}},
		},
		Fallback: Class{Key: "others", Name: "Tutte le altre",
			Modes: map[string]string{"test": "warn", "lint": "warn", "secrets": "block", "dependencies": "warn", "sast": "off", "image": "off"}},
	}
}

// DefaultPolicyIn è la politica di partenza con nomi e spiegazioni nella lingua indicata.
func DefaultPolicyIn(lang string) PolicyDef {
	d := DefaultPolicy()
	return *d.in(lang)
}

// PolicyProblem è un errore di validazione, con il punto della definizione.
type PolicyProblem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func cleanList(in []string, lower bool) []string {
	out := []string{}
	for _, v := range in {
		v = core.Clip(v, 80)
		if lower {
			v = strings.ToLower(v)
		}
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// Normalize pulisce la definizione e restituisce i problemi trovati (vuoto = valida). Ogni
// classe ha una modalità per ogni controllo (assente = off).
func (d *PolicyDef) Normalize() []PolicyProblem {
	n := &policyNormalizer{keys: map[string]bool{}}
	d.Format = PolicyFormat
	d.ExposureField = strings.TrimSpace(d.ExposureField)
	if len(d.Controls) == 0 || len(d.Controls) > 30 {
		n.add("controls", "servono da 1 a 30 controlli")
	}
	n.controls(d.Controls)
	if d.ExposureField != "" && !keyRe.MatchString(d.ExposureField) {
		n.add("exposure_field", "chiave del campo non valida")
	}
	if len(d.Classes) > 12 {
		n.add("classes", "al massimo 12 classi")
	}
	seen := map[string]bool{}
	for i := range d.Classes {
		n.class(&d.Classes[i], fmt.Sprintf("classes[%d]", i), false)
		if seen[d.Classes[i].Key] {
			n.add(fmt.Sprintf("classes[%d].key", i), "la chiave %q è ripetuta", d.Classes[i].Key)
		}
		seen[d.Classes[i].Key] = true
	}
	if d.Fallback.Key == "" {
		d.Fallback.Key = "others"
	}
	if d.Fallback.Name == "" {
		d.Fallback.Name = "Tutte le altre"
	}
	n.class(&d.Fallback, "fallback", true)
	if seen[d.Fallback.Key] {
		n.add("fallback.key", "la chiave %q è già di una classe", d.Fallback.Key)
	}
	return n.ps
}

// policyNormalizer accumula i problemi e le chiavi dei controlli valide mentre si normalizza.
type policyNormalizer struct {
	ps   []PolicyProblem
	keys map[string]bool
}

func (n *policyNormalizer) add(path, msg string, a ...any) {
	n.ps = append(n.ps, PolicyProblem{Path: path, Message: fmt.Sprintf(msg, a...)})
}

func (n *policyNormalizer) controls(controls []Control) {
	names := map[string]string{} // nome di un controllo (chiave o alias) → controllo
	for i := range controls {
		n.control(&controls[i], i, names)
	}
}

func (n *policyNormalizer) control(c *Control, i int, names map[string]string) {
	keys := n.keys
	c.Key, c.Name, c.Help = strings.ToLower(strings.TrimSpace(c.Key)), core.Clip(c.Name, 80), core.Clip(c.Help, 300)
	w := fmt.Sprintf("controls[%d]", i)
	switch {
	case !keyRe.MatchString(c.Key):
		n.add(w+".key", "la chiave va da 1 a 40 caratteri: lettere minuscole, cifre e «_», cominciando da una lettera")
		return
	case keys[c.Key]:
		n.add(w+".key", "la chiave %q è ripetuta", c.Key)
		return
	case c.Name == "":
		n.add(w+".name", "serve il nome")
	}
	keys[c.Key] = true
	c.Aliases = cleanList(c.Aliases, true)
	if len(c.Aliases) > 12 {
		n.add(w+".aliases", "al massimo 12 nomi alternativi")
	}
	for _, name := range append([]string{c.Key}, c.Aliases...) {
		if prev, ok := names[name]; ok && prev != c.Key {
			n.add(w+".aliases", "il nome %q è già di %q", name, prev)
		}
		names[name] = c.Key
	}
}

func (n *policyNormalizer) class(c *Class, w string, fallback bool) {
	keys := n.keys
	c.Key, c.Name = strings.ToLower(strings.TrimSpace(c.Key)), core.Clip(c.Name, 80)
	if !classKey.MatchString(c.Key) {
		n.add(w+".key", "la chiave della classe non è valida")
	}
	if c.Name == "" {
		n.add(w+".name", "serve il nome della classe")
	}
	if fallback {
		c.Criticality, c.CriticalFunction, c.Data, c.Exposure = nil, "", nil, nil
	} else {
		n.classConditions(c, w)
	}
	modes := map[string]string{}
	for k, m := range c.Modes {
		if !keys[k] {
			n.add(w+".modes."+k, "controllo sconosciuto")
			continue
		}
		if _, ok := modeRank[m]; !ok {
			n.add(w+".modes."+k, "modalità non ammessa (off, warn, block)")
			continue
		}
		modes[k] = m
	}
	for k := range keys {
		if modes[k] == "" {
			modes[k] = "off"
		}
	}
	c.Modes = modes
}

// classConditions pulisce le condizioni con cui una classe riconosce un'applicazione.
func (n *policyNormalizer) classConditions(c *Class, w string) {
	c.Criticality = cleanList(c.Criticality, true)
	for _, v := range c.Criticality {
		if !slices.Contains(critLevel, v) {
			n.add(w+".criticality", "criticità sconosciuta: %q", v)
		}
	}
	switch c.CriticalFunction = strings.ToLower(strings.TrimSpace(c.CriticalFunction)); c.CriticalFunction {
	case "", "yes", "no":
	default:
		n.add(w+".critical_function", "ammessi yes, no o vuoto")
	}
	c.Data, c.Exposure = cleanList(c.Data, true), cleanList(c.Exposure, true)
	if len(c.Data) > 20 || len(c.Exposure) > 20 {
		n.add(w, "al massimo 20 valori per condizione")
	}
}

// canonical è la forma con cui si confrontano due definizioni.
func (d *PolicyDef) canonical() []byte {
	b, _ := json.Marshal(d)
	return b
}

// controlIndex traduce il nome di un controllo riportato da una pipeline (chiave o alias)
// nella chiave del controllo del catalogo.
func (d *PolicyDef) controlIndex() map[string]string {
	idx := map[string]string{}
	for _, c := range d.Controls {
		for _, a := range c.Aliases {
			idx[a] = c.Key
		}
	}
	for _, c := range d.Controls {
		idx[c.Key] = c.Key
	}
	return idx
}

// AppAttrs sono gli attributi dell'applicazione che decidono la classe.
type AppAttrs struct {
	Criticality      string
	CriticalFunction bool
	Data             string
	Exposure         string
}

func has(list []string, v string) bool { return slices.Contains(list, strings.ToLower(v)) }

// hasData: la classificazione dei dati dell'applicazione è nell'elenco, intera o per uno dei suoi
// tipi (con la scelta guidata un'applicazione ha «personal, financial»). Anche le voci dell'elenco si
// leggono come tipi: una politica scritta con le parole italiane («personali») vale sui codici salvati.
func hasData(list []string, v string) bool {
	if has(list, v) {
		return true
	}
	kinds, _ := architecture.ParseDataKinds(v)
	for _, l := range list {
		want, _ := architecture.ParseDataKinds(l)
		if slices.ContainsFunc(kinds, func(k string) bool { return slices.Contains(want, k) || strings.EqualFold(k, l) }) {
			return true
		}
	}
	return false
}

// ClassOf restituisce la classe di un'applicazione: la prima che corrisponde, altrimenti la
// classe di ripiego.
func (d *PolicyDef) ClassOf(a AppAttrs) *Class {
	for i := range d.Classes {
		c := &d.Classes[i]
		if len(c.Criticality) > 0 && !has(c.Criticality, a.Criticality) {
			continue
		}
		if c.CriticalFunction == "yes" && !a.CriticalFunction || c.CriticalFunction == "no" && a.CriticalFunction {
			continue
		}
		if len(c.Data) > 0 && !hasData(c.Data, a.Data) {
			continue
		}
		if len(c.Exposure) > 0 && !has(c.Exposure, a.Exposure) {
			continue
		}
		return c
	}
	return &d.Fallback
}

// ---------------------------------------------------------------------------
// Versioni

// PolicyVersion è una versione nello storico.
type PolicyVersion struct {
	Version   int        `json:"version"`
	Note      string     `json:"note"`
	CreatedAt time.Time  `json:"created_at"`
	CreatedBy *string    `json:"created_by"`
	Def       *PolicyDef `json:"definition,omitempty"`
}

// PolicyState è la politica corrente con lo storico e ciò che serve a modificarla.
type PolicyState struct {
	Configured bool                 `json:"configured"` // false: nessuna versione salvata, la definizione è quella di partenza
	Version    int                  `json:"version"`
	Definition PolicyDef            `json:"definition"`
	Versions   []PolicyVersion      `json:"versions"`
	Observed   Observed             `json:"observed"`
	CanEdit    bool                 `json:"can_edit"`
	Fields     []deploy.FieldOption `json:"fields"`
}

// Observed sono i valori che compaiono davvero nel catalogo e nei check_runs: suggeriscono
// i valori delle condizioni e i nomi dei controlli.
type Observed struct {
	Data     []string `json:"data"`
	Exposure []string `json:"exposure"`
	Checks   []string `json:"checks"`
}

// LoadPolicy legge la politica corrente (nil se non ne è stata salvata nessuna).
func LoadPolicy(ctx context.Context, tx pgx.Tx) (*PolicyDef, int, error) {
	cur, err := pipelinesql.New(tx).PolicyCurrent(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	var d PolicyDef
	if err := json.Unmarshal(cur.Definition, &d); err != nil {
		return nil, 0, err
	}
	return &d, int(cur.CurrentVersion), nil
}

// Policy restituisce la politica corrente (o quella di partenza) con lo storico.
func (s *Service) Policy(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*PolicyState, error) {
	return s.PolicyState(ctx, tx, actor, true)
}

// PolicyState restituisce la politica corrente (o quella di partenza se non ne è mai stata salvata
// una) con i campi selezionabili e i dati osservati; lo storico delle versioni solo se history.
// Lo legge chi ha il permesso di lettura o può configurare.
func (s *Service) PolicyState(ctx context.Context, tx pgx.Tx, actor engine.Actor, history bool) (*PolicyState, error) {
	if !actor.Has(core.PermRead) && !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	st := &PolicyState{CanEdit: core.CanConfigure(actor), Versions: []PolicyVersion{}}
	def, v, err := LoadPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	if def == nil {
		d := DefaultPolicyIn(i18n.Lang(ctx))
		def = &d
	} else {
		st.Configured, st.Version = true, v
	}
	st.Definition = *def
	if history {
		if st.Versions, err = s.PolicyVersions(ctx, tx, actor, nil); err != nil {
			return nil, err
		}
	}
	if st.Observed, err = observed(ctx, tx, def.ExposureField); err != nil {
		return nil, err
	}
	fields, err := pipelinesql.New(tx).PolicyFieldOptions(ctx)
	if err != nil {
		return nil, err
	}
	st.Fields = make([]deploy.FieldOption, len(fields))
	for i, f := range fields {
		st.Fields[i] = deploy.FieldOption{Key: f.Key, Name: f.Name}
	}
	return st, nil
}

// PolicyVersions evita di ricalcolare il catalogo quando si sfoglia lo storico.
func (s *Service) PolicyVersions(ctx context.Context, tx pgx.Tx, actor engine.Actor, page *core.HistoryPage) ([]PolicyVersion, error) {
	if !actor.Has(core.PermRead) && !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if err := page.Count(ctx, tx, "from pipeline_policy_versions"); err != nil {
		return nil, err
	}
	// Testuale: limite e scostamento arrivano da HistoryPage.window, che compone il frammento a runtime.
	rows, err := tx.Query(ctx, `select v.version, v.note, v.created_at, m.display_name from pipeline_policy_versions v
		left join members m on m.tenant_id = v.tenant_id and m.id = v.created_by order by v.version desc`+page.Window(" limit 100"))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PolicyVersion, error) {
		var pv PolicyVersion
		err := r.Scan(&pv.Version, &pv.Note, &pv.CreatedAt, &pv.CreatedBy)
		return pv, err
	})
}

func observed(ctx context.Context, tx pgx.Tx, exposureField string) (Observed, error) {
	o := Observed{Data: []string{}, Exposure: []string{}, Checks: []string{}}
	q := pipelinesql.New(tx)
	var err error
	if o.Data, err = q.PolicyObservedData(ctx); err != nil {
		return o, err
	}
	if exposureField != "" {
		if o.Exposure, err = q.PolicyObservedExposure(ctx, exposureField); err != nil {
			return o, err
		}
	}
	o.Checks, err = q.PolicyObservedChecks(ctx)
	return o, err
}

// PolicyInput è un salvataggio della politica.
type PolicyInput struct {
	Definition PolicyDef `json:"definition"`
	Note       string    `json:"note"`
}

// ValidationError porta i problemi di una definizione.
type ValidationError struct{ Problems []PolicyProblem }

// Error riassume l'errore con il primo problema della definizione.
func (e *ValidationError) Error() string {
	if len(e.Problems) == 0 {
		return "politica non valida"
	}
	return "politica non valida: " + e.Problems[0].Path + ": " + e.Problems[0].Message
}

// checkExposureField verifica che il campo dell'esposizione esista.
func checkExposureField(ctx context.Context, tx pgx.Tx, def *PolicyDef) error {
	if def.ExposureField == "" {
		return nil
	}
	ok, err := pipelinesql.New(tx).PolicyFieldExists(ctx, def.ExposureField)
	if err != nil {
		return err
	}
	if !ok {
		return engine.NotFound("exposure_field", "field", "campo personalizzato inesistente: %s", def.ExposureField)
	}
	return nil
}

// SavePolicy salva una nuova versione se la definizione è diversa dalla corrente.
func (s *Service) SavePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, in PolicyInput) (*PolicyState, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	def := in.Definition
	if ps := def.Normalize(); len(ps) > 0 {
		return nil, &ValidationError{Problems: ps}
	}
	if err := checkExposureField(ctx, tx, &def); err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "pipeline-policy"); err != nil {
		return nil, err
	}
	cur, v, err := LoadPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	if cur == nil || !bytes.Equal(cur.canonical(), def.canonical()) {
		raw, _ := json.Marshal(def)
		v++
		q := pipelinesql.New(tx)
		if err := q.PolicyVersionAdd(ctx, pipelinesql.PolicyVersionAddParams{Version: int32(v), Definition: raw, Note: core.Clip(in.Note, 500), CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return nil, err
		}
		if err := q.PolicyCurrentSet(ctx, int32(v)); err != nil {
			return nil, err
		}
		if err := core.AuditEvent(ctx, tx, actor, "devsecops.policy.save", "pipeline_policy", "", map[string]any{"version": v, "controls": len(def.Controls), "classes": len(def.Classes) + 1}); err != nil {
			return nil, err
		}
	}
	return s.Policy(ctx, tx, actor)
}

// PolicyVersionOf legge una versione dello storico.
func (s *Service) PolicyVersionOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, n int) (*PolicyVersion, error) {
	if !actor.Has(core.PermRead) && !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	num, err := sqlval.Int32(n)
	if err != nil {
		return nil, err
	}
	row, err := pipelinesql.New(tx).PolicyVersionGet(ctx, num)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v := PolicyVersion{Version: int(row.Version), Note: row.Note, CreatedAt: row.CreatedAt, CreatedBy: row.DisplayName, Def: &PolicyDef{}}
	return &v, json.Unmarshal(row.Definition, v.Def)
}
