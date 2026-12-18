package api

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/grc"
	"regia/internal/platform/i18n"
)

// Le altre quattro azioni pronte (docs/development/ready-actions.md). Il percorso comune dei processi
// (modificaProcesso) e il registro sono in ready_actions.go.

// ---------------------------------------------------------------------------
// 2. Rendi obbligatorio un campo da una fase

type campoIn struct {
	Process string `json:"process"` // chiave del processo
	Phase   string `json:"phase"`   // fase in cui si entra
	Field   string `json:"field"`   // chiave del campo del tipo (anche personalizzato)
}

// requiredField aggiunge, ai passaggi che entrano nella fase, il controllo (gate) «il campo è
// compilato»: lo stesso che si scrive a mano nell'editor dei processi. Poi bozza e pubblicazione.
func (e *actionEnv) requiredField(raw json.RawMessage) (*actionResult, error) {
	in, err := actionInput[campoIn](raw)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Process) == "" {
		return nil, engine.Required("process", "scegli il processo")
	}
	meta, err := e.s.eng.ProcessMeta(e.ctx, e.tx, e.actor, strings.TrimSpace(in.Process))
	if err != nil {
		return nil, err
	}
	fi := slices.IndexFunc(meta.Fields, func(f engine.MetaField) bool { return strings.EqualFold(f.Key, strings.TrimSpace(in.Field)) })
	if fi < 0 {
		return nil, engine.NotFound("field", "field", "campo inesistente nel tipo del processo")
	}
	field := meta.Fields[fi]
	res := newActionResult()
	var phase string
	var entering int
	pe, err := e.editProcess(in.Process, e.t("ready_action.field.note", i18n.P{"field": field.Name, "phase": strings.TrimSpace(in.Phase)}), func(w *engine.Workflow) error {
		pi := slices.IndexFunc(w.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, strings.TrimSpace(in.Phase)) })
		if pi < 0 {
			return engine.InvalidParams("validation.ready_action.phase_unknown", "phase", map[string]any{"phase": in.Phase}, "la fase %q non esiste nel processo", in.Phase)
		}
		phase = w.Phases[pi].Name
		cond := strings.ToLower(field.Key) + ": presente"
		gk := "richiesto_" + slugOf(field.Key)
		if len(gk) > 40 {
			gk = gk[:40]
		}
		gk, err := freeKey(gk, func(k string) (bool, error) {
			return slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == k }), nil
		})
		if err != nil {
			return err
		}
		w.Gates = append(w.Gates, engine.Gate{Key: gk, Name: e.t("ready_action.field.gate", i18n.P{"field": field.Name}), Condition: cond,
			Message: e.t("ready_action.field.message", i18n.P{"field": field.Name, "phase": phase})})
		for i := range w.Transitions {
			t := &w.Transitions[i]
			if strings.EqualFold(t.To, phase) && !slices.Contains(t.Gates, gk) {
				t.Gates = append(t.Gates, gk)
				entering++
			}
		}
		if entering == 0 {
			return engine.InvalidParams("validation.ready_action.field_no_step", "phase", map[string]any{"phase": phase}, "nessun passaggio entra nella fase %q: il controllo non avrebbe effetto", phase)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	k := "ready_action.field.sentence.other"
	if entering == 1 {
		k = "ready_action.field.sentence.one"
	}
	res.say(e.t(k, i18n.P{"field": field.Name, "phase": phase, "n": entering}))
	e.processPhrases(res, pe)
	res.Data["field"], res.Data["phase"], res.Data["transitions"] = field.Key, phase, entering
	return res, nil
}

// ---------------------------------------------------------------------------
// 5. Aggiungi un passaggio per tornare indietro

type backIn struct {
	Process string   `json:"process"`
	From    string   `json:"from"`  // fase da cui si torna indietro
	To      string   `json:"to"`    // fase in cui si torna
	Roles   []string `json:"roles"` // chi può farlo (ruoli sulla richiesta); vuoto = chi può modificarla
}

