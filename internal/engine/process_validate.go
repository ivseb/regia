package engine

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/strictjson"
)

// Problem è un errore o un avviso nella definizione di un processo. Path indica il
// punto (es. "transitions[3].to") per l'editor.
type Problem struct {
	Level string `json:"level"` // error | warning
	Path  string `json:"path"`
	Msg   string `json:"message"`
	// Code è il code specifico (validation.rule.xxx) per gli errori delle regole: il client lo traduce.
	Code string `json:"code,omitempty"`
}

// HasErrors dice se ci sono errori bloccanti.
func HasErrors(ps []Problem) bool {
	return slices.ContainsFunc(ps, func(p Problem) bool { return p.Level == "error" })
}

var (
	gateKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	colorRe   = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

var categories = map[string]bool{"todo": true, "in_progress": true, "done": true, "cancelled": true}

// DecodeDefinition legge una definizione JSON rifiutando i campi sconosciuti
// (un errore di battitura in un campo non deve sparire in silenzio).
func DecodeDefinition(raw []byte) (*Workflow, error) {
	w := &Workflow{}
	if err := strictjson.Unmarshal(raw, w); err != nil {
		return nil, InvalidValue("definition", "JSON non valido: %v", err)
	}
	return w, nil
}

// Validate controlla la coerenza interna della definizione (senza database).
func Validate(w *Workflow) []Problem {
	c := &defCheck{w: w, ps: []Problem{}, phases: map[string]Phase{}}
	c.checkPhases()
	c.checkInitial()
	gates := c.checkGates()
	reach := c.checkTransitions(gates)
	c.checkReachability(reach)
	c.checkRules()
	return c.ps
}

// defCheck accumula i problemi di una definizione mentre i passi di Validate la percorrono.
type defCheck struct {
	w      *Workflow
	ps     []Problem
	phases map[string]Phase // fasi per nome in minuscolo
}

func (c *defCheck) add(level, path, format string, args ...any) {
	c.ps = append(c.ps, Problem{Level: level, Path: path, Msg: fmt.Sprintf(format, args...)})
}

func (c *defCheck) errf(path, format string, args ...any) { c.add("error", path, format, args...) }

func (c *defCheck) errc(code, path, format string, args ...any) {
	c.ps = append(c.ps, Problem{Level: "error", Path: path, Msg: fmt.Sprintf(format, args...), Code: code})
}

func (c *defCheck) warn(path, format string, args ...any) { c.add("warning", path, format, args...) }

// cond segnala una condizione che non si legge.
func (c *defCheck) cond(path, src string) {
	if src == "" {
		return
	}
	if _, err := ParseCondition(src); err != nil {
		c.errf(path, "condizione non valida: %v", err)
	}
}

func (c *defCheck) hasPhase(n string) bool { _, ok := c.phases[strings.ToLower(n)]; return ok }

// checkPhases controlla nomi, categorie, colori, etichette e significati delle fasi.
func (c *defCheck) checkPhases() {
	if len(c.w.Phases) == 0 {
		c.errf("phases", "serve almeno una fase")
	}
	meaningSeen := map[string]string{} // significato → fase sul percorso principale
	for i, p := range c.w.Phases {
		c.checkPhase(i, p, meaningSeen)
	}
}

// checkPhase controlla una fase e la registra tra quelle note.
func (c *defCheck) checkPhase(i int, p Phase, meaningSeen map[string]string) {
	path := fmt.Sprintf("phases[%d]", i)
	name := strings.TrimSpace(p.Name)
	switch {
	case name == "":
		c.errf(path+".name", "nome della fase obbligatorio")
	case len(name) > 80:
		c.errf(path+".name", "nome troppo lungo (massimo 80 caratteri)")
	case strings.ContainsAny(name, ",:\""):
		c.errf(path+".name", "il nome %q non può contenere virgole, due punti o virgolette", name)
	}
	if _, dup := c.phases[strings.ToLower(name)]; dup {
		c.errf(path+".name", "fase %q ripetuta", name)
	}
	c.phases[strings.ToLower(name)] = p
	if !categories[p.Category] {
		c.errf(path+".category", "categoria %q non ammessa (todo, in_progress, done, cancelled)", p.Category)
	}
	if p.Color != "" && !colorRe.MatchString(p.Color) {
		c.errf(path+".color", "colore %q non valido (formato #RRGGBB)", p.Color)
	}
	if msg := labelProblem(p.Labels, 80); msg != "" {
		c.errf(path+".labels", "%s", msg)
	}
	if m := strings.TrimSpace(p.Meaning); m != "" {
		switch {
		case !IsMeaning(m):
			c.errf(path+".meaning", "significato %q non ammesso (%s)", m, strings.Join(Meanings, ", "))
		case !p.OffPath:
			if prev, dup := meaningSeen[m]; dup {
				c.errf(path+".meaning", "il significato %q è già della fase %q: sul percorso principale ne basta una", m, prev)
			} else {
				meaningSeen[m] = name
			}
		}
	}
}

// checkInitial controlla che la fase iniziale ci sia e esista.
func (c *defCheck) checkInitial() {
	if c.w.Initial == "" {
		c.errf("initial", "manca la fase iniziale")
	} else if !c.hasPhase(c.w.Initial) {
		c.errf("initial", "la fase iniziale %q non esiste", c.w.Initial)
	}
}

// checkGates controlla i cancelli e restituisce le loro chiavi.
func (c *defCheck) checkGates() map[string]bool {
	gates := map[string]bool{}
	for i, g := range c.w.Gates {
		path := fmt.Sprintf("gates[%d]", i)
		if !gateKeyRe.MatchString(g.Key) {
			c.errf(path+".key", "chiave %q non valida (minuscole, cifre e _)", g.Key)
		}
		if gates[g.Key] {
			c.errf(path+".key", "gate %q ripetuto", g.Key)
		}
		gates[g.Key] = true
		if strings.TrimSpace(g.Name) == "" {
			c.errf(path+".name", "nome del gate obbligatorio")
		}
		if (g.Condition == "") == (g.Check == "") {
			c.errf(path, "il gate %q deve avere una condizione oppure un controllo, non entrambi né nessuno", g.Key)
		}
		c.cond(path+".condition", g.Condition)
		if g.Message == "" {
			c.warn(path+".message", "il gate %q non ha un messaggio: si mostrerà il nome", g.Key)
		}
	}
	return gates
}

// transitionKey identifica un passaggio per fasi e condizione, per trovare i doppioni.
type transitionKey struct{ from, to, when string }

// checkTransitions controlla i passaggi e restituisce da quali fasi si arriva a quali.
func (c *defCheck) checkTransitions(gates map[string]bool) map[string][]string {
	usedGates := map[string]bool{}
	seen := map[transitionKey]int{}
	reach := map[string][]string{}
	for i, t := range c.w.Transitions {
		c.checkTransition(i, t, gates, usedGates, seen, reach)
	}
	for g := range gates {
		if !usedGates[g] {
			c.warn("gates", "il gate %q non è usato da nessun passaggio", g)
		}
	}
	return reach
}

// checkTransition controlla un passaggio e ne registra i collegamenti tra le fasi.
func (c *defCheck) checkTransition(i int, t Transition, gates, usedGates map[string]bool, seen map[transitionKey]int, reach map[string][]string) {
	path := fmt.Sprintf("transitions[%d]", i)
	if !c.hasPhase(t.To) {
		c.errf(path+".to", "la fase di arrivo %q non esiste", t.To)
	}
	if len(t.From) == 0 {
		c.errf(path+".from", "indica almeno una fase di partenza (o \"*\")")
	}
	for _, f := range t.From {
		if f != "*" && !c.hasPhase(f) {
			c.errf(path+".from", "la fase di partenza %q non esiste", f)
		}
		k := transitionKey{strings.ToLower(f), strings.ToLower(t.To), t.When}
		if j, dup := seen[k]; dup && !t.System {
			c.errf(path, "passaggio da %q a %q già definito in transitions[%d] con la stessa condizione", f, t.To, j)
		}
		if !t.System {
			seen[k] = i
		}
		reach[strings.ToLower(f)] = append(reach[strings.ToLower(f)], strings.ToLower(t.To))
	}
	if !t.System && strings.TrimSpace(t.Label) == "" {
		c.errf(path+".label", "serve l'etichetta del pulsante")
	}
	if t.System && len(t.Roles) > 0 {
		c.warn(path+".roles", "i ruoli non contano nei passaggi di sistema")
	}
	if len(t.Requires) > 0 {
		c.errf(path+".requires", "nei processi si usano i gate (\"gates\") al posto di \"requires\"")
	}
	for _, g := range t.Gates {
		usedGates[g] = true
		if !gates[g] {
			c.errf(path+".gates", "il gate %q non è definito", g)
		}
	}
	c.cond(path+".when", t.When)
	if !validConfirm(t.Confirm) {
		c.errf(path+".confirm", "conferma %q non riconosciuta (start, close, cancel, reject o none)", t.Confirm)
	}
	if t.Back && t.System {
		c.errf(path+".back", "un passaggio di sistema non torna alla fase precedente")
	}
}

// checkReachability avvisa delle fasi non raggiungibili dalla fase iniziale (i passaggi da "*" valgono per tutte le fasi non terminali).
func (c *defCheck) checkReachability(reach map[string][]string) {
	w := c.w
	if w.Initial == "" || !c.hasPhase(w.Initial) {
		return
	}
	visited := map[string]bool{strings.ToLower(w.Initial): true}
	queue := []string{strings.ToLower(w.Initial)}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		next := slices.Clone(reach[cur])
		if p := c.phases[cur]; p.Category != "done" && p.Category != "cancelled" {
			next = append(next, reach["*"]...)
		}
		for _, n := range next {
			if !visited[n] {
				visited[n] = true
				queue = append(queue, n)
			}
		}
	}
	for _, p := range w.Phases {
		if !visited[strings.ToLower(p.Name)] {
			c.warn("phases", "la fase %q non è raggiungibile dalla fase iniziale", p.Name)
		}
	}
}

