package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// report sono i numeri e gli elenchi che il programma stampa a fine corsa.
type report struct {
	routes, operations   int
	catchAll             []string
	withBody, typedBody  int
	typedSuccess         int
	todo                 []todoItem
	missingDocs          []string
	looseFields          []string
	components           int
	operationsWithTodo   map[string]bool
	operationsNoResponse int
}

// Gli errori di dominio restituiti da altri strati sono dichiarati dal gestore nella forma «Risponde HTTP 422».
var documentedError = regexp.MustCompile(`(?i)risponde HTTP ([45][0-9]{2})\b`)

var pathParam = regexp.MustCompile(`\{([^}]+)\}`)

// buildDocument costruisce la descrizione OpenAPI dell’area; non restituisce un documento se l’area
// non registra rotte.
func buildDocument(s *source, area string) (map[string]any, *report, error) {
	rep := &report{operationsWithTodo: map[string]bool{}}
	routes := findRoutes(s)
	rep.routes = len(routes)
	if len(routes) == 0 {
		return nil, rep, nil
	}
	problemType, err := lookupProblem(s)
	if err != nil {
		return nil, nil, err
	}
	g := newSchemaGen()
	ids := handlerCounts(routes)
	problem := g.schema(problemType)
	paths := map[string]any{}
	for _, r := range routes {
		if r.catchAll {
			rep.catchAll = append(rep.catchAll, r.pattern)
			continue
		}
		if r.problem != "" {
			rep.todo = append(rep.todo, todoItem{at: r.at, fn: r.pattern, reason: r.problem})
			continue
		}
		op := analyzeHandler(r.owner, r)
		doc, ok := describe(r.owner, g, r, op, area, ids, problem, rep)
		if !ok {
			continue
		}
		path := normalizePattern(r.pattern)
		item, _ := paths[path].(map[string]any)
		if item == nil {
			item = map[string]any{}
			paths[path] = item
		}
		if _, exists := item[strings.ToLower(r.method)]; exists {
			rep.todo = append(rep.todo, todoItem{at: r.at, fn: r.method + " " + path, reason: "operazione duplicata"})
			continue
		}
		item[strings.ToLower(r.method)] = doc
		rep.operations++
	}
	if len(rep.missingDocs) > 0 {
		sort.Strings(rep.missingDocs)
		return nil, rep, fmt.Errorf("mancano i commenti di documentazione dei gestori (servono al summary):\n  %s", strings.Join(rep.missingDocs, "\n  "))
	}
	names := g.componentNames()
	schemas := map[string]any{}
	for k, v := range g.components {
		schemas[names[k]] = v
	}
	doc := map[string]any{
		"openapi":    "3.1.0",
		"info":       map[string]any{"title": "Regia API: " + area, "version": "0.1.0", "description": "Descrizione generata dal codice dei gestori. Non si modifica a mano: si rigenera con make openapi."},
		"tags":       []any{map[string]any{"name": area}},
		"paths":      paths,
		"components": map[string]any{"schemas": schemas},
	}
	rewriteRefs(doc, names)
	rep.components = len(schemas)
	for k := range g.loose {
		rep.looseFields = append(rep.looseFields, k)
	}
	sort.Strings(rep.looseFields)
	return doc, rep, nil
}

func normalizePattern(p string) string {
	return pathParam.ReplaceAllStringFunc(p, func(m string) string {
		return "{" + strings.TrimSuffix(m[1:len(m)-1], "...") + "}"
	})
}

func lookupProblem(s *source) (types.Type, error) {
	for _, imp := range s.pkg.Imports() {
		if imp.Path() == sharedPath {
			if obj := imp.Scope().Lookup(problemName); obj != nil {
				return obj.Type(), nil
			}
		}
	}
	return nil, fmt.Errorf("il pacchetto non importa %s.%s", sharedPath, problemName)
}

func handlerCounts(routes []route) map[*types.Func]int {
	out := map[*types.Func]int{}
	for _, r := range routes {
		if r.handler != nil {
			out[r.handler]++
		}
	}
	return out
}

// describe compone l’operazione OpenAPI di una rotta. Restituisce false se manca il summary.
func describe(s *source, g *schemaGen, r route, op *operation, area string, ids map[*types.Func]int, problem map[string]any, rep *report) (map[string]any, bool) {
	summary, description := docText(r.decl)
	if summary == "" {
		rep.missingDocs = append(rep.missingDocs, s.position(r.decl.Pos())+": "+r.decl.Name.Name)
		return nil, false
	}
	for _, t := range op.todo {
		rep.todo = append(rep.todo, t)
		rep.operationsWithTodo[r.method+" "+r.pattern] = true
	}
	id := area + "_" + r.decl.Name.Name
	if ids[r.handler] > 1 {
		id += "_" + strings.ToLower(r.method) + "_" + sanitize(strings.Trim(pathParam.ReplaceAllString(r.pattern, "$1"), "/"))
	}
	out := map[string]any{"operationId": id, "summary": summary, "tags": []any{area}}
	if description != "" {
		out["description"] = description
	}
	params := parameters(r.pattern, op)
	if len(params) > 0 {
		out["parameters"] = params
	}
	if content := requestContent(g, op); len(content) > 0 {
		rep.withBody++
		if !isLooseAny(op.bodies) {
			rep.typedBody++
		}
		out["requestBody"] = map[string]any{"required": !op.optionalBody, "content": content}
	}
	for _, m := range documentedError.FindAllStringSubmatch(r.decl.Doc.Text(), -1) {
		code, _ := strconv.Atoi(m[1])
		op.errStatus[code] = true
	}
	out["responses"] = responses(g, r, op, problem, rep)
	validateContent(r, out, rep)
	return out, true
}

