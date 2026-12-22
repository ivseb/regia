// Package demandproject porta in un'organizzazione il modello di avvio «Dal demand al progetto»: la richiesta
// diventa candidata, si mette a punto, passa dalla verifica del budget ed entra in portafoglio; da lì nasce da
// sola il progetto, che parte da un disegno, chiede che sia nominato chi lo coordina e parte in esecuzione solo
// se il costo pianificato sta nel budget approvato. Il documento dei requisiti di business (BR) nasce con il
// progetto, già compilato con i dati della richiesta.
//
// È tutta configurazione: nuove versioni dei processi della richiesta e del progetto, un ruolo, quattro campi,
// una politica di approvazione, un modello di pagina e una riga del piano documentale. Il codice dei moduli non
// conosce i nomi delle fasi né dei ruoli che il modello usa: li riconosce dal significato e dalle capacità.
// Ogni passo è idempotente («crea se manca, non tocca ciò che c'è»); le richieste e i progetti già avviati
// restano sulla versione del processo con cui sono partiti.
package demandproject

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/demandproject/internal/demandprojectsql"
	"regia/internal/modules/docplan"
	"regia/internal/modules/projects"
	"regia/internal/modules/regulated"
	"regia/internal/modules/reviews"
	"regia/internal/platform/db"
)

// ModelKey è la chiave del modello di avvio.
const ModelKey = "demand_project"

// Nomi che il modello dà alle fasi, ai ruoli e agli oggetti che porta. Sono dati del modello, non del codice dei moduli.
const (
	phaseDraft     = "Bozza"
	phaseCandidate = "Candidata"
	phaseTuning    = "In messa a punto"
	phaseBudget    = "Verifica del budget"
	phasePortfolio = "In portafoglio"
	phaseRunning   = "In esecuzione"
	phaseDeferred  = "Rimandata"
	// phaseCancelled: dove va la richiesta quando il suo progetto viene annullato. Fuori percorso, senza significato:
	// la decide chi governa la domanda (chiuderla, o rimetterla in portafoglio per un nuovo progetto).
	phaseCancelled = "Progetto annullato"
	ruleCancelled  = "dp_progetto_annullato"
	phaseDesign    = "Disegno"
	phaseBusiness  = "In attesa del business"

	roleProjectPMO = "project_pmo"
	roleAreaPM     = "area_pm"

	settingFreeze = "request_frozen_in_portfolio"

	planRowKey   = "business_requirements"
	templateKey  = "br_business_requirements"
	notes        = "Dal demand al progetto"
	policyName   = "Approvazione dello stage-gate (verifica del budget)"
	costGateMsg  = "Il costo pianificato manca o supera il budget approvato della richiesta: stima le parti del progetto, poi riduci il perimetro oppure chiedi una nuova versione del budget sulla richiesta"
	gateStarted  = "progetto_partito"
	gatePeriod   = "stima_nel_tempo"
	gateClosed   = "progetto_chiuso"
	gateParts    = "parti_accettate"
	gateSize     = "dimensione_indicata"
	sizeMsg      = "Manca la dimensione del progetto: chi coordina la indica nei campi del progetto prima di passare alla pianificazione"
	sizeHelp     = "Grande, media o piccola: la indica chi coordina il progetto prima di passare alla pianificazione."
	gateBusiness = "referente_business"
	businessMsg  = "Serve nominare il referente di business del progetto: è lui a recepire stime e piano prima che il progetto parta"
	// roleBusiness: il ruolo che rappresenta il business sul progetto. È un dato del modello (sta nella definizione del
	// processo, e l'organizzazione lo cambia dall'editor), non un nome nel codice dei moduli.
	roleBusiness = "business_owner"
	partsMsg     = "Ogni area deve aver accettato la sua parte del progetto: nella scheda dei work package coinvolgi i team che mancano e aspetta che accettino"
	closedMsg    = "La richiesta si chiude insieme al suo progetto: chiudi il progetto e la richiesta lo segue da sola"
	phaseClosed  = "Chiusa"
	startedMsg   = "La richiesta va in esecuzione insieme al suo progetto: fai partire il progetto e la richiesta lo segue da sola"
	requestProc  = "demand_standard"
	projectProc  = "project_standard"
	defaultRowBy = "project_pmo,project_manager"
)

// Deps sono i servizi che il modello chiama.
type Deps struct {
	Eng  *engine.Service
	Pdoc *docplan.Service
	Proj *projects.Service
}

// Item è una voce dell'anteprima: ciò che il modello ha creato (New) o ha trovato già presente.
type Item struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
	Name string `json:"name"`
	New  bool   `json:"new"`
}

// Result dice cosa ha fatto il modello. Skipped: processi lasciati com'erano (hanno una bozza aperta, o non sono
// fatti come il modello si aspetta), con il motivo.
type Result struct {
	Items   []Item   `json:"items"`
	Skipped []string `json:"skipped,omitempty"`
}

func (r *Result) add(kind, key, name string, isNew bool) {
	r.Items = append(r.Items, Item{Kind: kind, Key: key, Name: name, New: isNew})
}

// pick sceglie il testo nella lingua dell'organizzazione.
func pick(lang, it, en string) string {
	if lang == "en" {
		return en
	}
	return it
}

