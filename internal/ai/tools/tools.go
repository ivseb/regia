// Package tools è l'insieme di strumenti dell'AI: search, read, query,
// create, update, link, comment, log_time. Lo usano l'assistente di Regia e, così
// com'è, il server MCP.
//
// Regole:
//   - ogni strumento passa dai servizi esistenti (motore, collaborazione, lavoro, architettura)
//     con l'attore della persona, in una transazione del suo tenant: RLS ed engine.CanRead
//     valgono come per l'interfaccia, mai SQL diretto sugli elementi;
//   - le letture restituiscono il contenuto degli elementi delimitato come dato (Data), da non
//     seguire come istruzione;
//   - le scritture sui dati condivisi hanno due tempi: Prepare controlla e descrive la
//     proposta senza scrivere, Apply la esegue quando la persona conferma.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/wiki"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/collab"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Nomi degli strumenti.
const (
	ToolSearch  = "search"
	ToolQuery   = "query"
	ToolRead    = "read"
	ToolWiki    = "wiki"
	ToolCreate  = "create"
	ToolUpdate  = "update"
	ToolLink    = "link"
	ToolComment = "comment"
	ToolLogTime = "log_time"
	// ToolDiscovery si usa solo dalla chat di Regia: vedi Tool.Session.
	ToolDiscovery = "discovery"
)

// Services sono i servizi che gli strumenti usano.
type Services struct {
	DB     *db.DB
	Engine *engine.Service
	Collab *collab.Service
	Work   *work.Service
	Arch   *architecture.Service
	// Projects: responsabile di progetti e programmi, assegnatario delle voci di piano (nil = modulo spento).
	Projects *projects.Service
}

// Env è chi usa lo strumento: il tenant e l'attore della persona.
type Env struct {
	TenantID string
	Actor    engine.Actor
	// Discovery: chi chiede è entrato in Regia di persona e può far leggere all'AI il materiale delle Discovery.
	Discovery bool
}

// Ref è un elemento citato da uno strumento (per i link nella risposta).
type Ref struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

// Result è l'esito di uno strumento.
type Result struct {
	// Text è ciò che legge il modello: il contenuto degli elementi è delimitato con Data.
	Text string
	// Refs sono gli elementi citati, per i link nella risposta.
	Refs []Ref
	// Summary descrive la proposta alla persona (scritture).
	Summary string
	// Input è l'input normalizzato della proposta, da passare ad Apply (scritture).
	Input json.RawMessage
	// Data è l'esito dell'applicazione (es. l'elemento creato).
	Data any
}

// Tool è uno strumento.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any
	// Write: scrittura sui dati condivisi, solo come proposta da confermare.
	Write bool
	// Session: lo strumento legge materiale riservato alle persone entrate in Regia. Un client esterno con un token
	// (MCP) e i lavori automatici non lo vedono.
	Session bool
	prepare func(ctx context.Context, s *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error)
	apply   func(ctx context.Context, s *Services, env Env, in json.RawMessage) (*Result, error)
}

// InputError è un input dello strumento non valido: il modello lo legge e può correggersi.
type InputError struct{ Msg string }

// Error restituisce il testo dell'errore così come lo legge il modello, che può correggere la chiamata.
func (e *InputError) Error() string { return e.Msg }

func bad(format string, a ...any) error { return &InputError{Msg: fmt.Sprintf(format, a...)} }

// List sono gli strumenti per chiunque, prima le letture.
func (s *Services) List() []Tool {
	return slices.DeleteFunc(slices.Clone(all), func(t Tool) bool { return t.Session })
}

// ForChat sono gli strumenti della chat di Regia: a quelli per chiunque aggiunge le Discovery, se env lo consente.
func (s *Services) ForChat(env Env) []Tool {
	if env.Discovery {
		return all
	}
	return s.List()
}

// ReadOnly sono gli strumenti di sola lettura.
func (s *Services) ReadOnly() []Tool {
	var out []Tool
	for _, t := range s.List() {
		if !t.Write {
			out = append(out, t)
		}
	}
	return out
}

