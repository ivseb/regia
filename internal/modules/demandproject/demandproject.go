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
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/modules/demandproject/internal/demandprojectsql"
	"regia/internal/modules/docplan"
	"regia/internal/modules/projects"
	"regia/internal/modules/regulated"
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
	partsMsg     = "qualche area non ha ancora accettato la sua parte del progetto (si vede nella scheda dei work package): vai avanti lo stesso?"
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

// isNew dice se questa applicazione del modello ha creato la voce.
func (r *Result) isNew(key string) bool {
	return slices.ContainsFunc(r.Items, func(it Item) bool { return it.Key == key && it.New })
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
		// Il progetto può partire anche con il solo PMO di progetto: senza un project manager i questionari
		// sono suoi, non di chi ha messo l'ultima firma. Solo quando il ruolo nasce: poi decide l'organizzazione.
		if err := q.AddReviewOwner(ctx, demandprojectsql.AddReviewOwnerParams{After: "project_manager", Role: roleProjectPMO}); err != nil {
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
			settings, err := json.Marshal(engine.FieldSettings{Markdown: true, FromDiscovery: f.Discovery})
			if err != nil {
				return err
			}
			if err := q.InsertMarkdownField(ctx, demandprojectsql.InsertMarkdownFieldParams{ID: fieldID, Key: f.Key, Name: f.Name, Help: f.Help, Settings: settings}); err != nil {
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
	outcomes := fmt.Sprintf(`{"approve": %q, "reject": "Respinta", "defer": %q}`, phasePortfolio, phaseTuning)
	if ok {
		return completeBudgetPolicy(ctx, tx, []byte(outcomes))
	}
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

// completeBudgetPolicy segue la fase di approvazione quando questa ha avuto le firme di uffici e comitati dopo la prima
// applicazione del modello; una politica cambiata dall'organizzazione resta com'è.
func completeBudgetPolicy(ctx context.Context, tx pgx.Tx, outcomes []byte) error {
	twin, err := demandprojectsql.New(tx).TwinBudgetRules(ctx, demandprojectsql.TwinBudgetRulesParams{TypeKey: demand.TypeKey, SourceStage: demand.ApprovalStage, Outcomes: outcomes})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = approval.ApplyStarterPolicy(ctx, tx, phaseBudget, twin, approval.Approver{Role: "sponsor"})
	return err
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
	rows, err := demandprojectsql.New(tx).WorkPackageReviewTypes(ctx)
	if err != nil {
		return err
	}
	types := make([]ReviewRef, len(rows))
	for i, r := range rows {
		types[i] = ReviewRef{Key: r.Key, Name: r.Name}
	}
	return publishNew(ctx, tx, d, actor, res, projectProc, phaseDesign, func(w *engine.Workflow) (bool, error) { return ProjectDefinition(w, types) })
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