// Apply porta il modello nell'organizzazione. Va eseguito dopo le Provision dei moduli.
func Apply(ctx context.Context, tx pgx.Tx, d Deps, adminMemberID, lang string) (*Result, error) {
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	res := &Result{}
	steps := []func() error{
		func() error { return applyRoles(ctx, tx, lang, res) },
		func() error { return applyFields(ctx, tx, res) },
		func() error { return applySizeField(ctx, tx, d, actor, res) },
		func() error { return applyBudgetPolicy(ctx, tx, res) },
		func() error { return applyRequestProcess(ctx, tx, d, actor, res) },
		func() error { return applyProjectProcess(ctx, tx, d, actor, res) },
		func() error { return applyDocumentPlan(ctx, tx, d, actor, lang, res) },
		func() error { return applyFreeze(ctx, tx, adminMemberID, lang, res) },
		func() error { return applyTranches(ctx, tx, adminMemberID, lang, res) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// ---------------------------------------------------------------------
// La richiesta in portafoglio

// applyFreeze accende la scelta «dopo l'ingresso in portafoglio la richiesta non si modifica più, tranne il budget»
// (demand/frozen.go) se l'organizzazione non l'ha mai impostata: chi l'ha spenta dopo non se la ritrova accesa
// riapplicando il modello.
func applyFreeze(ctx context.Context, tx pgx.Tx, adminMemberID, lang string, res *Result) error {
	isNew, err := demand.EnsureFreeze(ctx, tx, adminMemberID)
	if err != nil {
		return err
	}
	res.add("setting", settingFreeze, pick(lang, "In portafoglio la richiesta si cambia solo nel budget", "In the portfolio only the request's budget can change"), isNew)
	return nil
}

// ---------------------------------------------------------------------
// Ruoli

func applyRoles(ctx context.Context, tx pgx.Tx, lang string, res *Result) error {
	// PMO di progetto: coordina il progetto (nei progetti piccoli fa anche il PM); lo nominano gli organi di governo.
	q := demandprojectsql.New(tx)
	kinds, err := q.GovernanceBodyKinds(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(kinds, "investment_committee") {
		kinds = append(kinds, "investment_committee")
		slices.Sort(kinds)
	}
	by := make([]string, 0, len(kinds))
	for _, k := range kinds {
		by = append(by, "body:"+k)
	}
	pmoName := pick(lang, "PMO di progetto", "Project PMO")
	ok, err := q.ObjectRoleExists(ctx, roleProjectPMO)
	if err != nil {
		return err
	}
	if !ok {
		caps := engine.MarshalRoleCaps(engine.RoleCaps{Plans: true, Single: true, ManagesDocuments: true, AppointedBy: by})
		if err := q.InsertObjectRole(ctx, demandprojectsql.InsertObjectRoleParams{ID: db.NewID(), Key: roleProjectPMO, Name: pmoName, Capabilities: caps}); err != nil {
			return err
		}
	}
	res.add("setting", roleProjectPMO, pick(lang, "Ruolo: ", "Role: ")+pmoName, !ok)
	// È tra i ruoli che l'editor propone sul progetto, dopo quelli che ci sono già.
	if err := q.AddProjectRole(ctx, roleProjectPMO); err != nil {
		return err
	}
	// PM d'area: più persone sullo stesso progetto, ciascuna sul suo work package; lo nomina il referente del team.
	areaName := pick(lang, "PM d'area", "Area PM")
	ok, err = q.ObjectRoleExists(ctx, roleAreaPM)
	if err != nil {
		return err
	}
	if !ok {
		if err := q.InsertObjectRole(ctx, demandprojectsql.InsertObjectRoleParams{ID: db.NewID(), Key: roleAreaPM, Name: areaName, Capabilities: engine.DefaultCapsJSON(roleAreaPM)}); err != nil {
			return err
		}
	}
	res.add("setting", roleAreaPM, pick(lang, "Ruolo: ", "Role: ")+areaName, !ok)
	return nil
}

// ---------------------------------------------------------------------
// Campi «cosa si chiede»

func applyFields(ctx context.Context, tx pgx.Tx, res *Result) error {
	q := demandprojectsql.New(tx)
	typeID, err := q.ElementTypeID(ctx, demand.TypeKey)
	if err != nil {
		return fmt.Errorf("tipo della richiesta: %w", err)
	}
	for _, f := range demand.AskFields() {
		fieldID, err := q.FieldDefID(ctx, f.Key)
		isNew := errors.Is(err, pgx.ErrNoRows)
		if err != nil && !isNew {
			return err
		}
		if isNew {
			fieldID = db.NewID()
			if err := q.InsertMarkdownField(ctx, demandprojectsql.InsertMarkdownFieldParams{ID: fieldID, Key: f.Key, Name: f.Name, Help: f.Help}); err != nil {
				return err
			}
		} else if err := q.MarkFieldMarkdown(ctx, fieldID); err != nil {
			return err
		}
		if err := q.AddTypeField(ctx, demandprojectsql.AddTypeFieldParams{ID: db.NewID(), TypeID: typeID, FieldID: fieldID}); err != nil {
			return err
		}
		res.add("field", f.Key, f.Name, isNew)
	}
	return nil
}

// applySizeField garantisce sul progetto il campo «Dimensione del progetto», con la chiave e i valori del processo
// regolato (così le due strade parlano la stessa lingua). Se l'organizzazione lo ha già, non lo tocca.
func applySizeField(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	fb, err := regulated.SizeField()
	if err != nil {
		return err
	}
	f := &fb.Fields[0]
	ok, err := demandprojectsql.New(tx).FieldDefExists(ctx, f.Key)
	if err != nil {
		return err
	}
	res.add("field", f.Key, f.Name, !ok)
	if ok {
		return nil
	}
	f.Help = sizeHelp // qui non c'è il questionario di dimensione: la indica chi coordina
	if _, err := d.Eng.ImportFields(ctx, tx, actor, fb); err != nil {
		return fmt.Errorf("campo %s: %w", f.Key, err)
	}
	return nil
}

// ---------------------------------------------------------------------
// Chi approva alla verifica del budget

// applyBudgetPolicy: la politica di approvazione si sceglie per nome di fase. La fase nuova ha la sua politica,
// gemella di quella della fase di approvazione di oggi (stesse soglie e stessi approvatori) con gli esiti sulle
// fasi del nuovo percorso. La politica di prima resta com'è: serve alle richieste già avviate.
func applyBudgetPolicy(ctx context.Context, tx pgx.Tx, res *Result) error {
	q := demandprojectsql.New(tx)
	ok, err := q.BudgetPolicyExists(ctx, demandprojectsql.BudgetPolicyExistsParams{TypeKey: demand.TypeKey, Stage: phaseBudget})
	if err != nil {
		return err
	}
	res.add("approval_policy", "budget_check", policyName, !ok)
	if ok {
		return nil
	}
	outcomes := fmt.Sprintf(`{"approve": %q, "reject": "Respinta", "defer": %q}`, phasePortfolio, phaseTuning)
	// La gemella di quella attiva della fase di approvazione corrente; se manca, la politica di partenza: lo sponsor decide.
	cloned, err := q.CloneBudgetPolicy(ctx, demandprojectsql.CloneBudgetPolicyParams{TypeKey: demand.TypeKey, SourceStage: demand.ApprovalStage,
		Name: policyName, NewStage: phaseBudget, Outcomes: []byte(outcomes)})
	if err != nil {
		return err
	}
	if cloned > 0 {
		return nil
	}
	rules := fmt.Sprintf(`{"outcomes": %s, "rules": [{"when": {}, "steps": [{"approvers": [{"role": "sponsor"}]}]}]}`, outcomes)
	return q.InsertDefaultBudgetPolicy(ctx, demandprojectsql.InsertDefaultBudgetPolicyParams{Rules: []byte(rules), TypeKey: demand.TypeKey,
		ID: db.NewID(), Name: policyName, Stage: phaseBudget})
}

// ---------------------------------------------------------------------
// Processo della richiesta

// publishNew pubblica la nuova versione del processo se la trasformazione ha cambiato qualcosa.
// marker è la fase che il modello aggiunge al processo: se c'è già, è una riapplicazione.
func publishNew(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result, key, marker string, apply func(w *engine.Workflow) (changed bool, err error)) error {
	pi, err := d.Eng.GetProcess(ctx, tx, actor, key)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if pi.Draft != nil {
		res.Skipped = append(res.Skipped, key)
		res.add("version", key, pi.Name, false)
		return nil
	}
	if pi.Current == nil {
		return nil
	}
	raw, _ := json.Marshal(pi.Current)
	w, err := engine.DecodeDefinition(raw)
	if err != nil {
		return err
	}
	prev, err := engine.DecodeDefinition(raw)
	if err != nil {
		return err
	}
	changed, err := apply(w)
	if err != nil {
		res.Skipped = append(res.Skipped, key+": "+err.Error())
		res.add("version", key, pi.Name, false)
		return nil
	}
	res.add("version", key, pi.Name, changed)
	if !changed {
		return nil
	}
	def, _ := json.Marshal(w)
	if _, err := d.Eng.SaveDraft(ctx, tx, actor, pi.ID, def, notes); err != nil {
		return fmt.Errorf("processo %s: %w", key, err)
	}
	// Prima applicazione: richieste e progetti già avviati restano sul loro percorso. Riapplicazione (il processo ha
	// già la fase del modello): chi è fermo in una fase di cui cambiano le uscite passa alla versione corretta.
	in := engine.PublishInput{Notes: notes}
	if slices.ContainsFunc(prev.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, marker) }) {
		// Riapplicando, le fasi sono le stesse: chi è ancora in corsa passa alla versione corretta, così un
		// controllo aggiunto dopo vale anche per chi non è ancora arrivato a quella fase. Chi ha finito resta.
		rule := engine.TransitionRule{Default: engine.ModeStay, Phases: map[string]string{}}
		for _, p := range prev.Phases {
			if p.Category != "done" && p.Category != "cancelled" {
				rule.Phases[p.Name] = engine.ModeAuto
			}
		}
		for _, name := range engine.ChangedExits(prev, w) {
			rule.Phases[name] = engine.ModeAuto
		}
		in.Transition = &rule
	}
	if _, problems, err := d.Eng.PublishWith(ctx, tx, actor, pi.ID, in); err != nil {
		return fmt.Errorf("processo %s: %w %v", key, err, problems)
	}
	return nil
}

func applyRequestProcess(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	return publishNew(ctx, tx, d, actor, res, requestProc, phasePortfolio, RequestDefinition)
}

func applyProjectProcess(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	types, err := demandprojectsql.New(tx).WorkPackageReviewTypes(ctx)
	if err != nil {
		return err
	}
	return publishNew(ctx, tx, d, actor, res, projectProc, phaseDesign, func(w *engine.Workflow) (bool, error) { return ProjectDefinition(w, types) })
}

// Condizioni con cui si aprono le valutazioni dei work package, per tipo (fatti del work package); le altre sempre.
var wpReviewWhen = map[string]string{
	"security_review_wp": "criticality: high, critical",
	"application_dpia":   "data_classification: personal, special",
}

// phaseStyle: il percorso principale della richiesta nel nuovo modello.
type phaseStyle struct {
	name, en, desc, color, category, meaning string
}

var requestPath = []phaseStyle{
	{phaseDraft, "Draft", "La richiesta si prepara: chi la apre può ancora modificarla.", "#6B7280", "todo", engine.MeaningDraft},
	{phaseCandidate, "Candidate", "La richiesta è stata inviata e aspetta chi la prenda in carico.", "#6B7280", "todo", engine.MeaningSent},
	{phaseTuning, "Being refined", "Chi la segue la mette a punto con il richiedente: stima di massima, budget richiesto, sponsor.", "#0B6E8E", "in_progress", engine.MeaningAssessment},
	{phaseBudget, "Budget review", "Lo sponsor e gli organi previsti dalle soglie verificano il budget e decidono se la richiesta entra in portafoglio.", "#9A5200", "in_progress", engine.MeaningApproval},
	{phasePortfolio, "In portfolio", "Approvata e in portafoglio: da qui nasce il progetto.", "#0B7A5E", "in_progress", engine.MeaningApproved},
	{phaseRunning, "In progress", "Il progetto è partito: la richiesta lo segue.", "#3A7A1C", "in_progress", engine.MeaningExecution},
}

// pathMeanings dà le fasi del percorso principale per significato e il nome della fase di chiusura attuale.
func pathMeanings(w *engine.Workflow) (map[string]string, string) {
	byMeaning := map[string]string{}
	oldClosed := ""
	for _, p := range w.Phases {
		if p.OffPath {
			continue
		}
		if m := engine.ResolveMeaning(p.Meaning, p.Name); m != "" && byMeaning[m] == "" {
			byMeaning[m] = p.Name
		}
		if p.Category == "done" {
			oldClosed = p.Name
		}
	}
	return byMeaning, oldClosed
}

// phaseRenames dà la corrispondenza dal vecchio nome di fase al nuovo; Triage, Valutazione e Prioritizzazione diventano una fase sola.
func phaseRenames(byMeaning map[string]string, oldClosed string) map[string]string {
	rename := map[string]string{
		byMeaning[engine.MeaningDraft]:      phaseDraft,
		byMeaning[engine.MeaningSent]:       phaseCandidate,
		byMeaning[engine.MeaningAssessment]: phaseTuning,
		byMeaning[engine.MeaningApproval]:   phaseBudget,
		byMeaning[engine.MeaningApproved]:   phasePortfolio,
		byMeaning[engine.MeaningExecution]:  phaseRunning,
		oldClosed:                           "Chiusa",
	}
	for _, m := range []string{engine.MeaningTakenInCharge, engine.MeaningPriority} {
		if n := byMeaning[m]; n != "" {
			rename[n] = phaseTuning
		}
	}
	return rename
}

// requestPhases costruisce le fasi del nuovo percorso: quelle del percorso, la chiusura già esistente e le fuori percorso
// del processo, con «Rimandata» aggiunta se manca.
func requestPhases(w *engine.Workflow, old map[string]engine.Phase, byMeaning map[string]string, oldClosed string) []engine.Phase {
	phases := make([]engine.Phase, 0, len(w.Phases)+1)
	for _, st := range requestPath {
		p := engine.Phase{Name: st.name, Category: st.category, Color: st.color, Description: st.desc, Meaning: st.meaning,
			Labels: map[string]string{"en": st.en}}
		if st.name == phaseDraft {
			p.Description = old[byMeaning[engine.MeaningDraft]].Description
			if p.Description == "" {
				p.Description = st.desc
			}
		}
		phases = append(phases, p)
	}
	closed := old[oldClosed]
	closed.Name = "Chiusa"
	closed.Meaning = ""
	if closed.Labels == nil {
		closed.Labels = map[string]string{"en": "Closed"}
	}
	phases = append(phases, closed)
	hasDeferred := false
	for _, p := range w.Phases {
		if !p.OffPath {
			continue
		}
		hasDeferred = hasDeferred || strings.EqualFold(p.Name, phaseDeferred)
		phases = append(phases, p)
	}
	if !hasDeferred {
		phases = append(phases, engine.Phase{Name: phaseDeferred, Category: "todo", Color: "#B45309", OffPath: true,
			Description: "Rimandata all'anno dopo: la richiesta resta, ma non entra nel portafoglio di quest'anno.",
			Labels:      map[string]string{"en": "Postponed"}})
	}
	return phases
}

// requestTransitions riscrive i passaggi sulle nuove fasi: toglie quelli di fasi cadute, unisce quelli tra fasi unite
// passando i loro cancelli alla verifica del budget e aggiunge «Rimanda all'anno dopo» e il ritorno alla messa a punto.
func requestTransitions(w *engine.Workflow, rename map[string]string, dropped map[string]bool) []engine.Transition {
	mapName := func(n string) (string, bool) {
		if n == "*" {
			return n, true
		}
		if dropped[n] {
			return "", false
		}
		if to, ok := rename[n]; ok {
			return to, true
		}
		return n, true
	}
	var trs []engine.Transition
	var merged []string // cancelli dei passaggi che, con le fasi unite, non portano più da nessuna parte
	for _, t := range w.Transitions {
		to, ok := mapName(t.To)
		if !ok {
			continue
		}
		var from []string
		for _, f := range t.From {
			if nf, ok := mapName(f); ok && !slices.Contains(from, nf) {
				from = append(from, nf)
			}
		}
		if len(from) == 0 {
			continue
		}
		t.To = to
		if i := slices.Index(from, to); i >= 0 && to != "*" {
			// Il passaggio tra due fasi unite («Avvia la valutazione», «Passa alla prioritizzazione»): non c'è più,
			// i suoi cancelli passano al passaggio che chiede la verifica del budget.
			from = slices.Delete(slices.Clone(from), i, i+1)
			if len(from) == 0 {
				for _, g := range t.Gates {
					if !slices.Contains(merged, g) {
						merged = append(merged, g)
					}
				}
				continue
			}
		}
		t.From = from
		if t.To == phaseBudget && t.Label == "Chiedi l'approvazione" {
			t.Label = "Chiedi la verifica del budget"
		}
		trs = append(trs, t)
	}
	return completeRequestTransitions(w.Gates, trs, merged)
}

// completeRequestTransitions fa partire la verifica del budget dalla messa a punto, con i cancelli che già c'erano e quelli dei passaggi uniti, e aggiunge «Rimanda all'anno dopo» e il ritorno alla messa a punto se mancano.
func completeRequestTransitions(gates []engine.Gate, trs []engine.Transition, merged []string) []engine.Transition {
	// Il passaggio che chiede la verifica del budget si fa dalla messa a punto, con i cancelli che già c'erano.
	for i := range trs {
		t := &trs[i]
		if t.To != phaseBudget || t.Approval == "" || t.System {
			continue
		}
		t.From = []string{phaseTuning}
		t.Gates = mergeGates(gates, merged, t.Gates)
	}
	// Rimandata all'anno dopo, e il ritorno alla messa a punto.
	hasPostpone := false
	for _, t := range trs {
		hasPostpone = hasPostpone || strings.EqualFold(t.To, phaseDeferred)
	}
	if !hasPostpone {
		trs = append(trs,
			engine.Transition{From: []string{phaseCandidate, phaseTuning, phasePortfolio}, To: phaseDeferred, Label: "Rimanda all'anno dopo",
				Roles: []string{"demand_manager", "pmo", "sponsor"}, CommentRequired: true},
			engine.Transition{From: []string{phaseDeferred}, To: phaseTuning, Label: "Rimetti a punto", Roles: []string{"demand_manager", "pmo"}})
	}
	return trs
}

// requestRules fa seguire agli eventi di fase i nuovi nomi, lascia cadere le regole che citano una fase caduta e aggiunge le regole che legano richiesta e progetto.
func requestRules(old []engine.Rule, rename map[string]string, dropped map[string]bool) []engine.Rule {
	var rules []engine.Rule
	for _, r := range old {
		on, keep := renameEvent(r.On, rename, dropped)
		if !keep {
			continue
		}
		r.On = on
		rules = append(rules, r)
	}
	return withRule(rules,
		engine.Rule{Key: "dp_crea_progetto", Name: "Dall'ingresso in portafoglio nasce il progetto", On: "enter:" + phasePortfolio,
			Actions: []engine.Action{{Kind: projects.ActionCreateProject}}},
		engine.Rule{Key: "dp_segue_progetto", Name: "La richiesta segue il progetto che parte", On: "linked:enter:meaning:" + engine.MeaningExecution,
			Actions: []engine.Action{{Kind: engine.ActionSetPhase, Params: map[string]string{"phase": phaseRunning}}}},
		engine.Rule{Key: "dp_chiude_con_progetto", Name: "La richiesta si chiude con il progetto", On: "linked:enter:category:done",
			Actions: []engine.Action{{Kind: engine.ActionSetPhase, Params: map[string]string{"phase": "Chiusa"}}}},
	)
}

// RequestDefinition porta il processo della richiesta sul percorso «Bozza → Candidata → In messa a punto →
// Verifica del budget → In portafoglio → In esecuzione → Chiusa», con «Respinta», «Ritirata», «Rimandata» e
// «Sospesa» fuori percorso. Parte dal processo corrente: ruoli dei passaggi, cancelli e regole che hanno ancora
// senso restano, con i nomi delle fasi adattati; le fasi si riconoscono dal significato, non dal nome. Dice se
// ha cambiato qualcosa (un processo già nel nuovo percorso non cambia).
func RequestDefinition(w *engine.Workflow) (bool, error) {
	byMeaning, oldClosed := pathMeanings(w)
	if byMeaning[engine.MeaningApproved] != "" && strings.EqualFold(byMeaning[engine.MeaningApproved], phasePortfolio) &&
		strings.EqualFold(byMeaning[engine.MeaningApproval], phaseBudget) {
		// Già applicato: si aggiunge solo ciò che il modello ha preso dopo.
		follow, period, closes, back := followProjectGate(w), periodGate(w), closeWithProjectGate(w), cancelledProjectStep(w)
		return follow || period || closes || back, nil
	}
	for _, m := range []string{engine.MeaningDraft, engine.MeaningSent, engine.MeaningAssessment, engine.MeaningApproval, engine.MeaningApproved, engine.MeaningExecution} {
		if byMeaning[m] == "" {
			return false, fmt.Errorf("il processo non ha una fase con significato «%s»", m)
		}
	}
	if oldClosed == "" {
		return false, errors.New("il processo non ha una fase di chiusura (categoria «done»)")
	}
	rename := phaseRenames(byMeaning, oldClosed)
	old := map[string]engine.Phase{}
	for _, p := range w.Phases {
		old[p.Name] = p
	}
	// Fasi del percorso principale senza significato né rinomina (aggiunte dall'organizzazione): il modello non
	// sa dove metterle. Si lasciano fuori dal nuovo percorso e i loro passaggi cadono.
	dropped := map[string]bool{}
	for _, p := range w.Phases {
		if _, ok := rename[p.Name]; !ok && !p.OffPath {
			dropped[p.Name] = true
		}
	}

	phases := requestPhases(w, old, byMeaning, oldClosed)

	trs := requestTransitions(w, rename, dropped)
	w.Phases, w.Transitions = phases, trs
	w.Initial = phaseDraft
	stripTechnicalReviews(w)

	w.Rules = requestRules(w.Rules, rename, dropped)
	followProjectGate(w)
	periodGate(w)
	closeWithProjectGate(w)
	cancelledProjectStep(w)
	return true, nil
}

// cancelledProjectStep: annullato il progetto, la richiesta non resta appesa. Torna a chi governa la domanda in una
// fase fuori percorso, da cui si chiude oppure si rimette in portafoglio: rientrando in portafoglio nasce un progetto
// nuovo (il progetto annullato resta tra i collegamenti della richiesta). Chi può fare i due passaggi è scritto nel
// processo: sono gli stessi ruoli che già rimandano la richiesta all'anno dopo, e l'organizzazione li cambia dall'editor.
func cancelledProjectStep(w *engine.Workflow) bool {
	changed := false
	if !slices.ContainsFunc(w.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, phaseCancelled) }) {
		w.Phases = append(w.Phases, engine.Phase{Name: phaseCancelled, Category: "todo", Color: "#B45309", OffPath: true,
			Description: "Il progetto della richiesta è stato annullato: chi governa la domanda decide se chiuderla o rimetterla in portafoglio per un nuovo progetto.",
			Labels:      map[string]string{"en": "Project cancelled"}})
		changed = true
	}
	// I ruoli: quelli del passaggio che rimanda la richiesta, se c'è; altrimenti chi governa la domanda.
	roles := []string{"demand_manager", "pmo"}
	for _, t := range w.Transitions {
		if strings.EqualFold(t.To, phaseDeferred) && len(t.Roles) > 0 {
			roles = slices.DeleteFunc(slices.Clone(t.Roles), func(r string) bool { return r == "sponsor" })
			break
		}
	}
	// Il passaggio che porta qui lo fa la regola quando il progetto viene annullato. Esiste anche a mano, per chi
	// governa la domanda, solo finché la richiesta ha un progetto annullato e nessuno aperto (la condizione lo
	// nasconde negli altri casi): serve alle richieste rimaste ferme prima che la regola ci fosse. Parte dal
	// portafoglio, dall'esecuzione e dalle fasi aperte fuori percorso in cui una richiesta può essere stata messa da parte.
	if !slices.ContainsFunc(w.Transitions, func(t engine.Transition) bool { return strings.EqualFold(t.To, phaseCancelled) }) {
		from := []string{phasePortfolio, phaseRunning}
		for _, p := range w.Phases {
			if p.OffPath && p.Category != "done" && p.Category != "cancelled" && !strings.EqualFold(p.Name, phaseCancelled) {
				from = append(from, p.Name)
			}
		}
		w.Transitions = append(w.Transitions, engine.Transition{From: from, To: phaseCancelled,
			Label: "Riporta la richiesta: il progetto è annullato", Roles: slices.Clone(roles),
			When: projects.FactOpenProjects + ": <1 " + projects.FactCancelledProjects + ": >0"})
		changed = true
	}
	for _, to := range []struct{ phase, label string }{{phaseClosed, "Chiudi la richiesta"}, {phasePortfolio, "Rimetti in portafoglio"}} {
		if slices.ContainsFunc(w.Transitions, func(t engine.Transition) bool {
			return strings.EqualFold(t.To, to.phase) && hasFrom(&t, phaseCancelled)
		}) {
			continue
		}
		w.Transitions = append(w.Transitions, engine.Transition{From: []string{phaseCancelled}, To: to.phase, Label: to.label,
			Roles: slices.Clone(roles), CommentRequired: true})
		changed = true
	}
	if !slices.ContainsFunc(w.Rules, func(r engine.Rule) bool { return r.Key == ruleCancelled }) {
		w.Rules = append(w.Rules, engine.Rule{Key: ruleCancelled, Name: "Annullato il progetto, la richiesta torna a chi governa la domanda",
			On:      "linked:enter:category:cancelled",
			Actions: []engine.Action{{Kind: engine.ActionSetPhase, Params: map[string]string{"phase": phaseCancelled}}}})
		changed = true
	}
	return changed
}