// handoffBack aggiunge un passaggio da X a Y nella bozza e pubblica spostando le richieste
// ferme in X alla versione nuova (le fasi di cui cambiano i passaggi in uscita passano da sole, come
// nell'editor: DefaultTransitionRule e ChangedExits).
func (e *actionEnv) handoffBack(raw json.RawMessage) (*actionResult, error) {
	in, err := actionInput[backIn](raw)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Process) == "" {
		return nil, engine.Required("process", "scegli il processo")
	}
	meta, err := e.s.eng.ProcessMeta(e.ctx, e.tx, e.actor, strings.TrimSpace(in.Process))
	if err != nil {
		return nil, err
	}
	roleNames := []string{}
	var roles []string
	for _, r := range in.Roles {
		r = strings.TrimSpace(r)
		ri := slices.IndexFunc(meta.Roles, func(n engine.NamedKey) bool { return n.Key == r })
		if ri < 0 {
			return nil, engine.NotFound("roles", "role", "ruolo inesistente: %s", r)
		}
		if !slices.Contains(roles, r) {
			roles = append(roles, r)
			roleNames = append(roleNames, meta.Roles[ri].Name)
		}
	}
	res := newActionResult()
	var from, to string
	pe, err := e.editProcess(in.Process, e.t("ready_action.back.note", i18n.P{"from": in.From, "to": in.To}), func(w *engine.Workflow) error {
		find := func(name string) int {
			return slices.IndexFunc(w.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, strings.TrimSpace(name)) })
		}
		fi, ti := find(in.From), find(in.To)
		if fi < 0 {
			return engine.InvalidParams("validation.ready_action.phase_unknown", "from", map[string]any{"phase": in.From}, "la fase %q non esiste nel processo", in.From)
		}
		if ti < 0 {
			return engine.InvalidParams("validation.ready_action.phase_unknown", "to", map[string]any{"phase": in.To}, "la fase %q non esiste nel processo", in.To)
		}
		from, to = w.Phases[fi].Name, w.Phases[ti].Name
		if strings.EqualFold(from, to) {
			return engine.InvalidCode("validation.ready_action.back_same", "to", "la fase di partenza e quella di arrivo sono la stessa")
		}
		for _, t := range w.Transitions {
			if !t.System && t.When == "" && strings.EqualFold(t.To, to) && slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, from) }) {
				return engine.InvalidParams("validation.ready_action.back_exists", "to", map[string]any{"from": from, "to": to}, "da %q a %q il passaggio c'è già", from, to)
			}
		}
		w.Transitions = append(w.Transitions, engine.Transition{From: []string{from}, To: to, Label: e.t("ready_action.back.label", i18n.P{"to": to}), Roles: roles})
		return nil
	})
	if err != nil {
		return nil, err
	}
	who := e.t("ready_action.back.anyone")
	if len(roleNames) > 0 {
		who = e.t("ready_action.back.roles", i18n.P{"roles": strings.Join(roleNames, ", ")})
	}
	res.say(e.t("ready_action.back.sentence", i18n.P{"from": from, "to": to, "who": who}))
	e.processPhrases(res, pe)
	res.Data["from"], res.Data["to"], res.Data["roles"] = from, to, roles
	return res, nil
}

// ---------------------------------------------------------------------------
// 3. Cambia i giorni di SLA per una gravità

type slaIn struct {
	Severity    string `json:"severity"`    // critical | high | medium | low
	Days        int    `json:"days"`        // giorni per correggere
	Criticality string `json:"criticality"` // criticità dell'applicazione; vuoto = per tutte
}

// slaVulnerability cambia una riga della tabella degli SLA con la funzione di salvataggio della
// politica delle vulnerabilità (SaveVulnPolicy: stesso controllo, stesso ricalcolo delle scadenze).
// L'anteprima dice quante vulnerabilità aperte cambiano scadenza (PreviewVulnPolicy). Il permesso
// è quello di DevSecOps (devsecops.admin, anche come incarico dell'area).
func (e *actionEnv) slaVulnerability(raw json.RawMessage) (*actionResult, error) {
	in, err := actionInput[slaIn](raw)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(devsecops.VulnSeverities, in.Severity) {
		return nil, engine.InvalidValue("severity", "scegli la gravità")
	}
	if in.Criticality != "" && !slices.Contains(devsecops.VulnCriticalities, in.Criticality) {
		return nil, engine.InvalidValue("criticality", "criticità non valida")
	}
	if in.Days < 1 || in.Days > 3650 {
		return nil, engine.OutOfRange("days", 1, 3650, "i giorni vanno da 1 a 3650")
	}
	svc := e.s.dso
	if !devsecops.CanConfigure(e.actor) {
		return nil, engine.ErrForbidden
	}
	pol, err := svc.GetVulnPolicy(e.ctx, e.tx, e.actor)
	if err != nil {
		return nil, err
	}
	// Copia della matrice: si cambia solo ciò che si è chiesto.
	next := pol
	next.Matrix = map[string]map[string]*int{}
	for sev, row := range pol.Matrix {
		next.Matrix[sev] = map[string]*int{}
		for c, v := range row {
			next.Matrix[sev][c] = v
		}
	}
	crits := devsecops.VulnCriticalities
	if in.Criticality != "" {
		crits = []string{in.Criticality}
	}
	var before []string
	for _, c := range crits {
		d := in.Days
		old := "–"
		if v := pol.Matrix[in.Severity][c]; v != nil {
			old = strconv.Itoa(*v)
		}
		if !slices.Contains(before, old) {
			before = append(before, old)
		}
		next.Matrix[in.Severity][c] = &d
	}
	pv, err := svc.PreviewVulnPolicy(e.ctx, e.tx, e.actor, next)
	if err != nil {
		return nil, err
	}
	// Le vulnerabilità aperte che cadono nelle caselle cambiate (con giorni diversi da prima).
	changed := 0
	for _, c := range pv.Cells {
		if c.Severity != in.Severity || !slices.Contains(crits, c.Criticality) {
			continue
		}
		if v := pol.Matrix[in.Severity][c.Criticality]; v == nil || *v != in.Days {
			changed += c.Open
		}
	}
	saved, recomputed, err := svc.SaveVulnPolicy(e.ctx, e.tx, e.actor, next)
	if err != nil {
		return nil, err
	}
	_ = saved
	res := newActionResult()
	where := e.t("ready_action.sla.all")
	if in.Criticality != "" {
		where = e.t("ready_action.sla.criticality", i18n.P{"c": e.t("ready_action.sla.c." + in.Criticality)})
	}
	res.say(e.t("ready_action.sla.sentence", i18n.P{"severity": e.t("ready_action.sla.g." + in.Severity), "where": where, "days": in.Days, "before": strings.Join(before, ", ")}))
	k := "ready_action.sla.changing.other"
	switch changed {
	case 0:
		k = "ready_action.sla.changing.none"
	case 1:
		k = "ready_action.sla.changing.one"
	}
	res.say(e.t(k, i18n.P{"n": changed}))
	if pv.Proposed.Overdue != pv.Current.Overdue {
		res.say(e.t("ready_action.sla.overdue", i18n.P{"a": pv.Current.Overdue, "b": pv.Proposed.Overdue}))
	}
	res.Links = append(res.Links, actionLink{Kind: "vulns"})
	res.entityType = "vuln_policy"
	res.Data["severity"], res.Data["days"], res.Data["criticality"], res.Data["changed"], res.Data["recomputed"] = in.Severity, in.Days, in.Criticality, changed, recomputed
	return res, nil
}

