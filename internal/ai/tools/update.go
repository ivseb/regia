package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/engine"
	"regia/internal/modules/projects"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// update: titolo, testo, assegnatario, responsabile, campi del tipo, fase
// ---------------------------------------------------------------------

// updateIn è l'input di «update». Il modello indica le persone per nome o email e i campi per
// chiave o nome; Prepare li risolve, e l'input normalizzato che arriva ad Apply ha gli id dei
// membri, le chiavi vere dei campi, la fase di arrivo e la versione letta.
type updateIn struct {
	Element  string   `json:"element"`
	Title    *string  `json:"title,omitempty"`
	Body     *string  `json:"text,omitempty"`
	Assignee *string  `json:"assignee,omitempty"`
	Manager  *string  `json:"manager,omitempty"`
	Fields   fieldsIn `json:"fields,omitempty"`
	Phase    string   `json:"phase,omitempty"`
	Comment  string   `json:"comment,omitempty"`
	Version  int      `json:"version,omitempty"`
}

// fieldsIn sono i valori dei campi: un oggetto, accettato anche come testo JSON (alcuni modelli
// passano così gli oggetti annidati).
type fieldsIn map[string]any

func (f *fieldsIn) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		if strings.TrimSpace(s) == "" {
			*f = nil
			return nil
		}
		b = []byte(s)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return errors.New("«fields» va dato come oggetto, per esempio {\"priorita\": \"Alta\"}")
	}
	*f = m
	return nil
}

// Come si cambia l'assegnatario: voce di piano dei progetti, lavoro dei team e richieste.
const (
	assignPlanItem = "plan_item"
	assignWork     = "work"
)

func assignKind(ctx context.Context, s *Services, tx pgx.Tx, el *engine.Element) (string, error) {
	if s.Projects != nil {
		if ok, err := s.Projects.IsPlanItem(ctx, tx, el.ID); err != nil || ok {
			return assignPlanItem, err
		}
	}
	if s.Work != nil {
		if ok, err := s.Work.Assignable(ctx, tx, el); err != nil || ok {
			return assignWork, err
		}
	}
	return "", nil
}

// managerRole è il ruolo del responsabile sul tipo (progetti e programmi), se il modulo c'è.
func managerRole(s *Services, el *engine.Element) string {
	if s.Projects == nil {
		return ""
	}
	return projects.ManagerRole(el.TypeKey)
}

func prepareUpdate(ctx context.Context, s *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error) {
	var x updateIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	el, err := readable(ctx, s, tx, env, x.Element)
	if err != nil {
		return nil, err
	}
	key := ref(el).Key
	x.Phase, x.Comment = strings.TrimSpace(x.Phase), strings.TrimSpace(x.Comment)
	if err := checkUpdateInput(&x); err != nil {
		return nil, err
	}
	p := &updatePrep{s: s, tx: tx, env: env, el: el, x: &x, key: key}

	if x.Title != nil {
		p.what = append(p.what, fmt.Sprintf("titolo «%s»", clip.Ellipsis(*x.Title, 120)))
	}
	if x.Body != nil {
		p.what = append(p.what, "nuovo testo")
	}

	// Persone: sul lavoro dei team e sulle richieste il responsabile è l'assegnatario; su
	// progetti e programmi è il project (program) manager.
	if p.kind, err = assignKind(ctx, s, tx, el); err != nil {
		return nil, err
	}
	p.role = managerRole(s, el)
	if err := p.preparePeopleAndFields(ctx); err != nil {
		return nil, err
	}
	// Il motore controlla senza scrivere permesso, valori e obbligatori, come farà alla conferma.
	if x.Title != nil || x.Body != nil || len(x.Fields) > 0 || (x.Assignee != nil && p.kind == assignWork) {
		if err := s.Engine.CheckUpdate(ctx, tx, env.Actor, el, engine.UpdateInput{Version: el.Version, Fields: x.Fields}); err != nil {
			return nil, engineInputError(err, key)
		}
	}

	if x.Phase != "" {
		label, err := checkPhase(ctx, s, tx, env, el, &x)
		if err != nil {
			return nil, err
		}
		p.what = append(p.what, label)
	} else if x.Comment != "" {
		return nil, bad("il commento accompagna un passaggio di fase: per un commento e basta usa comment")
	}

	// La versione letta adesso: se l'elemento cambia prima della conferma, la proposta non si applica.
	x.Element, x.Version = el.ID, el.Version
	return &Result{Refs: []Ref{ref(el)}, Input: normalized(x),
		Summary: fmt.Sprintf("Aggiornare %s: %s", key, strings.Join(p.what, "; "))}, nil
}