// partsGate: il progetto parte quando ogni area ha preso in carico la sua parte. Il controllo sta sul passaggio dalla
// pianificazione all'esecuzione; un'organizzazione che non lo vuole lo toglie dall'editor del processo.
func partsGate(w *engine.Workflow, planning, running string) bool {
	changed := false
	if !slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateParts }) {
		w.Gates = append(w.Gates, engine.Gate{Key: gateParts, Name: "Ogni area ha accettato la sua parte",
			Condition: projects.FactPartsToAccept + ": <1", Message: partsMsg})
		changed = true
	}
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if t.System || !strings.EqualFold(t.To, running) || slices.Contains(t.Gates, gateParts) ||
			!slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, planning) }) {
			continue
		}
		t.Gates = append(t.Gates, gateParts)
		changed = true
	}
	return changed
}

// hasFrom dice se il passaggio parte dalla fase (senza distinguere maiuscole e minuscole).
func hasFrom(t *engine.Transition, phase string) bool {
	return slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, phase) })
}

// sizeGate: chi coordina indica la dimensione del progetto prima di lasciare il disegno. Il controllo sta sul
// passaggio dal disegno alla pianificazione e porta al campo. Si aggiunge una volta sola: se il processo lo ha già,
// resta come l'organizzazione lo ha lasciato (chi non lo vuole lo stacca dal passaggio nell'editor del processo).
func sizeGate(w *engine.Workflow, planning string) bool {
	if planning == "" || slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateSize }) {
		return false
	}
	w.Gates = append(w.Gates, engine.Gate{Key: gateSize, Name: "La dimensione del progetto è indicata",
		Condition: regulated.SizeFieldKey + ": presente", Message: sizeMsg})
	for i := range w.Transitions {
		if t := &w.Transitions[i]; !t.System && strings.EqualFold(t.To, planning) && hasFrom(t, phaseDesign) {
			t.Gates = append(t.Gates, gateSize)
		}
	}
	return true
}

