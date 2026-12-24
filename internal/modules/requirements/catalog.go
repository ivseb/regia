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

// Error riassume l'errore con il primo problema di livello «error» (percorso e messaggio); l'elenco completo,
// avvisi compresi, è in Problems.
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
			if ok == nil || !*ok {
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