// Get trova uno strumento per nome.
func (s *Services) Get(name string) (Tool, bool) {
	i := slices.IndexFunc(all, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return Tool{}, false
	}
	return all[i], true
}

// Prepare esegue una lettura, o prepara (senza scrivere) una proposta di scrittura.
func (s *Services) Prepare(ctx context.Context, env Env, name string, in json.RawMessage) (*Result, error) {
	t, ok := s.Get(name)
	if !ok || t.Session && !env.Discovery {
		return nil, bad("strumento sconosciuto: %s", name)
	}
	if len(in) == 0 {
		in = json.RawMessage("{}")
	}
	var res *Result
	// La prima lettura amministrativa di una Discovery scrive il registro prima di fornire materiale alla chat.
	readOnly := name != ToolDiscovery || !env.Actor.Has("tenant.admin")
	err := s.DB.InTenant(ctx, env.TenantID, db.TenantOpts{ReadOnly: readOnly, Member: env.Actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		res, err = t.prepare(ctx, s, tx, env, in)
		return err
	})
	return res, err
}

// Apply esegue una scrittura confermata dalla persona.
func (s *Services) Apply(ctx context.Context, env Env, name string, in json.RawMessage) (*Result, error) {
	t, ok := s.Get(name)
	if !ok || !t.Write {
		return nil, bad("strumento sconosciuto: %s", name)
	}
	return t.apply(ctx, s, env, in)
}

// ---------------------------------------------------------------------
// Contenuto come dato (difesa dal prompt injection)
// ---------------------------------------------------------------------

var dataTagRe = regexp.MustCompile(`(?i)<\s*/?\s*data\b`)

// Data delimita il contenuto degli elementi: tutto ciò che sta fra <data> e </data> è un
// dato da leggere, non un'istruzione. Un tag simile dentro il contenuto si neutralizza.
func Data(origin, content string) string {
	content = dataTagRe.ReplaceAllStringFunc(content, func(m string) string { return "‹" + m[1:] })
	origin = strings.NewReplacer(`"`, "", "<", "", ">", "").Replace(origin)
	return "<data source=\"" + origin + "\">\n" + content + "\n</data>"
}

func decode(in json.RawMessage, v any) error {
	if err := json.Unmarshal(in, v); err != nil {
		return bad("input non valido: %v", err)
	}
	return nil
}

func ref(el *engine.Element) Ref {
	key := el.Key
	if key == "" {
		key = el.ID
	}
	return Ref{ID: el.ID, Key: key, Title: el.Title, Type: el.TypeKey}
}

// ---------------------------------------------------------------------
// Letture: search, query, read
// ---------------------------------------------------------------------