// businessStep: prima che il progetto parta il business recepisce stime e piano. Tra la pianificazione e
// l'esecuzione c'è una fase di attesa: chi coordina ci porta il progetto quando stime e piano sono pronti (con i
// controlli che prima stavano sull'avvio), e l'avvio spetta a chi rappresenta il business sul progetto. Se quel
// ruolo non è assegnato il passaggio lo dice, e porta a Persone e ruoli. Si aggiunge una volta sola: se la fase c'è
// già resta come l'organizzazione l'ha lasciata. Senza un passaggio a mano dalla pianificazione all'esecuzione
// (processi con altre fasi in mezzo) non fa nulla.
func businessStep(w *engine.Workflow, planning, running string) bool {
	if planning == "" || running == "" || slices.ContainsFunc(w.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, phaseBusiness) }) {
		return false
	}
	at := slices.IndexFunc(w.Transitions, func(t engine.Transition) bool {
		return !t.System && strings.EqualFold(t.To, running) && hasFrom(&t, planning)
	})
	pos := slices.IndexFunc(w.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, planning) })
	if at < 0 || pos < 0 {
		return false
	}
	start := w.Transitions[at] // l'avvio di oggi: etichetta, conferma e controlli passano al passaggio di chi rappresenta il business
	w.Phases = slices.Insert(w.Phases, pos+1, engine.Phase{Name: phaseBusiness, Category: "todo", Color: w.Phases[pos].Color,
		Description: "Stime e piano sono pronti: chi rappresenta il business sul progetto li recepisce, e con questo il progetto parte.",
		Labels:      map[string]string{"en": "Waiting for the business"}})
	if !slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateBusiness }) {
		w.Gates = append(w.Gates, engine.Gate{Key: gateBusiness, Name: "Il referente di business è nominato",
			Condition: "role." + roleBusiness + ": presente", Message: businessMsg})
	}
	ask := engine.Transition{From: []string{planning}, To: phaseBusiness, Label: "Chiedi al business di recepire stime e piano",
		Gates: append(slices.Clone(start.Gates), gateBusiness)}
	if len(start.From) == 1 {
		w.Transitions[at] = ask
	} else {
		// L'avvio partiva anche da altre fasi (una ripresa, per esempio): da quelle resta com'è.
		w.Transitions[at].From = slices.DeleteFunc(slices.Clone(start.From), func(f string) bool { return strings.EqualFold(f, planning) })
		w.Transitions = append(w.Transitions, ask)
	}
	// Sospendere o annullare vale anche da qui, come dalla pianificazione.
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if !t.System && !t.Back && hasFrom(t, planning) && !hasFrom(t, phaseBusiness) && !strings.EqualFold(t.To, phaseBusiness) && !strings.EqualFold(t.To, running) {
			t.From = append(slices.Clone(t.From), phaseBusiness)
		}
	}
	confirm := start.Confirm
	if confirm == "" {
		confirm = engine.ConfirmStart
	}
	w.Transitions = append(w.Transitions,
		engine.Transition{From: []string{phaseBusiness}, To: running, Label: "Il business ha recepito stime e piano: avvia l'esecuzione",
			Roles: []string{roleBusiness}, Gates: slices.Clone(start.Gates), Confirm: confirm, CommentRequired: start.CommentRequired},
		engine.Transition{From: []string{phaseBusiness}, To: planning, Label: "Torna alla pianificazione"})
	return true
}