// ruleCond segnala una condizione di regola che non si legge.
func (c *defCheck) ruleCond(p, src string) {
	if src == "" {
		return
	}
	if _, err := ParseCondition(src); err != nil {
		c.errc("validation.rule.condition_invalid", p, "condizione non valida: %v", err)
	}
}

// checkRules controlla le regole di automazione: chiavi, eventi, condizioni e azioni.
func (c *defCheck) checkRules() {
	ruleKeys := map[string]bool{}
	for i, r := range c.w.Rules {
		path := fmt.Sprintf("rules[%d]", i)
		if !gateKeyRe.MatchString(r.Key) {
			c.errc("validation.rule.key_invalid", path+".key", "chiave %q non valida (minuscole, cifre e _)", r.Key)
		}
		if ruleKeys[r.Key] {
			c.errc("validation.rule.key_duplicate", path+".key", "regola %q ripetuta", r.Key)
		}
		ruleKeys[r.Key] = true
		ev, err := ParseRuleEvent(r.On)
		switch {
		case err != nil:
			c.errc("validation.rule.event_invalid", path+".on", "evento %q non valido: %v", r.On, err)
		case ev.Kind == "enter" || ev.Kind == "exit":
			if !c.hasPhase(ev.Phase) {
				c.errc("validation.rule.phase_unknown", path+".on", "la fase %q non esiste", ev.Phase)
			}
		}
		c.ruleCond(path+".when", r.When)
		if len(r.Actions) == 0 {
			c.errc("validation.rule.no_actions", path+".actions", "la regola non fa nulla: aggiungi almeno un'azione")
		}
		for j, a := range r.Actions {
			ap := fmt.Sprintf("%s.actions[%d]", path, j)
			c.checkRuleAction(ap, a)
			c.ruleCond(ap+".when", a.When)
		}
	}
}

