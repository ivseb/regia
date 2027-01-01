package todo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	demandhttp "regia/internal/api/demand"
	reviewshttp "regia/internal/api/reviews"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/reviews"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/strictjson"
)

// actionEnv è ciò che serve a un'azione: la transazione, chi la chiede e la sua lingua.
type actionEnv struct {
	s     *Server
	ctx   context.Context
	tx    pgx.Tx
	actor engine.Actor
	lang  string
	dry   bool
}

// t traduce nella lingua di chi chiede.
func (e *actionEnv) t(key string, p ...i18n.P) string { return i18n.T(e.lang, key, p...) }

// actionLink dice dove vedere il risultato; l'interfaccia lo traduce in un indirizzo.
type actionLink struct {
	Kind string `json:"kind"` // process | template | proposal | vulns | requirement
	Key  string `json:"key,omitempty"`
	// Extra: un secondo dato per l'indirizzo (la normativa di un requisito).
	Extra string `json:"extra,omitempty"`
}

// actionResult è l'esito di un'anteprima o di una conferma.
type actionResult struct {
	Action    string   `json:"action"`
	Sentences []string `json:"sentences"`
	Warnings  []string `json:"warnings"`
	// NeedsApproval: la modifica è sensibile e chi la fa non amministra: diventa una proposta che un
	// secondo responsabile approva. Alla conferma ProposalID dà il link a /settings/proposals/{id}.
	NeedsApproval bool           `json:"needs_approval"`
	ProposalID    string         `json:"proposal_id,omitempty"`
	Applied       bool           `json:"applied"` // la conferma è stata eseguita
	Links         []actionLink   `json:"links"`
	Data          map[string]any `json:"data"`

	entityType, entityID string
}

func (r *actionResult) say(s string) { r.Sentences = append(r.Sentences, s) }

// readyAction è una riga del registro: il nome nell'indirizzo, l'azione di audit (scritta per
// intero, perché il controllo delle etichette la trovi) e la funzione.
type readyAction struct {
	name  string
	audit string
	run   func(e *actionEnv, raw json.RawMessage) (*actionResult, error)
}

func (s *Server) readyActions() []readyAction {
	return []readyAction{
		newReadyAction("question", "ready_action.question", (*actionEnv).domanda),
		newReadyAction("field", "ready_action.field", (*actionEnv).requiredField),
		newReadyAction("sla", "ready_action.sla", (*actionEnv).slaVulnerability),
		newReadyAction("regulation", "ready_action.regulation", (*actionEnv).applicationRegulation),
		newReadyAction("back", "ready_action.back", (*actionEnv).handoffBack),
	}
}

var errActionDry = errors.New("anteprima")

func (s *Server) readyActionsPage(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/ready-actions/{name}/preview", shared.InTenant(s.previewReadyAction))
	mux.HandleFunc("POST /api/v1/ready-actions/{name}", shared.InTenant(s.runReadyAction))
}

// previewReadyAction mostra che cosa farebbe un'azione pronta con i dati indicati, senza applicarla: le modifiche si annullano insieme alla richiesta.
func (s *Server) previewReadyAction(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.actionDo(w, r, p, true)
}

// runReadyAction esegue un'azione pronta con i dati indicati e risponde con l'esito (frasi, avvisi, collegamenti); un nome sconosciuto dà «non trovato».
func (s *Server) runReadyAction(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.actionDo(w, r, p, false)
}