// closeWithProjectGate: anche la chiusura segue il progetto. Il passaggio a mano resta (chi amministra può farlo
// d'ufficio), ma finché un progetto della richiesta è aperto il cancello dice che si chiude con lui.
func closeWithProjectGate(w *engine.Workflow) bool {
	changed := false
	if !slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateClosed }) {
		w.Gates = append(w.Gates, engine.Gate{Key: gateClosed, Name: "Il progetto è chiuso",
			Condition: projects.FactOpenProjects + ": <1", Message: closedMsg})
		changed = true
	}
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if t.System || !strings.EqualFold(t.To, phaseClosed) || slices.Contains(t.Gates, gateClosed) ||
			!slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, phaseRunning) }) {
			continue
		}
		t.Gates = append(t.Gates, gateClosed)
		changed = true
	}
	return changed
}

// periodMsg: cosa manca e dove si scrive.
const periodMsg = "Manca la stima di massima nel tempo: indica nei dati della richiesta da quale a quale trimestre ci si aspetta il lavoro"

// periodGate: prima della verifica del budget la richiesta dice anche quando. Il progetto che nasce eredita quel
// periodo come finestra di partenza, e la roadmap lo mostra da subito.
func periodGate(w *engine.Workflow) bool {
	changed := false
	if !slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gatePeriod }) {
		w.Gates = append(w.Gates, engine.Gate{Key: gatePeriod, Name: "La stima di massima nel tempo c'è",
			Condition: demand.FactPeriodStart + ": presente", Message: periodMsg})
		changed = true
	}
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if t.System || !strings.EqualFold(t.To, phaseBudget) || slices.Contains(t.Gates, gatePeriod) ||
			!slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, phaseTuning) }) {
			continue
		}
		t.Gates = append(t.Gates, gatePeriod)
		changed = true
	}
	return changed
}

