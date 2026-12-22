package requirements

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/strictjson"
)

// Cataloghi di requisiti: voci con testo, categoria e criterio di
// verifica, e baseline per classe di applicazione decise da una condizione (per esempio
// "criticita: alta, critica" → baseline di sicurezza alta). Ogni catalogo è versionato
// come i modelli di questionario: una bozza, una versione corrente, le pubblicate immutabili.
// I requisiti creati da una voce ricordano catalogo, versione e baseline.

// Definition è il contenuto di una versione del catalogo.
type Definition struct {
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Items       []Item     `json:"items"`
	Baselines   []Baseline `json:"baselines"`
}

// Item è una voce del catalogo.
type Item struct {
	Key          string       `json:"key"`
	Title        string       `json:"title"`
	Text         string       `json:"text,omitempty"`
	Category     string       `json:"category,omitempty"`
	Verification Verification `json:"verification"`
	// Regulatory: requisiti normativi a cui la voce risponde, come "chiave:riferimento"
	// (es. "dora:Art. 9", "iso27001:A.8.24"). La verifica del requisito nato dalla voce vale
	// come evidenza dei controlli che coprono quei requisiti (modulo grc).
	Regulatory []string `json:"regulatory,omitempty"`
}

// Verification è il criterio di verifica di una voce: chi verifica e come.
type Verification struct {
	Method    string `json:"method"`              // manual | evidence
	Check     string `json:"check,omitempty"`     // controllo automatico (devsecops.md §3.5), per method = evidence
	Criterion string `json:"criterion,omitempty"` // come si verifica, in parole
	Team      string `json:"team,omitempty"`      // chiave del team valutatore che verifica
	Role      string `json:"role,omitempty"`      // oppure: ruolo sulla richiesta o sull'impatto
}

// Baseline è un insieme di voci che si applica quando la condizione è vera: sui fatti di
// ogni impatto (scope application) o della richiesta (scope project). Vuota = sempre.
type Baseline struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Scope       string   `json:"scope"` // application | project
	When        string   `json:"when,omitempty"`
	Items       []string `json:"items"`
}