// ---------------------------------------------------------------------------
// 4. Questa norma vale anche per l'applicazione Y

type normaIn struct {
	Requirement string `json:"requirement"` // id del requisito normativo
	Application string `json:"application"` // id o chiave dell'applicazione
}

// applicationRegulation aggiunge una decisione «applicabile» per l'applicazione, tenendo quelle già prese a
// mano sul requisito (SetRequirementApplicability le sostituisce tutte). Voce sensibile
// `requirement_applicability`: chi non amministra crea una proposta.
func (e *actionEnv) applicationRegulation(raw json.RawMessage) (*actionResult, error) {
	in, err := actionInput[normaIn](raw)
	if err != nil {
		return nil, err
	}
	reqID := strings.TrimSpace(in.Requirement)
	if reqID == "" {
		return nil, engine.Required("requirement", "scegli la norma")
	}
	if strings.TrimSpace(in.Application) == "" {
		return nil, engine.Required("application", "scegli l'applicazione")
	}
	rd, err := e.s.grc.Requirement(e.ctx, e.tx, e.actor, reqID)
	if err != nil {
		return nil, err
	}
	if !rd.CanEdit {
		return nil, engine.ErrForbidden
	}
	// L'applicazione si legge come fa il modulo della conformità (con il solo permesso di lettura).
	el, err := e.s.eng.Get(e.ctx, e.tx, engine.Actor{Permissions: []string{"element.read"}}, strings.TrimSpace(in.Application))
	if err != nil {
		if errors.Is(err, engine.ErrNotFound) {
			return nil, engine.NotFound("application", "element", "applicazione inesistente")
		}
		return nil, err
	}
	if el.TypeKey != grc.AppType {
		return nil, engine.InvalidParams("validation.grc.target_not_application", "application", map[string]any{"key": el.Key}, "%s non è un'applicazione", el.Key)
	}
	app := struct{ ID, Name string }{el.ID, el.Title}
	var items []grc.Decision
	replaced := ""
	for _, d := range rd.Decisions {
		if d.Rule != "" {
			continue // calcolata da una regola: non è una decisione a mano
		}
		if d.Scope.Kind == "application" && d.Scope.ID == app.ID {
			if d.Status == "applicable" {
				return nil, engine.InvalidParams("validation.ready_action.regulation_exists", "application", map[string]any{"app": app.Name}, "la norma è già segnata come applicabile a %s", app.Name)
			}
			replaced = d.Status
			continue
		}
		items = append(items, grc.Decision{Scope: d.Scope.Kind, Target: d.Scope.ID, Status: d.Status, Justification: d.Justification})
	}
	kept := len(items)
	items = append(items, grc.Decision{Scope: "application", Target: app.ID, Status: "applicable"})
	sub, err := e.s.fe.SubmitOrApply(e.ctx, e.tx, e.actor, vReqApplicability, reqID, map[string]any{"items": items})
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(rd.Framework.Name + " " + rd.Ref)
	res := newActionResult()
	res.say(e.t("ready_action.regulation.sentence", i18n.P{"req": name, "app": app.Name}))
	if replaced != "" {
		res.say(e.t("ready_action.regulation.before", i18n.P{"app": app.Name, "status": e.t("ready_action.regulation.state." + replaced)}))
	}
	if kept > 0 {
		k := "ready_action.regulation.others.other"
		if kept == 1 {
			k = "ready_action.regulation.others.one"
		}
		res.say(e.t(k, i18n.P{"n": kept}))
	}
	e.approvazione(res, sub)
	res.Links = append(res.Links, actionLink{Kind: "requirement", Key: reqID, Extra: rd.Framework.Key})
	res.entityType, res.entityID = "requirement", reqID
	res.Data["requirement"], res.Data["application"], res.Data["kept"] = reqID, app.ID, kept
	return res, nil
}