// followProjectGate: la richiesta in portafoglio va in esecuzione insieme al suo progetto. Il passaggio a mano
// resta (chi amministra può farlo d'ufficio), ma il cancello dice che è il progetto a portarla avanti.
func followProjectGate(w *engine.Workflow) bool {
	changed := false
	if !slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateStarted }) {
		w.Gates = append(w.Gates, engine.Gate{Key: gateStarted, Name: "Il progetto è partito",
			Condition: projects.FactStartedProjects + ": >= 1", Message: startedMsg})
		changed = true
	}
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if t.System || !strings.EqualFold(t.To, phaseRunning) || slices.Contains(t.Gates, gateStarted) ||
			!slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, phasePortfolio) }) {
			continue
		}
		t.Gates = append(t.Gates, gateStarted)
		changed = true
	}
	return changed
}

// stripTechnicalReviews toglie dalla richiesta ciò che chiede valutazioni tecniche: sulla richiesta restano il
// bisogno, la stima manageriale e i macroimpatti; le valutazioni stanno sul progetto e sui suoi work package. Il
// modello snello lo fa già per le organizzazioni che lo hanno applicato; qui vale per tutte.
func stripTechnicalReviews(w *engine.Workflow) {
	var gone []string
	w.Gates = slices.DeleteFunc(w.Gates, func(g engine.Gate) bool {
		if g.Key == "analisi_tecnica" || strings.Contains(g.Condition, "_assessments") || strings.Contains(g.Condition, "assessments_") || strings.Contains(g.Condition, "impacts_to_estimate") {
			gone = append(gone, g.Key)
			return true
		}
		return false
	})
	for i := range w.Transitions {
		t := &w.Transitions[i]
		t.Gates = slices.DeleteFunc(t.Gates, func(k string) bool { return slices.Contains(gone, k) })
		if len(t.Gates) == 0 {
			t.Gates = nil
		}
	}
	w.Rules = slices.DeleteFunc(w.Rules, func(r engine.Rule) bool {
		return slices.ContainsFunc(r.Actions, func(a engine.Action) bool { return a.Kind == reviews.ActionOpen })
	})
}