// checkUpdateInput verifica che la proposta cambi qualcosa e che titolo, testo e commento siano di misura.
func checkUpdateInput(x *updateIn) error {
	if x.Title == nil && x.Body == nil && x.Assignee == nil && x.Manager == nil && len(x.Fields) == 0 && x.Phase == "" {
		return bad("indica che cosa cambiare: title, text, assignee, manager, fields o phase")
	}
	if x.Title != nil && (strings.TrimSpace(*x.Title) == "" || utf8.RuneCountInString(*x.Title) > 500) {
		return bad("titolo vuoto o troppo lungo")
	}
	if x.Body != nil && utf8.RuneCountInString(*x.Body) > 20000 {
		return bad("testo troppo lungo")
	}
	if utf8.RuneCountInString(x.Comment) > 10000 {
		return bad("commento troppo lungo")
	}
	return nil
}

// preparePeopleAndFields prepara assegnatario, responsabile e campi, nell'ordine in cui compaiono nel riepilogo.
func (p *updatePrep) preparePeopleAndFields(ctx context.Context) error {
	if err := p.mergeManagerIntoAssignee(); err != nil {
		return err
	}
	if p.x.Assignee != nil {
		if err := p.prepareAssignee(ctx); err != nil {
			return err
		}
	}
	if p.x.Manager != nil {
		if err := p.prepareManager(ctx); err != nil {
			return err
		}
	}
	if len(p.x.Fields) > 0 {
		return p.prepareFields(ctx)
	}
	return nil
}

// mergeManagerIntoAssignee: dove non c'è un responsabile ma un assegnatario, chi chiede «manager» intende l'assegnatario.
func (p *updatePrep) mergeManagerIntoAssignee() error {
	x := p.x
	if x.Manager != nil && p.role == "" && p.kind != "" {
		if x.Assignee != nil && !strings.EqualFold(strings.TrimSpace(*x.Assignee), strings.TrimSpace(*x.Manager)) {
			return bad("su %s responsabile e assegnatario sono la stessa persona: indicane una sola", p.key)
		}
		x.Assignee, x.Manager = x.Manager, nil
	}
	return nil
}

// prepareFields risolve i campi indicati (valori e opzioni) e ne aggiunge le etichette al riepilogo.
func (p *updatePrep) prepareFields(ctx context.Context) error {
	d, err := p.loadDefs(ctx)
	if err != nil {
		return err
	}
	fields, labels, err := resolveFields(ctx, p.tx, p.env, p.el, d, p.x.Fields)
	if err != nil {
		return err
	}
	p.x.Fields = fields
	p.what = append(p.what, labels...)
	return nil
}

// updatePrep è lo stato della preparazione di una modifica: l'elemento, che cosa cambia e come si assegna.
type updatePrep struct {
	s      *Services
	tx     pgx.Tx
	env    Env
	el     *engine.Element
	x      *updateIn
	key    string
	kind   string
	role   string
	what   []string
	defs   []engine.FieldDef
	loaded bool
}

// loadDefs legge i campi del tipo una volta sola, solo se servono.
func (p *updatePrep) loadDefs(ctx context.Context) ([]engine.FieldDef, error) {
	if !p.loaded {
		d, err := engine.TypeFieldDefs(ctx, p.tx, p.el.TypeID)
		if err != nil {
			return nil, err
		}
		p.defs, p.loaded = d, true
	}
	return p.defs, nil
}