var (
	keyRe     = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	itemKeyRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,31}$`)
	checkRe   = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,62}$`)
	// regRe: riferimento normativo "chiave:riferimento" (modulo grc, grc_requirement_links). Il
	// riferimento può contenere i due punti («Circolare 285: Parte I»): la chiave finisce al primo.
	regRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}:[^\s:][^\r\n]{0,63}$`)
)

// InvalidDefinition riporta i problemi di una definizione non valida.
type InvalidDefinition struct{ Problems []engine.Problem }

func (e *InvalidDefinition) Error() string {
	for _, p := range e.Problems {
		if p.Level == "error" {
			return "catalogo di requisiti non valido: " + p.Path + ": " + p.Msg
		}
	}
	return "catalogo di requisiti non valido"
}

// DecodeDefinition legge una definizione rifiutando i campi sconosciuti.
func DecodeDefinition(raw []byte) (*Definition, error) {
	d := &Definition{}
	if err := strictjson.Unmarshal(raw, d); err != nil {
		return nil, engine.InvalidValue("definition", "JSON non valido: %v", err)
	}
	return d, nil
}

func (v Verification) validate(path string, add func(path, msg string)) {
	switch v.Method {
	case "manual", "evidence", "pentest", "audit":
	default:
		add(path+".method", "metodo di verifica non ammesso (manual, evidence, pentest, audit)")
	}
	if v.Method == "evidence" && !checkRe.MatchString(v.Check) {
		add(path+".check", "per la verifica da evidenza indica la chiave del controllo (es. sca_block)")
	}
	if v.Method != "evidence" && v.Check != "" {
		add(path+".check", "il controllo vale solo per la verifica da evidenza")
	}
	if (v.Team == "") == (v.Role == "") {
		add(path, "indica chi verifica: un team valutatore (team) oppure un ruolo (role)")
	}
	if len(v.Criterion) > 2000 {
		add(path+".criterion", "criterio troppo lungo (massimo 2000 caratteri)")
	}
}

// Validate controlla la definizione senza il database.
func (d *Definition) Validate() []engine.Problem {
	ps := []engine.Problem{}
	add := func(path, msg string) { ps = append(ps, engine.Problem{Level: "error", Path: path, Msg: msg}) }
	if strings.TrimSpace(d.Name) == "" {
		add("name", "il nome del catalogo è obbligatorio")
	}
	if len(d.Items) == 0 {
		add("items", "il catalogo non ha voci")
	}
	seen := d.validateItems(add)
	d.validateBaselines(add, seen)
	return ps
}

// validateItems controlla le voci del catalogo e restituisce le loro chiavi (in maiuscolo), per i riferimenti delle baseline.
func (d *Definition) validateItems(add func(path, msg string)) map[string]bool {
	seen := map[string]bool{}
	for i, it := range d.Items {
		p := fmt.Sprintf("items[%d]", i)
		if !itemKeyRe.MatchString(it.Key) {
			add(p+".key", "chiave non valida (lettere, cifre, - _ ., al massimo 32)")
		} else if seen[strings.ToUpper(it.Key)] {
			add(p+".key", fmt.Sprintf("chiave %q ripetuta", it.Key))
		}
		seen[strings.ToUpper(it.Key)] = true
		if t := strings.TrimSpace(it.Title); t == "" || len(t) > 500 {
			add(p+".title", "titolo obbligatorio (massimo 500 caratteri)")
		}
		if len(it.Text) > 10000 {
			add(p+".text", "testo troppo lungo (massimo 10000 caratteri)")
		}
		it.Verification.validate(p+".verification", add)
		for j, ref := range it.Regulatory {
			if !regRe.MatchString(ref) {
				add(fmt.Sprintf("%s.regulatory[%d]", p, j), "riferimento normativo non valido: chiave:riferimento (es. dora:Art. 9)")
			}
		}
	}
	return seen
}

// validateBaselines controlla le baseline e che le loro voci esistano nel catalogo.
func (d *Definition) validateBaselines(add func(path, msg string), seen map[string]bool) {
	bseen := map[string]bool{}
	for i, b := range d.Baselines {
		p := fmt.Sprintf("baselines[%d]", i)
		if !keyRe.MatchString(b.Key) {
			add(p+".key", "chiave non valida (minuscole, cifre e _)")
		} else if bseen[b.Key] {
			add(p+".key", fmt.Sprintf("chiave %q ripetuta", b.Key))
		}
		bseen[b.Key] = true
		if strings.TrimSpace(b.Name) == "" {
			add(p+".name", "il nome della baseline è obbligatorio")
		}
		if b.Scope != "application" && b.Scope != "project" {
			add(p+".scope", "ambito non ammesso (application, project)")
		}
		if b.When != "" {
			if _, err := engine.ParseCondition(b.When); err != nil {
				add(p+".when", "condizione non valida: "+err.Error())
			}
		}
		if len(b.Items) == 0 {
			add(p+".items", "la baseline non ha voci")
		}
		for j, k := range b.Items {
			if !seen[strings.ToUpper(k)] {
				add(fmt.Sprintf("%s.items[%d]", p, j), fmt.Sprintf("voce %q inesistente nel catalogo", k))
			}
		}
	}
}

// checkRefs controlla i riferimenti ai dati del tenant: team valutatori e ruoli.
func (d *Definition) checkRefs(ctx context.Context, tx pgx.Tx) ([]engine.Problem, error) {
	ps := []engine.Problem{}
	q := reqsql.New(tx)
	for i, it := range d.Items {
		p := fmt.Sprintf("items[%d].verification", i)
		if it.Verification.Team != "" {
			ok, err := q.VerifierTeamExists(ctx, it.Verification.Team)
			if err != nil {
				return nil, err
			}
			if !ok {
				ps = append(ps, engine.Problem{Level: "error", Path: p + ".team", Msg: fmt.Sprintf("team valutatore %q inesistente", it.Verification.Team)})
			}
		}
		if it.Verification.Role != "" {
			ok, err := q.ObjectRoleExists(ctx, it.Verification.Role)
			if err != nil {
				return nil, err
			}
			if !ok {
				ps = append(ps, engine.Problem{Level: "error", Path: p + ".role", Msg: fmt.Sprintf("ruolo %q inesistente", it.Verification.Role)})
			}
		}
	}
	return ps, nil
}

func hasErrors(ps []engine.Problem) bool {
	return slices.ContainsFunc(ps, func(p engine.Problem) bool { return p.Level == "error" })
}

func (d *Definition) item(key string) *Item {
	for i := range d.Items {
		if strings.EqualFold(d.Items[i].Key, key) {
			return &d.Items[i]
		}
	}
	return nil
}

// requireAdmin: cataloghi, baseline, impostazioni e politica delle deroghe sono di
// requirements.admin (chi ha process.admin lo ha per implicazione, rbac.Expand).
func requireAdmin(ctx context.Context, tx pgx.Tx, a engine.Actor) error {
	return engine.RequireConfigure(ctx, tx, a, engine.AreaRequirements, "", "")
}

// requireCatalog: modifica e pubblica il catalogo con quella chiave. Lo fa chi ha
// requirements.admin, chi è responsabile di tutta l'area e il responsabile di quel catalogo.
func requireCatalog(ctx context.Context, tx pgx.Tx, a engine.Actor, key string) error {
	return engine.RequireConfigure(ctx, tx, a, engine.AreaRequirements, engine.KindReqCatalog, key)
}

func requireRead(a engine.Actor) error {
	if !a.Has(rbac.ElementRead) {
		return engine.ErrForbidden
	}
	return nil
}

// ---------------------------------------------------------------------------
// Versioni

// CatalogVersion è una versione di un catalogo.
type CatalogVersion struct {
	ID          string      `json:"id"`
	Key         string      `json:"key"`
	Version     int         `json:"version"`
	Status      string      `json:"status"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Definition  *Definition `json:"definition"`
	Notes       string      `json:"notes"`
	CreatedAt   time.Time   `json:"created_at"`
	PublishedAt *time.Time  `json:"published_at"`
	PublishedBy *string     `json:"published_by"`
}