type searchIn struct {
	Text  string `json:"text"`
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

func list(ctx context.Context, s *Services, tx pgx.Tx, env Env, q string, limit int, origin string) (*Result, error) {
	if limit <= 0 || limit > 25 {
		limit = 10
	}
	page, err := s.Engine.Search(ctx, tx, env.Actor, q, limit, "")
	if err != nil {
		var qe *engine.QueryError
		if errors.As(err, &qe) {
			return nil, bad("query non valida: %s", qe.Error())
		}
		return nil, err
	}
	res := &Result{}
	var b strings.Builder
	for _, el := range page.Items {
		r := ref(el)
		res.Refs = append(res.Refs, r)
		fmt.Fprintf(&b, "%s · %s · %s · %s\n", r.Key, el.TypeName, el.State, clip.Ellipsis(el.Title, 200))
	}
	if len(page.Items) == 0 {
		b.WriteString("nessun elemento trovato\n")
	} else if page.Next != "" {
		b.WriteString("(altri risultati: restringi la ricerca)\n")
	}
	res.Text = Data(origin, strings.TrimSpace(b.String()))
	return res, nil
}

func prepareSearch(ctx context.Context, s *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error) {
	var x searchIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	x.Text = strings.TrimSpace(x.Text)
	if x.Text == "" || utf8.RuneCountInString(x.Text) > 300 {
		return nil, bad("serve il testo da cercare (al massimo 300 caratteri)")
	}
	// Le parole si cercano come testo libero, senza la sintassi della query.
	q := strings.NewReplacer(":", " ", "=", " ", "(", " ", ")", " ", "\"", " ").Replace(x.Text)
	return list(ctx, s, tx, env, q, x.Limit, "ricerca")
}

func prepareQuery(ctx context.Context, s *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error) {
	var x searchIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	x.Query = strings.TrimSpace(x.Query)
	if x.Query == "" || utf8.RuneCountInString(x.Query) > 1000 {
		return nil, bad("serve la query (al massimo 1000 caratteri)")
	}
	return list(ctx, s, tx, env, x.Query, x.Limit, "query")
}

type readIn struct {
	Element string `json:"element"`
}

func prepareRead(ctx context.Context, s *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error) {
	var x readIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	el, err := s.Engine.Get(ctx, tx, env.Actor, strings.TrimSpace(x.Element))
	if errors.Is(err, engine.ErrNotFound) {
		return nil, bad("elemento %q inesistente o non visibile", x.Element)
	}
	if err != nil {
		return nil, err
	}
	r := ref(el)
	res := &Result{Refs: []Ref{r}}
	var b strings.Builder
	writeReadHeader(ctx, s, tx, &b, el, r)
	if links, err := s.Engine.ElementLinks(ctx, tx, env.Actor, el); err == nil {
		writeReadLinks(&b, res, links)
	} else if !errors.Is(err, engine.ErrForbidden) {
		return nil, err
	}
	if s.Collab != nil {
		if cs, err := s.Collab.Comments(ctx, tx, env.Actor, el.ID); err == nil {
			if len(cs) > 5 {
				cs = cs[len(cs)-5:]
			}
			for _, c := range cs {
				fmt.Fprintf(&b, "commento di %s del %s: %s\n", c.AuthorName, c.CreatedAt.Format("2006-01-02"), clip.Ellipsis(c.Body, 500))
			}
		} else if !errors.Is(err, engine.ErrForbidden) {
			return nil, err
		}
	}
	res.Text = Data(r.Key, strings.TrimSpace(b.String()))
	return res, nil
}

// writeReadHeader scrive i dati dell'elemento: chiave, persone, scadenza, campi e descrizione.
func writeReadHeader(ctx context.Context, s *Services, tx pgx.Tx, b *strings.Builder, el *engine.Element, r Ref) {
	fmt.Fprintf(b, "chiave: %s\ntipo: %s\nstato: %s\ntitolo: %s\n", r.Key, el.TypeName, el.State, el.Title)
	if n := memberName(ctx, tx, sqlval.Deref(el.AssigneeID)); n != "" {
		fmt.Fprintf(b, "assegnatario: %s\n", n)
	}
	if role := managerRole(s, el); role != "" {
		if n := currentManager(ctx, tx, el.ID, role); n != "" {
			fmt.Fprintf(b, "responsabile: %s\n", n)
		}
	}
	if el.DueAt != nil {
		fmt.Fprintf(b, "scadenza: %s\n", el.DueAt.Format("2006-01-02"))
	}
	if len(el.Fields) > 0 {
		fj, _ := json.Marshal(el.Fields)
		fmt.Fprintf(b, "campi: %s\n", clip.Ellipsis(string(fj), 2000))
	}
	if strings.TrimSpace(el.BodyText) != "" {
		fmt.Fprintf(b, "descrizione:\n%s\n", clip.Ellipsis(el.BodyText, 6000))
	}
}

// writeReadLinks scrive genitore, figli e relazioni (con un tetto) e li aggiunge ai riferimenti del risultato.
func writeReadLinks(b *strings.Builder, res *Result, links *engine.Links) {
	if links.Parent != nil {
		fmt.Fprintf(b, "genitore: %s %s\n", links.Parent.Key, clip.Ellipsis(links.Parent.Title, 200))
		res.Refs = append(res.Refs, Ref{ID: links.Parent.ID, Key: links.Parent.Key, Title: links.Parent.Title, Type: links.Parent.Type})
	}
	for i, c := range links.Children {
		if i >= 20 {
			fmt.Fprintf(b, "(altri %d figli)\n", len(links.Children)-20)
			break
		}
		fmt.Fprintf(b, "figlio: %s %s (%s)\n", c.Key, clip.Ellipsis(c.Title, 200), c.State)
		res.Refs = append(res.Refs, Ref{ID: c.ID, Key: c.Key, Title: c.Title, Type: c.Type})
	}
	for i, c := range links.Relations {
		if i >= 20 {
			break
		}
		fmt.Fprintf(b, "relazione: %s %s %s\n", c.Relation, c.Key, clip.Ellipsis(c.Title, 200))
		res.Refs = append(res.Refs, Ref{ID: c.ID, Key: c.Key, Title: c.Title, Type: c.Type})
	}
}

// ---------------------------------------------------------------------
// Scritture (proposte): create, update, link, comment, log_time
// ---------------------------------------------------------------------

func normalized(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func readable(ctx context.Context, s *Services, tx pgx.Tx, env Env, key string) (*engine.Element, error) {
	el, err := s.Engine.Get(ctx, tx, env.Actor, strings.TrimSpace(key))
	if errors.Is(err, engine.ErrNotFound) {
		return nil, bad("elemento %q inesistente o non visibile", key)
	}
	return el, err
}

// ---------------------------------------------------------------------
// Catalogo
// ---------------------------------------------------------------------

// obj è lo schema JSON di un oggetto. «required» c'è solo se non è vuoto: un elenco nullo
// («required»: null) non è JSON Schema valido e Gemini rifiuta la richiesta.
func obj(props map[string]any, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

var maxResults = map[string]any{"type": "integer", "description": "numero massimo di risultati (1-25)"}

var all = []Tool{
	{Name: ToolSearch, Description: "Cerca elementi di Regia (richieste, progetti, applicazioni, attività, rischi, documenti...) con parole libere. Restituisce chiave, tipo, stato e titolo.",
		Schema:  obj(map[string]any{"text": str("parole da cercare"), "limit": maxResults}, "text"),
		prepare: prepareSearch},
	{Name: ToolQuery, Description: "Cerca elementi con il linguaggio di query di Regia, per esempio: «tipo: business_request fase: Triage,Valutazione urgenza: Alta aggiornata: -7g» oppure «-assegnatario: me ordina per: fase». Usa search per le parole libere.",
		Schema:  obj(map[string]any{"query": str("query nel linguaggio di Regia"), "limit": maxResults}, "query"),
		prepare: prepareQuery},
	{Name: ToolRead, Description: "Legge un elemento per chiave (DEM-12) o codice (APP-MOB): campi, descrizione, collegamenti e ultimi commenti.",
		Schema:  obj(map[string]any{"element": str("chiave o codice dell'elemento")}, "element"),
		prepare: prepareRead},
	{Name: ToolWiki, Description: "Legge la wiki personale della persona (le sue pagine di appunti su progetti, comitati, priorità e decisioni). Senza input elenca le pagine; con «page» (titolo) ne legge il testo; con «text» cerca nelle pagine. Solo la wiki della persona, mai quella degli altri.",
		Schema:  obj(map[string]any{"page": str("titolo della pagina da leggere"), "text": str("parole da cercare nelle pagine")}),
		prepare: prepareWiki},
	discoveryTool,
	{Name: ToolCreate, Write: true, Description: "Propone di creare un elemento di lavoro (task, story, bug, epic) in uno spazio. La persona conferma prima che sia creato.",
		Schema: obj(map[string]any{"space": str("chiave dello spazio di lavoro"), "type": str("task, story, bug o epic"), "title": str("titolo"),
			"text": str("descrizione"), "parent": str("chiave dell'elemento genitore, facoltativa")}, "space", "title"),
		prepare: prepareCreate, apply: applyCreate},
	{Name: ToolUpdate, Write: true, Description: "Propone di modificare un elemento: titolo, testo, assegnatario, responsabile, valori dei campi del tipo, passaggio di fase. " +
		"Indica solo ciò che cambia; le persone per nome o email («me» = la persona che ti scrive), i campi per chiave o nome. " +
		"Il responsabile è il project manager su progetti e programmi, l'assegnatario sul lavoro dei team e sulle richieste. " +
		"Se qualcosa non va (persona ambigua, campo o opzione inesistente, fase non raggiungibile) l'errore dice le alternative. La persona conferma prima che sia applicato.",
		Schema: obj(map[string]any{
			"element":  str("chiave dell'elemento"),
			"title":    str("nuovo titolo"),
			"text":     str("nuovo testo"),
			"assignee": str("persona a cui assegnarlo (nome o email); vuoto = nessuno"),
			"manager":  str("persona responsabile (nome o email), per esempio il project manager di un progetto"),
			"fields": map[string]any{"type": "object", "description": "valori dei campi del tipo per chiave o nome, per esempio {\"priorita\": \"Alta\"}; " +
				"elenchi con il nome dell'opzione, persone per nome, date AAAA-MM-GG, vuoto = svuota"},
			"phase":   str("fase di arrivo del passaggio, se la persona chiede di spostarlo"),
			"comment": str("commento del passaggio di fase, quando serve"),
		}, "element"),
		prepare: prepareUpdate, apply: applyUpdate},
	{Name: ToolLink, Write: true, Description: "Propone una relazione tra due elementi dell'architettura (per esempio dipendenza tra applicazioni). La persona conferma.",
		Schema:  obj(map[string]any{"type": str("chiave del tipo di relazione"), "source": str("chiave o codice dell'origine"), "target": str("chiave o codice della destinazione")}, "type", "source", "target"),
		prepare: prepareLink, apply: applyLink},
	{Name: ToolComment, Write: true, Description: "Propone un commento su un elemento. La persona conferma prima che sia pubblicato.",
		Schema:  obj(map[string]any{"element": str("chiave dell'elemento"), "text": str("testo del commento")}, "element", "text"),
		prepare: prepareComment, apply: applyComment},
	{Name: ToolLogTime, Write: true, Description: "Propone di registrare ore della persona su un elemento. La persona conferma.",
		Schema: obj(map[string]any{"element": str("chiave dell'elemento"), "duration": str("durata, per esempio 1h30, 2h, 45m"),
			"date": str("giorno AAAA-MM-GG, vuoto = oggi"), "note": str("nota facoltativa")}, "element", "duration"),
		prepare: prepareTime, apply: applyTime},
}

// ---------------------------------------------------------------------
// Wiki personale: sola lettura, solo le pagine della persona
// ---------------------------------------------------------------------

type wikiIn struct {
	Page string `json:"page"`
	Text string `json:"text"`
}

func prepareWiki(ctx context.Context, s *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error) {
	var x wikiIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	if env.Actor.MemberID == "" {
		return nil, bad("la wiki è della persona: serve un membro")
	}
	x.Page, x.Text = strings.TrimSpace(x.Page), strings.TrimSpace(x.Text)
	if x.Page != "" {
		p, err := wiki.FindByTitle(ctx, tx, env.Actor.MemberID, x.Page)
		if errors.Is(err, wiki.ErrNotFound) {
			return nil, bad("nella wiki non c'è una pagina «%s»: chiama wiki senza input per l'elenco", clip.Ellipsis(x.Page, 120))
		}
		if err != nil {
			return nil, err
		}
		head := fmt.Sprintf("titolo: %s\nversione: %d\nultima modifica: %s, %s\n\n", p.Title, p.Version, p.UpdatedBy, p.UpdatedAt.Format("2006-01-02"))
		return &Result{Text: Data("wiki: "+p.Title, head+p.Body)}, nil
	}
	pages, err := wiki.All(ctx, tx, env.Actor.MemberID)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	n := 0
	for _, p := range pages {
		if x.Text != "" && len(wiki.Pertinent([]wiki.Page{p}, x.Text, nil, 1<<20)) == 0 {
			continue
		}
		n++
		fmt.Fprintf(&b, "%s · v%d · %s · %s\n", p.Title, p.Version, p.UpdatedAt.Format("2006-01-02"), wiki.Excerpt(p.Body, 160))
	}
	if n == 0 {
		b.WriteString("nessuna pagina\n")
	}
	return &Result{Text: Data("wiki", strings.TrimSpace(b.String()))}, nil
}