// checkRuleAction controlla il tipo e i parametri di un'azione di regola.
func (c *defCheck) checkRuleAction(ap string, a Action) {
	switch a.Kind {
	case "assign_role":
		if a.Role == "" {
			c.errc("validation.rule.role_required", ap+".role", "indica il ruolo da assegnare")
		}
		if (a.Group == "") == (a.Member == "") {
			c.errc("validation.rule.target_required", ap, "indica un gruppo oppure un membro")
		}
	case ActionSetPhase:
		// Il parametro mancante lo segnala validateRefs (param_required); qui la fase deve
		// esistere e almeno un passaggio non di sistema deve portarci.
		if to := strings.TrimSpace(a.Params["phase"]); to != "" {
			if !c.hasPhase(to) {
				c.errc("validation.rule.phase_target_unknown", ap+".params.phase", "la fase %q non esiste", to)
			} else if !slices.ContainsFunc(c.w.Transitions, func(t Transition) bool { return !t.System && strings.EqualFold(t.To, to) }) {
				c.warn(ap+".params.phase", "nessun passaggio porta alla fase %q: l'azione non si applicherà", to)
			}
		}
	case "":
		c.errc("validation.rule.kind_required", ap+".kind", "indica il tipo di azione")
	default:
		// Le azioni dei moduli si controllano in validateRefs, che conosce le registrazioni.
		if !gateKeyRe.MatchString(a.Kind) {
			c.errc("validation.rule.kind_invalid", ap+".kind", "tipo di azione %q non valido", a.Kind)
		}
	}
}