// prepareAssignee risolve la persona indicata come assegnatario e controlla il permesso di cambiarlo.
func (p *updatePrep) prepareAssignee(ctx context.Context) error {
	x, el, key := p.x, p.el, p.key
	if p.kind == "" {
		if p.role != "" {
			return bad("%s è un %s: la persona che lo guida è il responsabile, usa «manager»", key, el.TypeName)
		}
		d, err := p.loadDefs(ctx)
		if err != nil {
			return err
		}
		return bad("%s (%s) non ha un assegnatario%s", key, el.TypeName, memberFieldsHint(d))
	}
	id, name := "", "nessuno"
	if strings.TrimSpace(*x.Assignee) != "" {
		var err error
		if id, name, err = resolveMember(ctx, p.tx, p.env, *x.Assignee); err != nil {
			return err
		}
	}
	if p.kind == assignPlanItem {
		if ok, err := p.s.Projects.CanAssignItem(ctx, p.tx, p.env.Actor, el.ID); err != nil {
			return err
		} else if !ok {
			return bad("non hai il permesso di cambiare l'assegnatario di %s", key)
		}
	}
	x.Assignee = &id
	p.what = append(p.what, "assegnatario: "+name+before(memberName(ctx, p.tx, sqlval.Deref(el.AssigneeID)), name))
	return nil
}

// prepareManager risolve la persona indicata come responsabile e controlla il permesso di cambiarlo.
func (p *updatePrep) prepareManager(ctx context.Context) error {
	x, el, key := p.x, p.el, p.key
	if p.role == "" {
		d, err := p.loadDefs(ctx)
		if err != nil {
			return err
		}
		return bad("%s (%s) non ha un responsabile da cambiare%s", key, el.TypeName, memberFieldsHint(d))
	}
	if strings.TrimSpace(*x.Manager) == "" {
		return bad("il responsabile di %s è obbligatorio: indica una persona", key)
	}
	if ok, err := p.s.Projects.CanSetManager(ctx, p.tx, p.env.Actor, el); err != nil {
		return err
	} else if !ok {
		return bad("non hai il permesso di cambiare il responsabile di %s", key)
	}
	id, name, err := resolveMember(ctx, p.tx, p.env, *x.Manager)
	if err != nil {
		return err
	}
	x.Manager = &id
	p.what = append(p.what, "responsabile: "+name+before(currentManager(ctx, p.tx, el.ID, p.role), name))
	return nil
}

// checkPhase trova il passaggio verso la fase indicata fra quelli che la persona può avviare.
func checkPhase(ctx context.Context, s *Services, tx pgx.Tx, env Env, el *engine.Element, x *updateIn) (string, error) {
	key := ref(el).Key
	avail, err := s.Engine.Available(ctx, tx, env.Actor, el)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(avail, func(t engine.TransitionView) bool {
		return strings.EqualFold(t.To, x.Phase) || (t.Label != "" && strings.EqualFold(t.Label, x.Phase))
	})
	if i < 0 {
		if len(avail) == 0 {
			return "", bad("da «%s» %s non ha passaggi di fase che tu possa avviare", el.State, key)
		}
		var names []string
		for _, t := range avail {
			names = append(names, t.To)
		}
		return "", bad("da «%s» %s non passa a «%s»; fasi possibili: %s", el.State, key, clip.Ellipsis(x.Phase, 80), strings.Join(names, ", "))
	}
	tr := avail[i]
	var blocked []string
	for _, g := range tr.Gates {
		// I campi obbligatori della fase possono arrivare con la stessa proposta: li controlla il
		// motore alla conferma, dopo averli scritti.
		if g.Passed || (len(x.Fields) > 0 && (g.Key == "required_fields" || g.Key == "outcome_fields")) {
			continue
		}
		blocked = append(blocked, g.Message)
	}
	if len(blocked) > 0 {
		return "", bad("il passaggio di %s a «%s» è bloccato: %s", key, tr.To, strings.Join(blocked, "; "))
	}
	if tr.CommentRequired && x.Comment == "" {
		return "", bad("il passaggio di %s a «%s» chiede un commento: indicalo in «comment»", key, tr.To)
	}
	x.Phase = tr.To
	label := fmt.Sprintf("fase: %s → %s", el.State, tr.To)
	if x.Comment != "" {
		label += fmt.Sprintf(" (commento «%s»)", clip.Ellipsis(x.Comment, 200))
	}
	return label, nil
}