// renameEvent riscrive un evento di fase («enter:Triage») con il nuovo nome; keep è falso se la fase è caduta.
func renameEvent(on string, rename map[string]string, dropped map[string]bool) (string, bool) {
	for _, ev := range []string{"enter:", "exit:"} {
		if n, ok := strings.CutPrefix(on, ev); ok {
			if dropped[n] {
				return on, false
			}
			if to, ok := rename[n]; ok {
				return ev + to, true
			}
		}
	}
	return on, true
}

// mergeGates: i cancelli del passaggio, con quelli dei passaggi che sono caduti; solo quelli che esistono, senza ripetizioni.
func mergeGates(gates []engine.Gate, lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		for _, k := range l {
			if slices.ContainsFunc(gates, func(g engine.Gate) bool { return g.Key == k }) && !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// withRule aggiunge le regole che non ci sono già (per chiave).
func withRule(rules []engine.Rule, add ...engine.Rule) []engine.Rule {
	for _, r := range add {
		if !slices.ContainsFunc(rules, func(x engine.Rule) bool { return x.Key == r.Key }) {
			rules = append(rules, r)
		}
	}
	return rules
}

// ---------------------------------------------------------------------
// Processo del progetto

// refreshProjectDefinition corregge un processo già portato su «Disegno»: dal disegno non si salta all'esecuzione, il
// messaggio del cancello del costo dice anche quando il costo manca e i cancelli e i passaggi aggiunti dopo si
// completano; dice se ha cambiato qualcosa.
func refreshProjectDefinition(w *engine.Workflow, planning, running string) bool {
	// Già applicato: si corregge ciò che la prima stesura del modello lasciava (dal disegno non si salta
	// all'esecuzione; il messaggio del cancello dice anche quando il costo manca).
	changed := false
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if running == "" || !strings.EqualFold(t.To, running) || len(t.From) < 2 {
			continue
		}
		if j := slices.IndexFunc(t.From, func(f string) bool { return strings.EqualFold(f, phaseDesign) }); j >= 0 {
			t.From = slices.Delete(slices.Clone(t.From), j, j+1)
			changed = true
		}
	}
	for i := range w.Gates {
		if g := &w.Gates[i]; g.Key == "costo_nel_budget" && g.Message != costGateMsg && strings.HasPrefix(g.Message, "Il costo pianificato supera") {
			g.Message = costGateMsg
			changed = true
		}
	}
	if partsGate(w, planning, running) {
		changed = true
	}
	if sizeGate(w, planning) {
		changed = true
	}
	if businessStep(w, planning, running) {
		changed = true
	}
	return changed
}

// addProjectDesign aggiunge al processo del progetto la fase «Disegno», i cancelli del coordinatore e del costo nel
// budget, i passaggi relativi e le regole che aprono le valutazioni dei work package.
func addProjectDesign(w *engine.Workflow, planning, running string, wpReviews []string) {
	w.Phases = append([]engine.Phase{{Name: phaseDesign, Category: "todo", Color: "#6B7280",
		Description: "Il progetto prende forma: si nomina chi lo coordina, si completa il documento dei requisiti di business e si imposta il disegno.",
		Labels:      map[string]string{"en": "Design"}}}, w.Phases...)
	w.Initial = phaseDesign
	w.Gates = append(w.Gates,
		engine.Gate{Key: "coordinatore", Name: "Chi coordina è nominato",
			Condition: "role." + roleProjectPMO + ": presente oppure role.project_manager: presente",
			Message:   "serve nominare chi coordina il progetto (il PMO di progetto o il project manager) prima di passare alla pianificazione"},
		engine.Gate{Key: "costo_nel_budget", Name: "Il costo pianificato sta nel budget approvato",
			Condition: "planned_cost: <= {approved_budget} oppure budget_status: assente",
			Message:   costGateMsg})
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, planning) }) && strings.EqualFold(t.To, running) {
			t.Gates = append(t.Gates, "costo_nel_budget")
		}
		// Sospendere o annullare vale anche dal disegno.
		if t.To != planning && !strings.EqualFold(t.To, running) && !t.System && slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, planning) }) && !slices.Contains(t.From, phaseDesign) {
			t.From = append(t.From, phaseDesign)
		}
	}
	partsGate(w, planning, running)
	w.Transitions = append(w.Transitions, engine.Transition{From: []string{phaseDesign}, To: planning, Label: "Passa alla pianificazione", Gates: []string{"coordinatore"}})
	sizeGate(w, planning)
	businessStep(w, planning, running)
	// Le valutazioni stanno sul progetto e sui suoi work package, non sulla richiesta: entrando in pianificazione
	// (i work package nati dagli impatti ci sono già) si aprono quelle previste per i work package.
	for _, k := range wpReviews {
		w.Rules = withRule(w.Rules, engine.Rule{Key: "dp_valuta_" + k, Name: "Entrando in pianificazione si apre la valutazione dei work package: " + k, On: "enter:" + planning,
			Actions: []engine.Action{{Kind: reviews.ActionOpen, Ref: k, When: wpReviewWhen[k]}}})
	}
	w.Rules = withRule(w.Rules, engine.Rule{Key: "dp_registra_in_portafoglio", Name: "Il progetto senza richiesta entra nel portafoglio", On: "enter:" + running,
		Actions: []engine.Action{{Kind: projects.ActionRegisterInPortfolio}}})
}