// missingParams elenca i parametri obbligatori (dallo schema registrato dall'azione) che mancano.
func (s *Service) missingParams(a Action) []ActionField {
	r := &s.editor
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []ActionField
	for _, sc := range append(append([]ActionSchema{}, automationSchemas...), r.actions...) {
		if sc.Kind != a.Kind {
			continue
		}
		for _, f := range sc.Fields {
			if !f.Required {
				continue
			}
			var v string
			switch f.Key {
			case "ref":
				v = a.Ref
			case "when":
				v = a.When
			case "group":
				v = a.Group
			case "member":
				v = a.Member
			case "role":
				v = a.Role
			default:
				v = a.Params[f.Key]
			}
			if v == "" {
				out = append(out, f)
			}
		}
	}
	return out
}

// RuleCodeError restituisce l'errore con code specifico della prima regola non valida, se c'è.
func RuleCodeError(ps []Problem) error {
	for _, p := range ps {
		if p.Level == "error" && strings.HasPrefix(p.Code, "validation.rule.") {
			return invalidCode(p.Code, p.Path, "%s", p.Msg)
		}
	}
	return nil
}

// --- Valutazioni sul progetto (docs/development/project-assessments.md) ---

type ruleTypeKey struct{}

// withRuleType mette nel contesto la chiave del tipo di elemento del processo che si valida:
// i controlli delle azioni dei moduli la leggono con RuleType (es. open_review, che si apre
// solo su certi tipi).
func withRuleType(ctx context.Context, tx pgx.Tx, typeID string) context.Context {
	var key string
	if typeID != "" {
		key, _ = processsql.New(tx).ElementTypeKeyByIDText(ctx, typeID)
	}
	return context.WithValue(ctx, ruleTypeKey{}, key)
}

// RuleType è la chiave del tipo di elemento del processo che si sta validando ("" se non noto).
func RuleType(ctx context.Context) string {
	k, _ := ctx.Value(ruleTypeKey{}).(string)
	return k
}

// RuleProblem è un problema di un controllo d'azione con un code proprio (validation.rule.xxx)
// al posto del generico validation.rule.param_invalid.
func RuleProblem(code, msg string) string { return code + ruleProblemSep + msg }

const ruleProblemSep = "\u0000"

func splitRuleProblem(m string) (code, msg string) {
	if c, rest, ok := strings.Cut(m, ruleProblemSep); ok {
		return c, rest
	}
	return "validation.rule.param_invalid", m
}