func (s *Server) actionDo(w http.ResponseWriter, r *http.Request, p *auth.Principal, dry bool) {
	i := slices.IndexFunc(s.readyActions(), func(a readyAction) bool { return a.name == r.PathValue("name") })
	if i < 0 {
		shared.WriteProblem(w, r, http.StatusNotFound, "element.not_found", "azione inesistente")
		return
	}
	act := s.readyActions()[i]
	var raw json.RawMessage
	if !shared.DecodeJSON(w, r, &raw) {
		return
	}
	var out *actionResult
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		actor := shared.ActorOf(r, p)
		lang, _ := i18n.MemberLang(r.Context(), tx, actor.MemberID)
		e := &actionEnv{s: s, ctx: r.Context(), tx: tx, actor: actor, lang: lang, dry: dry}
		res, err := act.run(e, raw)
		if err != nil {
			return err
		}
		res.Action, res.Applied = act.name, !dry
		if res.Sentences == nil {
			res.Sentences = []string{}
		}
		if res.Warnings == nil {
			res.Warnings = []string{}
		}
		if res.Links == nil {
			res.Links = []actionLink{}
		}
		if res.Data == nil {
			res.Data = map[string]any{}
		}
		if res.ProposalID != "" {
			res.Links = append(res.Links, actionLink{Kind: "proposal", Key: res.ProposalID})
		}
		// L'audit porta l'input e il risultato; nell'anteprima si annulla insieme al resto.
		var input any
		_ = json.Unmarshal(raw, &input)
		if err := audit.AppendPayload(e.ctx, tx, audit.Event{Action: act.audit, EntityType: res.entityType, EntityID: res.entityID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			readyActionAudit{Input: input, Result: res.Data, NeedsApproval: res.NeedsApproval, ProposalID: res.ProposalID}); err != nil {
			return err
		}
		if dry {
			res.ProposalID = "" // la proposta dell'anteprima non esiste: si annulla
			res.Links = slices.DeleteFunc(res.Links, func(l actionLink) bool { return l.Kind == "proposal" })
			out = res
			return errActionDry
		}
		out = res
		return nil
	})
	if err != nil && !(dry && errors.Is(err, errActionDry)) {
		s.actionError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// actionError traduce gli errori delle funzioni composte: bozze dei processi con i loro problemi,
// questionari non validi, errori del dominio.
func (s *Server) actionError(w http.ResponseWriter, r *http.Request, err error) {
	var wp *configurationhttp.ProblemsErr
	if errors.As(err, &wp) {
		(&configurationhttp.Server{State: s.State}).ProblemsError(w, r, wp.Err, wp.Problems)
		return
	}
	(&reviewshttp.Server{State: s.State}).ReviewsError(w, r, err)
}

// Il registro lega il tipo del corpo all’azione che lo esegue. La stessa
// decodifica rigorosa vale per l’anteprima e per la conferma.
func newReadyAction[T any](name, audit string, run func(*actionEnv, T) (*actionResult, error)) readyAction {
	return readyAction{name: name, audit: audit, run: func(e *actionEnv, raw json.RawMessage) (*actionResult, error) {
		var in T
		if err := strictjson.Unmarshal(raw, &in); err != nil {
			return nil, engine.InvalidValue("input", "dati non validi: %v", err)
		}
		return run(e, in)
	}}
}

// azioneDone completa un risultato con l'esito dei quattro occhi: se la modifica è diventata una
// proposta lo dice con la frase fissa, altrimenti niente.
func (e *actionEnv) approvazione(res *actionResult, sub *engine.Submission) {
	if sub == nil || sub.ProposalID == "" {
		return
	}
	res.NeedsApproval, res.ProposalID = true, sub.ProposalID
	if e.dry {
		res.say(e.t("ready_action.approval"))
	} else {
		res.say(e.t("ready_action.proposal"))
	}
}

// processEdit è l'esito di una modifica di un processo: bozza salvata e pubblicazione fatta o proposta.
type processEdit struct {
	info    *engine.ProcessInfo
	version int
	// moves: richieste ferme per fase che passano alla versione nuova (regola predefinita del motore).
	moves []engine.PhaseMove
	total int
	sub   *engine.Submission
}

// editProcess è il percorso comune delle azioni sui processi: parte dalla versione in vigore,
// applica la modifica, salva la bozza (SaveDraft) e pubblica (PublishWith, tramite i quattro occhi per
// la voce `process_publish`) con la regola di transizione che il motore calcola da solo
// (DefaultTransitionRule): le richieste ferme in una fase di cui cambiano i passaggi in uscita
// passano alla versione nuova. Rifiuta un processo con una bozza aperta.
func (e *actionEnv) editProcess(ref, notes string, mutate func(w *engine.Workflow) error) (*processEdit, error) {
	pi, err := e.s.Engine.GetProcess(e.ctx, e.tx, e.actor, strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if pi.Draft != nil {
		return nil, engine.InvalidCode("validation.ready_action.draft_open", "process", "il processo ha una bozza non pubblicata: pubblicala o scartala, poi riprova")
	}
	if pi.Current == nil {
		return nil, engine.InvalidCode("validation.ready_action.no_version", "process", "il processo non ha una versione pubblicata")
	}
	raw, _ := json.Marshal(pi.Current)
	w, err := engine.DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	prev, err := engine.DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	if err := mutate(w); err != nil {
		return nil, err
	}
	def, _ := json.Marshal(w)
	if _, err := e.s.Engine.SaveDraft(e.ctx, e.tx, e.actor, pi.Key, def, notes); err != nil {
		return nil, err
	}
	rule := engine.DefaultTransitionRule(prev, w)
	pv, err := e.s.Engine.PreviewPublish(e.ctx, e.tx, e.actor, pi.Key, engine.PublishInput{Notes: notes, Transition: &rule})
	if err != nil {
		return nil, err
	}
	if engine.HasErrors(pv.Problems) {
		return nil, &configurationhttp.ProblemsErr{Err: engine.InvalidCode("validation.ready_action.draft_invalid", "process", "la bozza non si può pubblicare: correggi i problemi"), Problems: pv.Problems}
	}
	out := &processEdit{info: pi, version: pv.Version}
	byPhase := map[string]int{}
	for _, g := range pv.Plan.Groups {
		if g.Mode == engine.ModeAuto && !g.Missing && g.Count > 0 {
			byPhase[g.Phase] += g.Count
			out.total += g.Count
		}
	}
	for ph, n := range byPhase {
		out.moves = append(out.moves, engine.PhaseMove{Phase: ph, Count: n})
	}
	slices.SortFunc(out.moves, func(a, b engine.PhaseMove) int { return strings.Compare(a.Phase, b.Phase) })
	out.sub, err = e.s.FourEyes.SubmitOrApply(e.ctx, e.tx, e.actor, configurationhttp.VProcessPublish, pi.Key, configurationhttp.PublishBody{Notes: notes, Transition: &rule})
	return out, err
}

// processPhrases aggiunge la versione nuova e lo spostamento delle richieste ferme.
func (e *actionEnv) processPhrases(res *actionResult, pe *processEdit) {
	res.say(e.t("ready_action.process.version", i18n.P{"n": pe.version, "process": pe.info.Name}))
	for _, m := range pe.moves {
		key := "ready_action.process.moves.other"
		if m.Count == 1 {
			key = "ready_action.process.moves.one"
		}
		res.say(e.t(key, i18n.P{"n": m.Count, "phase": m.Phase}))
	}
	if len(pe.moves) == 0 {
		res.say(e.t("ready_action.process.none"))
	}
	e.approvazione(res, pe.sub)
	res.Links = append(res.Links, actionLink{Kind: "process", Key: pe.info.Key})
	res.entityType, res.entityID = "process", pe.info.ID
	res.Data["process"], res.Data["version"], res.Data["moved"] = pe.info.Key, pe.version, pe.total
}

func newActionResult() *actionResult {
	return &actionResult{Sentences: []string{}, Warnings: []string{}, Links: []actionLink{}, Data: map[string]any{}}
}

type questionIn struct {
	Template string   `json:"template"`       // chiave del modello di questionario
	Mode     string   `json:"mode"`           // add | remove
	Label    string   `json:"label"`          // testo della domanda (add)
	Type     string   `json:"type"`           // yes_no | text | single (add)
	Required bool     `json:"required"`       // obbligatoria (add)
	Options  []string `json:"options"`        // scelte (single)
	Section  string   `json:"section"`        // sezione (add); vuoto = l'ultima
	Question string   `json:"question"`       // chiave della domanda (remove)
	Help     string   `json:"help,omitempty"` // spiegazione breve (add)
}

// domanda: bozza del modello e pubblicazione con le stesse funzioni dell'editor dei questionari.
// Il permesso è quello del modello (CanConfigure review_template): chi guida il team valutatore
// dei tipi che lo usano.
func (e *actionEnv) domanda(in questionIn) (*actionResult, error) {
	key := strings.TrimSpace(in.Template)
	if key == "" {
		return nil, engine.Required("template", "scegli il questionario")
	}
	tpl, err := e.s.Reviews.Template(e.ctx, e.tx, e.actor, key)
	if err != nil {
		return nil, err
	}
	if !tpl.CanEdit {
		return nil, engine.ErrForbidden
	}
	if tpl.Draft != nil {
		return nil, engine.InvalidCode("validation.ready_action.template_draft_open", "template", "il questionario ha una bozza non pubblicata: pubblicala o scartala, poi riprova")
	}
	if tpl.Current == nil || tpl.Current.Definition == nil {
		return nil, engine.InvalidCode("validation.ready_action.template_no_version", "template", "il questionario non ha una versione pubblicata")
	}
	// Una copia della definizione in vigore: la bozza parte da lì.
	b, _ := json.Marshal(tpl.Current.Definition)
	var def reviews.Definition
	if err := json.Unmarshal(b, &def); err != nil {
		return nil, err
	}
	res := newActionResult()
	name := tpl.Current.Name
	switch in.Mode {
	case "add":
		if err := e.addQuestion(&def, in, name, res); err != nil {
			return nil, err
		}
	case "remove":
		if err := e.removeQuestion(&def, in, name, res); err != nil {
			return nil, err
		}
	default:
		return nil, engine.InvalidValue("mode", "scegli se aggiungere o togliere una domanda")
	}
	notes := e.t("ready_action.question.note", i18n.P{"template": name})
	out, _ := json.Marshal(def)
	if _, err := e.s.Reviews.SaveTemplateDraft(e.ctx, e.tx, e.actor, key, out, notes); err != nil {
		return nil, err
	}
	pub, err := e.s.Reviews.PublishTemplate(e.ctx, e.tx, e.actor, key, "")
	if err != nil {
		return nil, err
	}
	res.say(e.t("ready_action.question.version", i18n.P{"n": pub.Current.Version}))
	if n := tpl.Current.Reviews; n > 0 {
		k := "ready_action.question.open.other"
		if n == 1 {
			k = "ready_action.question.open.one"
		}
		res.say(e.t(k, i18n.P{"n": n}))
	}
	res.Links = append(res.Links, actionLink{Kind: "template", Key: key})
	res.entityType = "questionnaire_template"
	res.Data["template"], res.Data["version"], res.Data["mode"] = key, pub.Current.Version, in.Mode
	return res, nil
}

var questionKinds = map[string]string{"yes_no": reviews.QYesNo, "text": reviews.QText, "single": reviews.QSingle}

func (e *actionEnv) addQuestion(def *reviews.Definition, in questionIn, tpl string, res *actionResult) error {
	label := strings.TrimSpace(in.Label)
	if label == "" {
		return engine.Required("label", "scrivi la domanda")
	}
	if len([]rune(label)) > 300 {
		return engine.TooLong("label", 300, "la domanda è troppo lunga")
	}
	qt, ok := questionKinds[in.Type]
	if !ok {
		return engine.InvalidValue("type", "scegli il tipo di risposta: sì o no, testo o scelta")
	}
	q := reviews.Question{Label: label, Type: qt, Required: in.Required, Help: strings.TrimSpace(in.Help)}
	typeText := e.t("ready_action.question.type." + in.Type)
	switch qt {
	case reviews.QText:
		q.Multiline = true
	case reviews.QSingle:
		var seen []string
		for _, o := range in.Options {
			o = strings.TrimSpace(o)
			if o == "" || slices.Contains(seen, o) {
				continue
			}
			seen = append(seen, o)
		}
		if len(seen) < 2 || len(seen) > 20 {
			return engine.InvalidCode("validation.ready_action.question_choices", "options", "una domanda a scelta ha da 2 a 20 risposte possibili")
		}
		used := []string{}
		for _, o := range seen {
			v, err := demandhttp.FreeKey(demandhttp.SlugOf(o), func(k string) (bool, error) { return slices.Contains(used, k), nil })
			if err != nil {
				return err
			}
			used = append(used, v)
			q.Options = append(q.Options, reviews.Option{Value: v, Label: o})
		}
		typeText = e.t("ready_action.question.type.single", i18n.P{"options": strings.Join(seen, ", ")})
	}
	// La sezione: quella scelta, altrimenti l'ultima; se il modello non ne ha, una nuova.
	si := len(def.Sections) - 1
	if sec := strings.TrimSpace(in.Section); sec != "" {
		if si = slices.IndexFunc(def.Sections, func(s reviews.Section) bool { return s.Key == sec }); si < 0 {
			return engine.NotFound("section", "section", "sezione inesistente")
		}
	}
	if si < 0 {
		def.Sections = append(def.Sections, reviews.Section{Key: "domande", Title: e.t("ready_action.question.section")})
		si = 0
	}
	q.Key, _ = demandhttp.FreeKey(demandhttp.SlugOf(label), func(k string) (bool, error) {
		for _, s := range def.Sections {
			if slices.ContainsFunc(s.Questions, func(x reviews.Question) bool { return x.Key == k }) {
				return true, nil
			}
		}
		return false, nil
	})
	def.Sections[si].Questions = append(def.Sections[si].Questions, q)
	req := e.t("ready_action.question.optional")
	if in.Required {
		req = e.t("ready_action.question.mandatory")
	}
	res.say(e.t("ready_action.question.add", i18n.P{"template": tpl, "label": label, "type": typeText, "required": req, "section": def.Sections[si].Title}))
	res.Data["question"] = q.Key
	return nil
}

func (e *actionEnv) removeQuestion(def *reviews.Definition, in questionIn, tpl string, res *actionResult) error {
	key := strings.TrimSpace(in.Question)
	if key == "" {
		return engine.Required("question", "scegli la domanda da togliere")
	}
	for si := range def.Sections {
		sec := &def.Sections[si]
		qi := slices.IndexFunc(sec.Questions, func(q reviews.Question) bool { return q.Key == key })
		if qi < 0 {
			continue
		}
		label := sec.Questions[qi].Label
		// Una domanda citata da altre (visibilità, prescrizioni) non si toglie da qui: la citazione si romperebbe.
		for _, s2 := range def.Sections {
			for _, q2 := range s2.Questions {
				if q2.Key != key && quoteKey(q2.VisibleWhen, key) {
					return engine.InvalidParams("validation.ready_action.question_used", "question", map[string]any{"label": q2.Label}, "la domanda «%s» dipende da questa: modifica prima quella", q2.Label)
				}
			}
			if quoteKey(s2.VisibleWhen, key) {
				return engine.InvalidParams("validation.ready_action.question_used", "question", map[string]any{"label": s2.Title}, "la sezione «%s» dipende da questa domanda", s2.Title)
			}
		}
		for _, d := range def.Derivations {
			if quoteKey(d.When, key) {
				return engine.InvalidParams("validation.ready_action.question_used", "question", map[string]any{"label": d.Text}, "una prescrizione («%s») dipende da questa domanda", d.Text)
			}
		}
		sec.Questions = slices.Delete(sec.Questions, qi, qi+1)
		if len(sec.Questions) == 0 {
			if len(def.Sections) == 1 {
				return engine.InvalidCode("validation.ready_action.question_last", "question", "è l'ultima domanda del questionario: un questionario ne ha almeno una")
			}
			def.Sections = slices.Delete(def.Sections, si, si+1)
		}
		res.say(e.t("ready_action.question.remove", i18n.P{"template": tpl, "label": label}))
		res.Data["question"] = key
		return nil
	}
	return engine.NotFound("question", "question", "domanda inesistente")
}

// quoteKey dice se una condizione nomina la domanda (parola intera).
func quoteKey(cond, key string) bool {
	if cond == "" {
		return false
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(cond), func(r rune) bool {
		return !(r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.')
	}) {
		if w == key || strings.HasSuffix(w, "."+key) {
			return true
		}
	}
	return false
}

// readyActionAudit è il contenuto del registro per un'azione pronta. Input e risultato sono contenuto libero
// dell'azione (ognuna ha il suo), per questo restano valori generici.
type readyActionAudit struct {
	Input         any    `json:"input"`
	Result        any    `json:"result"`
	NeedsApproval bool   `json:"needs_approval"`
	ProposalID    string `json:"proposal_id"`
}