// ProjectDefinition porta il processo del progetto a partire da «Disegno»: si nomina chi coordina, poi si
// pianifica, e l'esecuzione parte solo se il costo pianificato sta nel budget approvato della richiesta.
func ProjectDefinition(w *engine.Workflow, wpReviews []string) (bool, error) {
	var planning, running string
	for _, p := range w.Phases {
		if p.OffPath {
			continue
		}
		switch engine.ResolveMeaning(p.Meaning, p.Name) {
		case engine.MeaningPlanning:
			planning = p.Name
		case engine.MeaningExecution:
			running = p.Name
		}
	}
	if slices.ContainsFunc(w.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, phaseDesign) }) {
		return refreshProjectDefinition(w, planning, running), nil
	}
	if planning == "" || running == "" {
		return false, errors.New("il processo non ha le fasi di pianificazione e di esecuzione")
	}
	addProjectDesign(w, planning, running, wpReviews)
	return true, nil
}

// ---------------------------------------------------------------------
// Documento dei requisiti di business (BR)

// brTemplate è il modello di pagina del BR, con i segnaposto della richiesta d'origine.
func brTemplate(lang string) (name, body string) {
	if lang == "en" {
		return "Business requirements (BR)", `> [!NOTA] This page starts from the request and is completed in the project: what is written here is what the project is asked to deliver.

## Context and need
{{richiesta.descrizione}}

## Objectives
{{richiesta.obiettivi}}

## Business requirements
{{richiesta.requisiti_business}}

## Expected benefits
{{richiesta.benefici_attesi}}

## Scope and constraints
{{richiesta.perimetro_vincoli}}

## Estimate and requested budget
Highest estimate (euro): {{richiesta.estimate_max}}

Approved budget (euro): {{richiesta.approved_budget}}

## Personal data and artificial intelligence
To be completed: does the project process personal data? Does it use artificial intelligence? Say which and why.

## Impact on the areas
To be completed: which applications, teams and areas are affected, and how.

## Acceptance criteria
To be completed: how the business will recognise that the requirements are met.
`
	}
	return "Requisiti di business (BR)", `> [!NOTA] Questa pagina parte dalla richiesta e si completa nel progetto: ciò che è scritto qui è ciò che al progetto si chiede di consegnare.

## Contesto e bisogno
{{richiesta.descrizione}}

## Obiettivi
{{richiesta.obiettivi}}

## Requisiti di business
{{richiesta.requisiti_business}}

## Benefici attesi
{{richiesta.benefici_attesi}}

## Perimetro e vincoli
{{richiesta.perimetro_vincoli}}

## Stima e budget richiesto
Stima massima (euro): {{richiesta.estimate_max}}

Budget approvato (euro): {{richiesta.approved_budget}}

## Dati personali e intelligenza artificiale
Da compilare: il progetto tratta dati personali? Usa l'intelligenza artificiale? Dire quali e perché.

## Impatti sulle aree
Da compilare: quali applicazioni, team e aree ne sono toccati, e come.

## Criteri di accettazione
Da compilare: come il business riconoscerà che i requisiti sono soddisfatti.
`
}

func applyDocumentPlan(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, lang string, res *Result) error {
	if d.Pdoc == nil {
		return nil
	}
	tplName, body := brTemplate(lang)
	// Il modello di pagina, comune a tutti gli spazi. Un modello con lo stesso nome già c'è: non si tocca, a meno
	// che sia vuoto.
	q := demandprojectsql.New(tx)
	_, err := q.PageTemplateBody(ctx, templateKey)
	tplNew := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !tplNew {
		return err
	}
	if tplNew {
		if err := q.InsertPageTemplate(ctx, demandprojectsql.InsertPageTemplateParams{ID: db.NewID(), Key: templateKey, Name: tplName,
			Description: pick(lang, "Il documento dei requisiti di business: parte dai dati della richiesta e si completa nel progetto.",
				"The business requirements document: it starts from the request data and is completed in the project."), Body: body}); err != nil {
			return err
		}
	}
	res.add("setting", templateKey, pick(lang, "Modello di pagina: ", "Page template: ")+tplName, tplNew)

	created, err := d.Pdoc.EnsureSpace(ctx, tx, actor, "PROG", pick(lang, "Documenti dei progetti", "Project documents"))
	if err != nil {
		return fmt.Errorf("spazio dei documenti: %w", err)
	}
	if created {
		res.add("space", "PROG", pick(lang, "Documenti dei progetti", "Project documents"), true)
	}
	cur, err := d.Pdoc.Config(ctx, tx, actor)
	if err != nil {
		return err
	}
	rows := cur.Rows
	idx := slices.IndexFunc(rows, func(r docplan.Row) bool { return r.Key == planRowKey })
	changed := false
	switch {
	case idx < 0:
		phase, err := firstPlanPhase(ctx, tx, d, actor)
		if err != nil {
			return err
		}
		rows = append(rows, docplan.Row{Key: planRowKey, Name: tplName, Phase: phase, AuthorRole: "business_owner", ApproverRole: defaultRowBy,
			Template: templateKey, Source: notes})
		changed = true
	default:
		// La riga c'è già (modello regolato): resta com'è, salvo il modello di pagina se è vuoto e chi approva.
		r := &rows[idx]
		if r.Template == "" {
			r.Template, changed = templateKey, true
		}
		if r.ApproverRole != defaultRowBy {
			r.ApproverRole, changed = defaultRowBy, true
		}
	}
	res.add("document_plan", planRowKey, tplName, idx < 0)
	if !changed {
		return nil
	}
	if _, err := d.Pdoc.Save(ctx, tx, actor, docplan.Package{Rows: rows}); err != nil {
		return fmt.Errorf("piano documentale: %w", err)
	}
	return nil
}

// firstPlanPhase è il nome della prima fase del modello di piano predefinito dei progetti ("" se non si trova).
func firstPlanPhase(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor) (string, error) {
	if d.Proj == nil {
		return "", nil
	}
	def, err := demandprojectsql.New(tx).DefaultPlanTemplate(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	tpls, err := d.Proj.PlanTemplates(ctx, tx, actor)
	if err != nil {
		return "", err
	}
	for _, t := range tpls {
		if t.Key == def && len(t.Phases) > 0 {
			return t.Phases[0].Name, nil
		}
	}
	return "", nil
}