// catalogVersion costruisce la versione da una riga di lettura (gli elenchi hanno le stesse colonne).
func catalogVersion(r reqsql.CatalogVersionsByKeyRow) (*CatalogVersion, error) {
	v := &CatalogVersion{ID: r.ID, Key: r.Key, Version: int(r.Version), Status: r.Status, Name: r.Name, Description: r.Description, Notes: r.Notes,
		CreatedAt: r.CreatedAt, PublishedAt: r.PublishedAt, PublishedBy: r.DisplayName, Definition: &Definition{}}
	return v, json.Unmarshal(r.Definition, v.Definition)
}

func activeCatalogs(ctx context.Context, tx pgx.Tx) ([]*CatalogVersion, error) {
	rows, err := reqsql.New(tx).ActiveCatalogVersions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*CatalogVersion, len(rows))
	for i, r := range rows {
		if out[i], err = catalogVersion(reqsql.CatalogVersionsByKeyRow(r)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func catalogsByKey(ctx context.Context, tx pgx.Tx, key string) ([]*CatalogVersion, error) {
	rows, err := reqsql.New(tx).CatalogVersionsByKey(ctx, key)
	if err != nil {
		return nil, err
	}
	out := make([]*CatalogVersion, len(rows))
	for i, r := range rows {
		if out[i], err = catalogVersion(r); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CatalogSummary è un catalogo nell'elenco.
type CatalogSummary struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Version     *int       `json:"version"`
	PublishedAt *time.Time `json:"published_at"`
	Items       int        `json:"items"`
	Baselines   []Baseline `json:"baselines"`
	HasDraft    bool       `json:"has_draft"`
	DraftNumber *int       `json:"draft_version"`
	// CanEdit: l'attore può modificare e pubblicare questo catalogo.
	CanEdit bool `json:"can_edit"`
}

// Catalogs elenca i cataloghi con la versione corrente e l'eventuale bozza.
func (s *Service) Catalogs(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]CatalogSummary, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	vs, err := activeCatalogs(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := []CatalogSummary{}
	idx := map[string]int{}
	for _, v := range vs {
		i, ok := idx[v.Key]
		if !ok {
			i = len(out)
			idx[v.Key] = i
			out = append(out, CatalogSummary{Key: v.Key, Name: v.Name, Description: v.Description, Baselines: []Baseline{},
				CanEdit: scope.Can(engine.AreaRequirements, engine.KindReqCatalog, v.Key)})
		}
		c := &out[i]
		if v.Status == "draft" {
			c.HasDraft, c.DraftNumber = true, &v.Version
			if c.Version == nil {
				c.Name, c.Description = v.Name, v.Description
			}
			continue
		}
		c.Version, c.PublishedAt = &v.Version, v.PublishedAt
		c.Name, c.Description = v.Name, v.Description
		c.Items, c.Baselines = len(v.Definition.Items), v.Definition.Baselines
	}
	return out, nil
}

// Catalog è un catalogo con la versione corrente, la bozza e la storia delle versioni.
type Catalog struct {
	Key           string            `json:"key"`
	Current       *CatalogVersion   `json:"current"`
	Draft         *CatalogVersion   `json:"draft"`
	DraftProblems []engine.Problem  `json:"draft_problems"`
	Versions      []*CatalogVersion `json:"versions"`
	Requirements  int               `json:"requirements"` // requisiti nati dal catalogo
	CanEdit       bool              `json:"can_edit"`
}

// GetCatalog restituisce un catalogo.
func (s *Service) GetCatalog(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Catalog, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	vs, err := catalogsByKey(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, engine.ErrNotFound
	}
	c := &Catalog{Key: key, Versions: []*CatalogVersion{}, DraftProblems: []engine.Problem{}}
	var err2 error
	if c.CanEdit, err2 = engine.CanConfigure(ctx, tx, actor, engine.AreaRequirements, engine.KindReqCatalog, key); err2 != nil {
		return nil, err2
	}
	for _, v := range vs {
		switch v.Status {
		case "draft":
			c.Draft = v
			c.DraftProblems = v.Definition.Validate()
			refs, err := v.Definition.checkRefs(ctx, tx)
			if err != nil {
				return nil, err
			}
			c.DraftProblems = append(c.DraftProblems, refs...)
		case "published":
			c.Current = v
		}
		if v.Status != "draft" {
			c.Versions = append(c.Versions, &CatalogVersion{ID: v.ID, Key: v.Key, Version: v.Version, Status: v.Status, Name: v.Name,
				Notes: v.Notes, CreatedAt: v.CreatedAt, PublishedAt: v.PublishedAt, PublishedBy: v.PublishedBy})
		}
	}
	n, err := reqsql.New(tx).CountCatalogRequirements(ctx, key)
	if err != nil {
		return nil, err
	}
	c.Requirements = int(n)
	return c, nil
}

// ValidateDefinition controlla una definizione (anche i riferimenti) senza salvarla.
func (s *Service) ValidateDefinition(ctx context.Context, tx pgx.Tx, actor engine.Actor, raw []byte) ([]engine.Problem, error) {
	if err := engine.RequireAnyConfigureArea(ctx, tx, actor, engine.AreaRequirements); err != nil {
		return nil, err
	}
	d, err := DecodeDefinition(raw)
	if err != nil {
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			return []engine.Problem{{Level: "error", Path: "definition", Msg: ve.Msg}}, nil
		}
		return nil, err
	}
	ps := d.Validate()
	refs, err := d.checkRefs(ctx, tx)
	return append(ps, refs...), err
}

// SaveDraft salva la bozza del catalogo (la crea se non c'è). La bozza può avere errori:
// li ferma la pubblicazione.
func (s *Service) SaveDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, raw []byte, notes string) (*Catalog, error) {
	if err := requireCatalog(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	if !keyRe.MatchString(key) {
		return nil, engine.InvalidValue("key", "chiave del catalogo non valida (minuscole, cifre e _)")
	}
	d, err := DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	if err := saveDraft(ctx, tx, actor, key, d, notes); err != nil {
		return nil, err
	}
	return s.GetCatalog(ctx, tx, actor, key)
}

func saveDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, d *Definition, notes string) error {
	def, _ := json.Marshal(d)
	name := strings.TrimSpace(d.Name)
	if name == "" {
		name = key
	}
	q := reqsql.New(tx)
	updated, err := q.UpdateCatalogDraft(ctx, reqsql.UpdateCatalogDraftParams{Key: key, Definition: def, Name: name, Description: d.Description,
		Notes: notes, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return err
	}
	if updated == 0 {
		if err := q.InsertCatalogDraft(ctx, reqsql.InsertCatalogDraftParams{ID: db.NewID(), Key: key, Name: name, Description: d.Description,
			Definition: def, Notes: notes, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
	}
	return audited(ctx, tx, actor, "requirement_catalog.draft", "requirement_catalog", "", catalogKeyAudit{Key: key})
}

// DiscardDraft scarta la bozza.
func (s *Service) DiscardDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) error {
	if err := requireCatalog(ctx, tx, actor, key); err != nil {
		return err
	}
	deleted, err := reqsql.New(tx).DeleteCatalogDraft(ctx, key)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return engine.ErrNotFound
	}
	return audited(ctx, tx, actor, "requirement_catalog.discard", "requirement_catalog", "", catalogKeyAudit{Key: key})
}

// Publish pubblica la bozza: le baseline applicate da ora usano questa versione; i
// requisiti già creati restano con la loro.
func (s *Service) Publish(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, notes string) (*Catalog, error) {
	if err := requireCatalog(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	q := reqsql.New(tx)
	draft, err := q.LockCatalogDraft(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidCode("validation.no_draft", "draft", "non c'è una bozza da pubblicare")
	}
	if err != nil {
		return nil, err
	}
	d, err := DecodeDefinition(draft.Definition)
	if err != nil {
		return nil, err
	}
	ps := d.Validate()
	refs, err := d.checkRefs(ctx, tx)
	if err != nil {
		return nil, err
	}
	if ps = append(ps, refs...); hasErrors(ps) {
		return nil, &InvalidDefinition{Problems: ps}
	}
	if err := q.SupersedeCatalog(ctx, key); err != nil {
		return nil, err
	}
	if notes != "" {
		if err := q.SetCatalogNotes(ctx, reqsql.SetCatalogNotesParams{ID: draft.ID, Notes: notes}); err != nil {
			return nil, err
		}
	}
	if err := q.PublishCatalog(ctx, reqsql.PublishCatalogParams{ID: draft.ID, PublishedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "requirement_catalog.publish", "requirement_catalog", draft.ID, catalogPublishAudit{Key: key, Version: draft.Version}); err != nil {
		return nil, err
	}
	return s.GetCatalog(ctx, tx, actor, key)
}

type cachedCatalog struct {
	def     *Definition
	version int
}

var catalogCache sync.Map // id della versione pubblicata → cachedCatalog (immutabile)

// currentCatalog legge la versione corrente di un catalogo; nil se non c'è.
func currentCatalog(ctx context.Context, tx pgx.Tx, key string) (*Definition, int, error) {
	q := reqsql.New(tx)
	id, err := q.PublishedCatalogID(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if c, ok := catalogCache.Load(id); ok {
		e := c.(cachedCatalog)
		return e.def, e.version, nil
	}
	cur, err := q.CatalogDefinition(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	d := &Definition{}
	if err := json.Unmarshal(cur.Definition, d); err != nil {
		return nil, 0, err
	}
	catalogCache.Store(id, cachedCatalog{d, int(cur.Version)})
	return d, int(cur.Version), nil
}

// ---------------------------------------------------------------------------
// Applicazione delle baseline

func (s *Service) checkBaseline(ctx context.Context, tx pgx.Tx, a engine.Action) ([]string, error) {
	if a.Ref == "" {
		return []string{"indica in \"ref\" la chiave del catalogo"}, nil
	}
	d, _, err := currentCatalog(ctx, tx, a.Ref)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return []string{fmt.Sprintf("catalogo %q inesistente o senza una versione pubblicata", a.Ref)}, nil
	}
	if a.When != "" {
		if _, err := engine.ParseCondition(a.When); err != nil {
			return []string{"condizione dell'azione non valida: " + err.Error()}, nil
		}
	}
	if b := a.Params["baseline"]; b != "" && !slices.ContainsFunc(d.Baselines, func(x Baseline) bool { return x.Key == b }) {
		return []string{fmt.Sprintf("baseline %q inesistente nel catalogo %s", b, a.Ref)}, nil
	}
	return nil, nil
}

func (s *Service) actionBaseline(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if ok, err := typeExists(ctx, tx, TypeKey); err != nil || !ok {
		return "", err
	}
	keys, err := s.applyBaselines(ctx, tx, actor, el, a.Ref, a.Params["baseline"], a.When)
	if err != nil {
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			return ve.Msg, nil
		}
		return "", err
	}
	if len(keys) == 0 {
		return "", engine.ErrNoEffect
	}
	return fmt.Sprintf("catalogo %s: %d requisiti (%s)", a.Ref, len(keys), strings.Join(keys, ", ")), nil
}

// baselineOpts sono le opzioni con cui si applica un catalogo: l'azione del processo (una baseline,
// una condizione in più) oppure le risposte di un questionario (baseline e voci accese, senza la
// condizione della baseline: l'hanno già decisa le risposte).
type baselineOpts struct {
	Only       string   // una sola baseline (azione del processo)
	Baselines  []string // baseline da accendere (risposte del questionario)
	Items      []string // singole voci da accendere, al livello dell'oggetto (risposte del questionario)
	IgnoreWhen bool     // ignora la condizione della baseline
	When       string   // condizione in più sui fatti dell'impatto o del work package
	ReviewID   string   // la valutazione da cui nascono i requisiti (per la storia e la relazione «nasce da»)
}

// applyBaselines crea i requisiti delle baseline del catalogo che si applicano: quelle di
// applicazione per ogni impatto (o work package) attivo, o per quello indicato, la cui condizione è
// vera sui fatti dell'impatto, quelle di progetto sulla richiesta (o sul progetto). Le voci già
// presenti sullo stesso oggetto non si ripetono. Restituisce le chiavi dei requisiti creati.
func (s *Service) applyBaselines(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, catalog, only, when string) ([]string, error) {
	return s.applyCatalog(ctx, tx, actor, el, catalog, baselineOpts{Only: only, When: when})
}

// applyCatalogTo accende le baseline e le voci indicate dalle risposte di una valutazione, senza
// guardare la condizione delle baseline.
func (s *Service) applyCatalogTo(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, catalog string, baselines, items []string, reviewID string) ([]string, error) {
	return s.applyCatalog(ctx, tx, actor, el, catalog, baselineOpts{Baselines: baselines, Items: items, IgnoreWhen: true, ReviewID: reviewID})
}

// originRequest è la prima richiesta confluita nel progetto (nil se non ne ha).
func (s *Service) originRequest(ctx context.Context, tx pgx.Tx, sys engine.Actor, projectID string) (*engine.Element, error) {
	id, err := reqsql.New(tx).OriginRequest(ctx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.eng.Get(ctx, tx, sys, id)
}

// applyCatalog crea i requisiti del catalogo per l'oggetto: baseline che si applicano e voci accese dalle risposte.
func (s *Service) applyCatalog(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, catalog string, opt baselineOpts) ([]string, error) {
	d, version, err := currentCatalog(ctx, tx, catalog)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, engine.InvalidParams("validation.requirements.catalog_unpublished", "catalog", map[string]any{"catalog": catalog}, "catalogo %s senza una versione pubblicata", catalog)
	}
	top, units, err := s.catalogSubjects(ctx, tx, reader(actor.MemberID), el)
	if err != nil {
		return nil, err
	}
	var extra engine.Condition
	if opt.When != "" {
		if extra, err = engine.ParseCondition(opt.When); err != nil {
			return nil, engine.InvalidValue("when", "condizione non valida: %v", err)
		}
	}
	run := &catalogRun{s: s, actor: actor, d: d, version: version, catalog: catalog, opt: opt}
	if err := run.applyBaselines(ctx, tx, top, units, extra); err != nil {
		return nil, err
	}
	if err := run.applyItems(ctx, tx, top, units); err != nil {
		return nil, err
	}
	return run.created, nil
}

// applyBaselines applica, nell'ordine del catalogo, le baseline che valgono: quelle di progetto sul livello più alto, le altre su ogni applicazione.
func (cr *catalogRun) applyBaselines(ctx context.Context, tx pgx.Tx, top *subject, units []subject, extra engine.Condition) error {
	var topFacts engine.Facts
	var err error
	for _, b := range cr.d.Baselines {
		if cr.opt.Only != "" && b.Key != cr.opt.Only {
			continue
		}
		if cr.opt.IgnoreWhen && !slices.Contains(cr.opt.Baselines, b.Key) {
			continue // dalle risposte si accendono solo le baseline indicate
		}
		cond := engine.Condition{}
		if b.When != "" && !cr.opt.IgnoreWhen {
			if cond, err = engine.ParseCondition(b.When); err != nil {
				continue // la pubblicazione lo impedisce; per prudenza la baseline non si applica
			}
		}
		if b.Scope == "project" {
			if top == nil {
				continue
			}
			if err := cr.applyProjectBaseline(ctx, tx, b, cond, *top, &topFacts); err != nil {
				return err
			}
			continue
		}
		if err := cr.applyUnitBaseline(ctx, tx, b, cond, extra, units); err != nil {
			return err
		}
	}
	return nil
}

// applyItems crea le singole voci accese dalle risposte sull'oggetto della valutazione.
func (cr *catalogRun) applyItems(ctx context.Context, tx pgx.Tx, top *subject, units []subject) error {
	// Le singole voci accese dalle risposte nascono sull'oggetto della valutazione, al suo livello.
	if len(cr.opt.Items) > 0 {
		var own *subject
		switch {
		case top != nil:
			own = top
		case len(units) == 1:
			own = &units[0]
		}
		if own != nil {
			if err := cr.apply(ctx, tx, *own, "", cr.opt.Items); err != nil {
				return err
			}
		}
	}
	return nil
}

// catalogSubjects dice dove nascono i requisiti: top è l'oggetto dei requisiti di progetto (nil per un impatto o un work package), units sono gli impatti o i work package attivi.
func (s *Service) catalogSubjects(ctx context.Context, tx pgx.Tx, sys engine.Actor, el *engine.Element) (*subject, []subject, error) {
	var top *subject
	var units []subject
	switch el.TypeKey {
	case RequestType:
		top = &subject{req: el}
		ids, err := reqsql.New(tx).ActiveImpactIDs(ctx, el.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, id := range ids {
			imp, err := s.eng.Get(ctx, tx, sys, id)
			if err != nil {
				return nil, nil, err
			}
			units = append(units, subject{req: el, imp: imp})
		}
	case ImpactType:
		req, err := s.eng.Get(ctx, tx, sys, sqlval.Deref(el.ParentID))
		if err != nil {
			return nil, nil, err
		}
		units = []subject{{req: req, imp: el}}
	case ProjectType:
		origin, err := s.originRequest(ctx, tx, sys, el.ID)
		if err != nil {
			return nil, nil, err
		}
		top = &subject{proj: el, req: origin}
		ids, err := reqsql.New(tx).ActiveWorkPackageIDs(ctx, el.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, id := range ids {
			wp, err := s.eng.Get(ctx, tx, sys, id)
			if err != nil {
				return nil, nil, err
			}
			units = append(units, subject{proj: el, req: origin, wp: wp})
		}
	case WorkPackageType:
		proj, err := s.eng.Get(ctx, tx, sys, sqlval.Deref(el.ParentID))
		if err != nil {
			return nil, nil, err
		}
		origin, err := s.originRequest(ctx, tx, sys, proj.ID)
		if err != nil {
			return nil, nil, err
		}
		units = []subject{{proj: proj, req: origin, wp: el}}
	default:
		return nil, nil, engine.InvalidCode("validation.requirements.baseline_element", "element", "le baseline si applicano a richieste, impatti, progetti e work package")
	}
	return top, units, nil
}

// catalogRun tiene ciò che serve a creare i requisiti di un catalogo e raccoglie le chiavi di quelli creati.
type catalogRun struct {
	s       *Service
	actor   engine.Actor
	d       *Definition
	version int
	catalog string
	opt     baselineOpts
	created []string
}

// newFrom prepara il requisito da creare per una voce del catalogo, risolvendo il team valutatore.
func (cr *catalogRun) newFrom(ctx context.Context, tx pgx.Tx, baseline string, it *Item) (NewRequirement, error) {
	in := NewRequirement{Title: it.Title, Text: it.Text, Category: it.Category, Origin: "catalog", CatalogKey: cr.catalog,
		CatalogVersion: cr.version, CatalogItemKey: it.Key, BaselineKey: baseline, Method: it.Verification.Method,
		Check: it.Verification.Check, Criterion: it.Verification.Criterion, VerifierRole: it.Verification.Role, ReviewID: cr.opt.ReviewID}
	if it.Verification.Team != "" {
		var err error
		in.VerifierTeamID, err = verifierUnit(ctx, tx, it.Verification.Team, false)
		if errors.Is(err, pgx.ErrNoRows) {
			return in, engine.NotFound("verification", "team", "team valutatore %q inesistente", it.Verification.Team)
		}
		if err != nil {
			return in, err
		}
	}
	return in, nil
}

// apply crea sul soggetto i requisiti delle voci indicate (le voci che non esistono più si saltano).
func (cr *catalogRun) apply(ctx context.Context, tx pgx.Tx, sub subject, baseline string, keys []string) error {
	for _, k := range keys {
		it := cr.d.item(k)
		if it == nil {
			continue
		}
		in, err := cr.newFrom(ctx, tx, baseline, it)
		if err != nil {
			return err
		}
		r, err := cr.s.create(ctx, tx, cr.actor, sub, in)
		if err != nil {
			return err
		}
		if r != nil {
			cr.created = append(cr.created, r.Key)
		}
	}
	return nil
}

// applyProjectBaseline applica una baseline di progetto all'oggetto di livello alto, se la sua condizione è vera sui suoi fatti (letti una volta sola).
func (cr *catalogRun) applyProjectBaseline(ctx context.Context, tx pgx.Tx, b Baseline, cond engine.Condition, top subject, topFacts *engine.Facts) error {
	if !cond.Empty() {
		if *topFacts == nil {
			var err error
			if *topFacts, err = cr.s.eng.ElementFacts(ctx, tx, top.target()); err != nil {
				return err
			}
		}
		if !cond.Eval(*topFacts) {
			return nil
		}
	}
	return cr.apply(ctx, tx, top, b.Key, b.Items)
}

// applyUnitBaseline applica una baseline di applicazione a ogni impatto o work package su cui le condizioni sono vere.
func (cr *catalogRun) applyUnitBaseline(ctx context.Context, tx pgx.Tx, b Baseline, cond, extra engine.Condition, units []subject) error {
	for _, u := range units {
		if !cond.Empty() || !extra.Empty() {
			f, err := cr.s.eng.ElementFacts(ctx, tx, u.target())
			if err != nil {
				return err
			}
			if !cond.Eval(f) || !extra.Eval(f) {
				continue
			}
		}
		if err := cr.apply(ctx, tx, u, b.Key, b.Items); err != nil {
			return err
		}
	}
	return nil
}

// ApplyBaselines applica a mano le baseline di un catalogo a una richiesta o a un impatto
// (chi può creare requisiti). Serve anche per le richieste già oltre la fase della regola.
func (s *Service) ApplyBaselines(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, catalog string) ([]string, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	req := el
	if el.TypeKey == ImpactType || el.TypeKey == WorkPackageType {
		if req, err = s.eng.Get(ctx, tx, reader(actor.MemberID), sqlval.Deref(el.ParentID)); err != nil {
			return nil, err
		}
	}
	ok, err := s.canCreate(ctx, tx, actor, req, el)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	keys, err := s.applyBaselines(ctx, tx, actor, el, catalog, "", "")
	if err != nil {
		return nil, err
	}
	if keys == nil {
		keys = []string{}
	}
	return keys, audited(ctx, tx, actor, "requirement.baseline", el.TypeKey, el.ID, baselineAudit{Catalog: catalog, Created: len(keys)})
}

// PreviewItem è un'applicazione (o una richiesta) con l'esito della condizione.
type PreviewItem struct {
	ID      string            `json:"id"`
	Key     string            `json:"key"`
	Code    string            `json:"code,omitempty"`
	Title   string            `json:"title"`
	Matched bool              `json:"matched"`
	Facts   map[string]string `json:"facts"`
}

// PreviewCondition mostra su quali applicazioni (scope application) o richieste aperte
// (scope project) una condizione di baseline è vera, con i valori dei fatti usati.
func (s *Service) PreviewCondition(ctx context.Context, tx pgx.Tx, actor engine.Actor, condition, scope string) ([]PreviewItem, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	cond, err := engine.ParseCondition(condition)
	if err != nil {
		return nil, engine.InvalidParams("validation.requirements.condition_error", "condition", map[string]any{"detail": err.Error()}, "%v", err)
	}
	typ := "application"
	if scope == "project" {
		typ = RequestType
	}
	keys := cond.Keys()
	els, loaded, err := s.eng.PreviewElements(ctx, tx, reader(actor.MemberID), typ, keys)
	if err != nil {
		return nil, err
	}
	if loaded == nil && typ == RequestType {
		ids := make([]string, 0, len(els))
		for _, el := range els {
			ids = append(ids, el.ID)
		}
		ctx, err = s.WithRequestPreviews(ctx, tx, ids)
		if err != nil {
			return nil, err
		}
	}
	out := []PreviewItem{}
	for _, el := range els {
		f := loaded[el.ID]
		if f == nil {
			f, err = s.eng.ElementFacts(ctx, tx, el)
			if err != nil {
				return nil, err
			}
		}
		it := PreviewItem{ID: el.ID, Key: el.Key, Title: el.Title, Matched: cond.Eval(f), Facts: map[string]string{}}
		for _, k := range keys {
			vals := f[k]
			parts := make([]string, 0, len(vals))
			for _, v := range vals {
				if v != nil {
					parts = append(parts, fmt.Sprint(v))
				}
			}
			it.Facts[k] = strings.Join(parts, ", ")
		}
		if c, ok := f["code"]; ok && len(c) > 0 && c[0] != nil {
			it.Code = fmt.Sprint(c[0])
		}
		out = append(out, it)
	}
	slices.SortStableFunc(out, func(a, b PreviewItem) int {
		if a.Matched != b.Matched {
			if a.Matched {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Title, b.Title)
	})
	return out, nil
}