func applyUpdate(ctx context.Context, s *Services, env Env, in json.RawMessage) (*Result, error) {
	var x updateIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	var el *engine.Element
	err := s.DB.InTenant(ctx, env.TenantID, db.TenantOpts{Member: env.Actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		if el, err = s.Engine.Get(ctx, tx, env.Actor, x.Element); err != nil {
			return err
		}
		if el.Version != x.Version {
			return engine.ErrConflict
		}
		// Prima titolo, testo e campi (Update blocca la riga e ricontrolla la versione), poi le
		// persone e per ultima la fase, che vede i campi appena scritti. I permessi li
		// ricontrollano i servizi, con l'attore della persona.
		if x.Title != nil || x.Body != nil || len(x.Fields) > 0 {
			if el, err = s.Engine.Update(ctx, tx, env.Actor, el.ID, engine.UpdateInput{Version: el.Version, Title: x.Title, BodyText: x.Body, Fields: x.Fields}); err != nil {
				return err
			}
		}
		if x.Assignee != nil {
			if err := applyAssignee(ctx, s, tx, env, el, *x.Assignee); err != nil {
				return err
			}
		}
		if x.Manager != nil {
			if s.Projects == nil {
				return bad("%s non ha un responsabile da cambiare", ref(el).Key)
			}
			if _, err := s.Projects.SetManager(ctx, tx, env.Actor, el.ID, *x.Manager, 0); err != nil {
				return err
			}
		}
		if x.Phase != "" {
			if _, err := s.Engine.Transition(ctx, tx, env.Actor, el.ID, x.Phase, x.Comment, engine.TransitionOpts{}); err != nil {
				return err
			}
		}
		el, err = s.Engine.Get(ctx, tx, env.Actor, el.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	r := ref(el)
	return &Result{Refs: []Ref{r}, Data: r, Summary: "Aggiornato " + r.Key}, nil
}

// applyAssignee cambia l'assegnatario nel modo che l'elemento prevede (voce di piano o lavoro dei team), con i permessi della persona.
func applyAssignee(ctx context.Context, s *Services, tx pgx.Tx, env Env, el *engine.Element, assignee string) error {
	kind, err := assignKind(ctx, s, tx, el)
	if err != nil {
		return err
	}
	switch kind {
	case assignPlanItem:
		if _, err := s.Projects.UpdateItem(ctx, tx, env.Actor, el.ID, projects.ItemPatch{AssigneeID: &assignee}); err != nil {
			return err
		}
	case assignWork:
		if err := s.Engine.CheckUpdate(ctx, tx, env.Actor, el, engine.UpdateInput{}); err != nil {
			return err
		}
		if _, err := s.Work.SetAssignee(ctx, tx, env.Actor, el.ID, assignee, 0); err != nil {
			return err
		}
	default:
		return bad("%s non ha un assegnatario", ref(el).Key)
	}
	return nil
}

// engineInputError rende un rifiuto del motore leggibile dal modello, che può correggersi.
func engineInputError(err error, key string) error {
	var ve *engine.ValidationError
	switch {
	case errors.Is(err, engine.ErrForbidden):
		return bad("non hai il permesso di modificare %s", key)
	case errors.As(err, &ve):
		return bad("%s", ve.Error())
	}
	return err
}

// ---------------------------------------------------------------------
// Persone
// ---------------------------------------------------------------------

var meWords = []string{"me", "io", "me stesso", "me stessa", "myself"}

type person struct{ id, name, email string }

// people legge le righe delle due ricerche di persone, che hanno le stesse colonne.
func people[T aisql.FindMembersExactRow | aisql.FindMembersLikeRow](rows []T) []person {
	out := make([]person, len(rows))
	for i, r := range rows {
		m := aisql.FindMembersExactRow(r)
		out[i] = person{id: m.ID, name: m.DisplayName, email: m.Email}
	}
	return out
}

// resolveMember trova un solo membro attivo per id, nome o email (anche un pezzo del nome, se
// il nome intero non c'è). Nessuno o più di uno: un errore che il modello legge e corregge.
func resolveMember(ctx context.Context, tx pgx.Tx, env Env, who string) (string, string, error) {
	who = strings.TrimSpace(who)
	if slices.Contains(meWords, strings.ToLower(who)) {
		if env.Actor.MemberID == "" {
			return "", "", bad("«%s» vale solo per una persona", who)
		}
		return env.Actor.MemberID, memberName(ctx, tx, env.Actor.MemberID), nil
	}
	if who == "" || utf8.RuneCountInString(who) > 200 {
		return "", "", bad("indica la persona con il nome o l'email")
	}
	q := aisql.New(tx)
	exact, err := q.FindMembersExact(ctx, who)
	found := people(exact)
	if err == nil && len(found) == 0 {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(who) + "%"
		var rows []aisql.FindMembersLikeRow
		rows, err = q.FindMembersLike(ctx, like)
		found = people(rows)
	}
	if err != nil {
		return "", "", err
	}
	switch len(found) {
	case 0:
		return "", "", bad("nessuna persona attiva corrisponde a «%s»: usa il nome completo o l'email", clip.Ellipsis(who, 80))
	case 1:
		return found[0].id, found[0].name, nil
	}
	var names []string
	for i, p := range found {
		if i == 5 {
			names = append(names, "…")
			break
		}
		n := p.name
		if p.email != "" {
			n += " <" + p.email + ">"
		}
		names = append(names, n)
	}
	return "", "", bad("«%s» corrisponde a più persone (%s): indica il nome completo o l'email", clip.Ellipsis(who, 80), strings.Join(names, ", "))
}

func memberName(ctx context.Context, tx pgx.Tx, id string) string {
	if id == "" {
		return ""
	}
	name, _ := aisql.New(tx).MemberDisplayNameByText(ctx, id)
	return name
}

func currentManager(ctx context.Context, tx pgx.Tx, elementID, role string) string {
	shs, err := engine.Stakeholders(ctx, tx, elementID)
	if err != nil {
		return ""
	}
	var names []string
	for _, sh := range shs {
		if sh.Role == role && sh.Name != "" {
			names = append(names, sh.Name)
		}
	}
	return strings.Join(names, ", ")
}

// before è «(prima: X)» quando il valore cambia.
func before(old, now string) string {
	if old == "" {
		old = "nessuno"
	}
	if old == now {
		return " (è già così)"
	}
	return " (prima: " + old + ")"
}

// memberFieldsHint suggerisce i campi persona del tipo, se ce ne sono.
func memberFieldsHint(defs []engine.FieldDef) string {
	var keys []string
	for _, d := range defs {
		if d.DataType == "member" && !d.Archived {
			keys = append(keys, fmt.Sprintf("%s («%s»)", d.Key, d.Name))
		}
	}
	if len(keys) == 0 {
		return ""
	}
	return "; i campi persona del tipo, da indicare in «fields», sono: " + strings.Join(keys, ", ")
}

// ---------------------------------------------------------------------
// Campi del tipo
// ---------------------------------------------------------------------

// resolveFields porta le chiavi (o i nomi) dei campi alle chiavi vere del tipo e i valori alla
// forma del motore: persone e opzioni degli elenchi diventano id. Restituisce anche le righe del
// riepilogo («Priorità: Alta»). Il resto della validazione è del motore (CheckUpdate). I valori
// dipendono dal tipo di elemento (campi personalizzati): per questo restano mappe.
func resolveFields(ctx context.Context, tx pgx.Tx, env Env, el *engine.Element, defs []engine.FieldDef, in map[string]any) (map[string]any, []string, error) {
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := map[string]any{}
	var labels []string
	for _, k := range keys {
		i := slices.IndexFunc(defs, func(d engine.FieldDef) bool {
			return !d.Archived && (d.Key == k || strings.EqualFold(d.Key, strings.TrimSpace(k)) || strings.EqualFold(d.Name, strings.TrimSpace(k)))
		})
		if i < 0 {
			return nil, nil, bad("%s (%s) non ha il campo «%s»; %s", ref(el).Key, el.TypeName, clip.Ellipsis(k, 80), fieldList(defs))
		}
		d := defs[i]
		if _, dup := out[d.Key]; dup {
			return nil, nil, bad("il campo «%s» è indicato due volte", d.Name)
		}
		v, label, err := resolveValue(ctx, tx, env, d, in[k])
		if err != nil {
			return nil, nil, err
		}
		out[d.Key] = v
		labels = append(labels, d.Name+": "+label)
	}
	return out, labels, nil
}

func fieldList(defs []engine.FieldDef) string {
	var keys []string
	for _, d := range defs {
		if !d.Archived {
			keys = append(keys, fmt.Sprintf("%s («%s», %s)", d.Key, d.Name, d.DataType))
		}
	}
	if len(keys) == 0 {
		return "il tipo non ha campi"
	}
	if len(keys) > 40 {
		keys = append(keys[:40], "…")
	}
	return "campi del tipo: " + strings.Join(keys, ", ")
}

func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// resolveValue normalizza un valore per il campo (uno o, per i campi multipli, un elenco).
func resolveValue(ctx context.Context, tx pgx.Tx, env Env, d engine.FieldDef, v any) (any, string, error) {
	if emptyValue(v) {
		return nil, "vuoto", nil
	}
	list, isList := v.([]any)
	if !isList {
		list = []any{v}
	}
	if isList && !d.Multi && len(list) > 1 {
		return nil, "", bad("il campo «%s» accetta un solo valore", d.Name)
	}
	vals := make([]any, 0, len(list))
	var shown []string
	for _, one := range list {
		val, label, err := resolveOne(ctx, tx, env, d, one)
		if err != nil {
			return nil, "", err
		}
		vals = append(vals, val)
		shown = append(shown, label)
	}
	if !d.Multi {
		return vals[0], shown[0], nil
	}
	return vals, strings.Join(shown, ", "), nil
}

func resolveOne(ctx context.Context, tx pgx.Tx, env Env, d engine.FieldDef, v any) (any, string, error) {
	s, isText := v.(string)
	s = strings.TrimSpace(s)
	switch d.DataType {
	case "member":
		if !isText {
			return nil, "", bad("per «%s» serve una persona (nome o email)", d.Name)
		}
		id, name, err := resolveMember(ctx, tx, env, s)
		return id, name, err
	case "enum", "version":
		if !isText || d.OptionSetID == nil {
			return nil, "", bad("per «%s» serve il nome di un'opzione", d.Name)
		}
		rows, err := aisql.New(tx).EnumOptions(ctx, *d.OptionSetID)
		if err != nil {
			return nil, "", err
		}
		var names []string
		for _, o := range rows {
			if o.ID == strings.ToLower(s) || strings.EqualFold(o.Name, s) {
				return o.ID, o.Name, nil
			}
			names = append(names, o.Name)
		}
		return nil, "", bad("«%s» non è un'opzione di «%s»; opzioni: %s", clip.Ellipsis(s, 80), d.Name, strings.Join(names, ", "))
	case "boolean":
		if b, ok := v.(bool); ok {
			return b, yesNo(b), nil
		}
		switch strings.ToLower(s) {
		case "sì", "si", "vero", "true", "yes":
			return true, yesNo(true), nil
		case "no", "falso", "false":
			return false, yesNo(false), nil
		}
		return nil, "", bad("per «%s» serve sì o no", d.Name)
	}
	if isText {
		return s, "«" + clip.Ellipsis(s, 80) + "»", nil
	}
	if m, ok := v.(map[string]any); ok {
		return v, strings.TrimSpace(fmt.Sprintf("%v %v", m["amount"], m["currency"])), nil
	}
	return v, fmt.Sprint(v), nil
}

func yesNo(b bool) string {
	if b {
		return "sì"
	}
	return "no"
}