func isLooseAny(list []types.Type) bool {
	for _, t := range list {
		if t == nil || isLoose(t) {
			return true
		}
	}
	return false
}

// union dà lo schema di una o più alternative. Un puntatore in testa vale il
// suo tipo: il gestore scrive nil solo dopo un errore, che esce come problema.
func union(g *schemaGen, list []types.Type) map[string]any {
	for i, t := range list {
		if p, ok := t.(*types.Pointer); ok {
			list[i] = p.Elem()
		}
	}
	if len(list) == 1 {
		return g.schema(list[0])
	}
	var alts []any
	for _, t := range list {
		alts = append(alts, g.schema(t))
	}
	// Le viste estese possono soddisfare anche lo schema di base.
	return map[string]any{"anyOf": alts}
}

func parameters(pattern string, op *operation) []any {
	var out []any
	for _, m := range pathParam.FindAllStringSubmatch(pattern, -1) {
		name := strings.TrimSuffix(m[1], "...")
		if name == "$" {
			continue
		}
		out = append(out, map[string]any{"name": name, "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
	}
	names := make([]string, 0, len(op.query))
	for n := range op.query {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		out = append(out, map[string]any{"name": n, "in": "query", "required": false, "schema": map[string]any{"type": op.query[n]}})
	}
	return out
}

func responses(g *schemaGen, r route, op *operation, problem map[string]any, rep *report) map[string]any {
	out := map[string]any{}
	typed := false
	for code, list := range op.responses {
		entry := map[string]any{"description": http.StatusText(code)}
		var withType []types.Type
		for _, t := range list {
			if t != nil {
				withType = append(withType, t)
			}
		}
		content := map[string]any{}
		if code != noContent && (code == http.StatusOK || len(withType) == 0) {
			content = mediaContent(op.media)
		}
		if len(withType) > 0 {
			mime := "application/json"
			if op.scim {
				mime = "application/scim+json"
			}
			content[mime] = map[string]any{"schema": union(g, withType)}
			typed = typed || !isLooseAny(withType)
		}
		if len(content) > 0 {
			entry["content"] = content
		}
		out[fmt.Sprint(code)] = entry
	}
	for code := range op.redirects {
		out[fmt.Sprint(code)] = map[string]any{"description": http.StatusText(code), "headers": map[string]any{"Location": map[string]any{"schema": map[string]any{"type": "string", "format": "uri-reference"}}}}
	}
	if len(out) == 0 {
		rep.operationsNoResponse++
		rep.todo = append(rep.todo, todoItem{at: "", fn: r.decl.Name.Name, reason: "nessuna risposta 2xx riconosciuta"})
		rep.operationsWithTodo[r.method+" "+r.pattern] = true
	}
	if typed {
		rep.typedSuccess++
	}
	errors := errorCodes(r.pattern, op)
	for _, code := range errors {
		body := problem
		if variants := op.problemBodies[code]; len(variants) > 0 {
			body = union(g, variants)
		}
		out[fmt.Sprint(code)] = problemResponse(http.StatusText(code), body, g, op)
	}
	out["default"] = problemResponse("Errore", problem, g, op)
	return out
}

func problemResponse(desc string, problem map[string]any, g *schemaGen, op *operation) map[string]any {
	content := map[string]any{"application/problem+json": map[string]any{"schema": problem}}
	if op.protocolError != nil {
		mime := "application/json"
		if op.scim {
			mime = "application/scim+json"
		}
		content[mime] = map[string]any{"schema": g.schema(op.protocolError)}
	}
	return map[string]any{"description": desc, "content": content}
}

// Le sonde di stato sono pubbliche. Per le risorse protette riportiamo anche gli
// errori di autenticazione e autorizzazione prodotti prima del gestore.
func errorCodes(pattern string, op *operation) []int {
	set := map[int]bool{}
	if pattern != "/healthz" && pattern != "/readyz" && pattern != "/api/v1/health" {
		set[401], set[403] = true, true
	}
	if pathParam.MatchString(pattern) {
		set[404] = true
	}
	if len(op.bodies) > 0 {
		set[400], set[422] = true, true
	}
	if len(op.query) > 0 {
		set[422] = true
	}
	for c := range op.errStatus {
		set[c] = true
	}
	var out []int
	for c := range set {
		if c >= 400 && c < 600 {
			out = append(out, c)
		}
	}
	sort.Ints(out)
	return out
}

// docText ricava il summary dalla prima frase del commento e la descrizione dal resto.
func docText(fd *ast.FuncDecl) (summary, description string) {
	if fd.Doc == nil {
		return "", ""
	}
	text := strings.Join(strings.Fields(fd.Doc.Text()), " ")
	text = strings.TrimPrefix(text, fd.Name.Name)
	text = strings.TrimSpace(strings.TrimPrefix(text, ":"))
	if text == "" {
		return "", ""
	}
	first, rest := splitSentence(text)
	return capitalize(strings.TrimSuffix(first, ".")), capitalize(rest)
}

func splitSentence(text string) (first, rest string) {
	for i := 0; i < len(text); i++ {
		if text[i] == '.' && (i+1 == len(text) || text[i+1] == ' ') {
			return text[:i+1], strings.TrimSpace(text[i+1:])
		}
	}
	return text, ""
}

func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

func mediaContent(media map[string]bool) map[string]any {
	result := map[string]any{}
	for kind := range media {
		schema := map[string]any{}
		if strings.HasPrefix(kind, "text/") {
			schema["type"] = "string"
		} else if kind != "application/json" {
			schema["type"] = "string"
			schema["format"] = "binary"
		}
		result[kind] = map[string]any{"schema": schema}
	}
	return result
}
