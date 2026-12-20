package approval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Policy è il contenuto di approval_policies.rules.
type Policy struct {
	// Outcomes: stato di arrivo per ogni esito.
	Outcomes struct {
		Approve string `json:"approve"`
		Reject  string `json:"reject"`
		Defer   string `json:"defer"`
	} `json:"outcomes"`
	// Rules: vince la prima la cui condizione è vera.
	Rules []Rule `json:"rules"`
	// DueDays: giorni lavorativi entro cui decidere (0 = nessuna scadenza; reminders.go).
	DueDays int `json:"due_days,omitempty"`
}

type Rule struct {
	When  When   `json:"when"`
	Steps []Step `json:"steps"`
}

// When: condizioni sui fatti dell'elemento. Importi in centesimi.
type When struct {
	AmountLTE *int64 `json:"amount_lte,omitempty"`
	AmountGT  *int64 `json:"amount_gt,omitempty"`
	Driver    string `json:"driver,omitempty"`
	// RiskLTE e RiskGT: soglie sul punteggio di rischio (deroghe ai requisiti, passo 6).
	RiskLTE *int `json:"risk_lte,omitempty"`
	RiskGT  *int `json:"risk_gt,omitempty"`
	// If: condizione libera sui fatti dell'elemento, nel linguaggio delle regole di processo
	// (es. «dimensione: grande», «metodologia: correttivo»). Si combina con le altre chiavi: tutte vere.
	If string `json:"if,omitempty"`
}

// Step: gli approvatori di un passo decidono in parallelo; i passi vanno in sequenza.
type Step struct {
	Independent bool       `json:"independent,omitempty"`
	excluded    []string   // persone che hanno eseguito il lavoro all'apertura del passo, mai ricevute dal client
	Approvers   []Approver `json:"approvers"`
	// Mode: «all» = devono firmare tutti (ogni titolare del ruolo o membro del gruppo), «any» = ne basta
	// uno (la prima firma chiude il passo). Vuoto = come «all» all'apertura di una richiesta nuova; le richieste
	// già aperte senza modalità si chiudono come prima, con una firma.
	Mode string `json:"mode,omitempty"`
}

const (
	ModeAll = "all"
	ModeAny = "any"
)

// stepMode: la modalità che una richiesta nuova registra sul passo.
func stepMode(st Step) string {
	if st.Mode == ModeAny {
		return ModeAny
	}
	return ModeAll
}

type Approver struct {
	Role   string `json:"role,omitempty"`   // ruolo stakeholder sull'elemento
	Body   string `json:"body,omitempty"`   // id dell'organo di governance o, come prima, il suo tipo (bodies.go)
	Member string `json:"member,omitempty"` // membro preciso
	Group  string `json:"group,omitempty"`  // id di un gruppo dell'organizzazione: decide chi ne è membro
}

// Facts sono i dati dell'elemento usati dalle condizioni; li fornisce il modulo di dominio.
type Facts struct {
	PhaseID     string // solo cancelli di progetto, mai visibile nel linguaggio delle condizioni
	AmountCents *int64
	Driver      string
	// Risk: punteggio del rischio residuo (deroghe), per le soglie risk_lte e risk_gt.
	Risk *int
	// Extra: dati della richiesta, non dell'elemento ancorato (per esempio la classe e il rinnovo di una deroga),
	// uniti ai fatti dell'elemento nella valutazione della condizione libera (When.If). Le chiavi si scrivono come
	// i fatti: minuscole, senza spazi.
	Extra map[string]any
}

type FactsFunc func(ctx context.Context, tx pgx.Tx, el *engine.Element) (Facts, error)

type Service struct {
	// Guard verifica il perimetro del soggetto prima di ogni firma favorevole.
	Guard func(context.Context, pgx.Tx, string, string) error
	eng   *engine.Service
	facts map[string]FactsFunc // per modulo del tipo, es. "strategy"
	// closers: reazioni alla chiusura delle richieste con un soggetto diverso dallo
	// stage-gate (budget, trasferimenti), al posto del cambio di stato dell'elemento.
	closers map[string]CloseFunc
	// separate: soggetti in cui chi ha chiesto l'approvazione non può deciderla
	// (separazione dei compiti, es. le deroghe ai requisiti).
	separate map[string]bool
	// together: se la richiesta di un processo che si apre si approva già insieme a un'altra catena
	// (il budget, single_chain.go); restituisce la nota da scrivere, vuota se la richiesta segue la sua strada.
	together TogetherFunc
	// opened: reazioni all'apertura di una richiesta con passi assegnati a organi (l'ordine del giorno
	// composto, governance/agenda.go).
	opened []OpenedFunc
}

// OpenedFunc reagisce all'apertura di una richiesta con almeno un passo assegnato a un organo: riceve
// l'elemento e gli id degli organi, nella stessa transazione.
type OpenedFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, requestID string, bodyIDs []string) error

// OnOpened registra una reazione all'apertura di una richiesta con passi di un organo.
func (s *Service) OnOpened(fn OpenedFunc) { s.opened = append(s.opened, fn) }

// CloseFunc reagisce all'esito (approved, approved_with_conditions, rejected, deferred)
// di una richiesta di approvazione, nella stessa transazione della decisione.
type CloseFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error

// Register collega il motore di approvazione al motore degli elementi.
func Register(eng *engine.Service) *Service {
	s := &Service{eng: eng, facts: map[string]FactsFunc{}, closers: map[string]CloseFunc{}, separate: map[string]bool{}}
	eng.OnTransition(s.onTransition)
	return s
}

// Facts registra il fornitore di fatti per un tipo di elemento.
func (s *Service) Facts(typeKey string, fn FactsFunc) { s.facts[typeKey] = fn }

// OnClose registra la reazione alla chiusura delle richieste di un soggetto (es. "budget").
func (s *Service) OnClose(subject string, fn CloseFunc) { s.closers[subject] = fn }

// SeparateRequester impone la separazione dei compiti per un soggetto: chi ha chiesto
// l'approvazione non può decidere nessun passo, nemmeno per delega o tramite il gruppo. Con la
// separazione dei passi (mayDecideWhy) la regola vale ormai per ogni soggetto; resta per la
// riassegnazione e per le decisioni registrate in seduta.
func (s *Service) SeparateRequester(subject string) { s.separate[subject] = true }

var (
	ErrNotPending  = errors.New("la decisione è già stata presa")
	ErrNotYourTurn = errors.New("questo passo non è ancora attivo: si attende il passo precedente")
	// ErrSelfApproval: separazione dei compiti, chi ha chiesto non decide.
	ErrSelfApproval = fmt.Errorf("%w: chi ha chiesto l'approvazione non può deciderla (separazione dei compiti)", engine.ErrForbidden)
	// ErrOtherStep: separazione dei passi, chi ha deciso un passo non ne decide un altro della stessa richiesta.
	ErrOtherStep = fmt.Errorf("%w: hai già deciso un altro passo di questa approvazione: questo lo decidono gli altri del passo o il loro sostituto", engine.ErrForbidden)
)

func (s *Service) onTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Transition.Approval == "" {
		return nil
	}
	return s.open(ctx, tx, ev)
}

// policyFor trova la politica attiva per la fase (o la chiave) e il tipo dell'elemento; nil se non c'è.
func policyFor(ctx context.Context, tx pgx.Tx, stage, typeID string) (string, *Policy, error) {
	var policyID string
	var raw []byte
	err := tx.QueryRow(ctx, `select id, rules from approval_policies
		where active and stage = $1 and (type_id = $2 or type_id is null)
		order by type_id nulls last limit 1`, stage, typeID).Scan(&policyID, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	var p Policy
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", nil, err
	}
	return policyID, &p, nil
}

func (s *Service) open(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	el := ev.Element
	policyID, p, err := policyFor(ctx, tx, ev.To, el.TypeID)
	if err != nil {
		return err
	}
	if p == nil {
		return engine.InvalidParams("validation.approval.no_policy_for_stage", "approval", map[string]any{"stage": ev.To}, "nessuna politica di approvazione per la fase %q", ev.To)
	}
	facts := Facts{}
	if fn, ok := s.facts[el.TypeKey]; ok {
		if facts, err = fn(ctx, tx, el); err != nil {
			return err
		}
	}
	rule, ok, err := s.match(ctx, tx, el, p.Rules, facts)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.approval.no_matching_rule", "approval", "nessuna regola della politica si applica a questa richiesta")
	}
	var tg Together
	if s.together != nil && ev.Transition.Approval == "stage_gate" && len(rule.Steps) > 0 {
		if tg, err = s.together(ctx, tx, el); err != nil {
			return err
		}
	}
	reqID, closed, err := s.createReq(ctx, tx, ev.Actor, el, policyID, ev.To, ev.Transition.Approval, facts.AmountCents, rule, tg)
	if err != nil || !closed {
		return err
	}
	// Chiusa subito (tutti gli approvatori hanno già approvato il budget): la richiesta prosegue come dopo
	// un'approvazione normale (single_chain.go).
	return s.finish(ctx, tx, ev.Actor, reqID, el.ID, policyID, ev.Transition.Approval, "approved", tg.Note)
}

// OpenSubject apre una richiesta di approvazione che non nasce da un cambio di stato
// (budget, trasferimenti). La politica è quella attiva con stage = policyStage; la regola
// si sceglie sull'importo indicato (e sul driver della domanda). Restituisce "" se non
// serve approvazione: nessuna politica attiva, oppure la regola scelta non ha passi.
// L'esito arriva alla reazione registrata con OnClose per il soggetto.
func (s *Service) OpenSubject(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element,
	subject, policyStage, label string, amountCents int64) (string, error) {
	policyID, rule, ok, err := s.selectSubject(ctx, tx, el, policyStage, amountCents)
	if err != nil || policyID == "" {
		return "", err
	}
	if !ok {
		return "", engine.InvalidParams("validation.approval.no_rule_for_amount", "approval", map[string]any{"policy": policyStage}, "nessuna regola della politica %q si applica a questo importo", policyStage)
	}
	if len(rule.Steps) == 0 {
		return "", nil
	}
	// Un importo zero (cancelli di fase, change request) non è un importo: la richiesta non lo porta,
	// così nessuno legge «Importo 0 €».
	var amount *int64
	if amountCents != 0 {
		amount = &amountCents
	}
	return s.create(ctx, tx, actor, el, policyID, label, subject, amount, rule)
}

// OpenSubjectRule apre una richiesta con i passi indicati dal chiamante, senza politica:
// per i casi in cui l'approvatore dipende dai dati (es. il responsabile del nodo comune a due
// stanziamenti). Una regola senza passi è un errore, perché qualcuno deve decidere.
func (s *Service) OpenSubjectRule(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element,
	subject, label string, amountCents int64, rule Rule) (string, error) {
	if len(rule.Steps) == 0 {
		return "", engine.InvalidParams("validation.approval.no_approver", "approval", map[string]any{"label": label}, "nessun approvatore per %q", label)
	}
	if subject == "value_review" {
		return s.create(ctx, tx, actor, el, "", label, subject, nil, rule)
	}
	return s.create(ctx, tx, actor, el, "", label, subject, &amountCents, rule)
}

// OpenSubjectWith è come OpenSubject, ma la regola si sceglie sui fatti indicati (per
// esempio il punteggio di rischio di una deroga) invece che su un importo. Restituisce ""
// senza politica attiva; una regola senza passi è un errore, perché qualcuno deve decidere.
func (s *Service) OpenSubjectWith(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element,
	subject, policyStage, label string, f Facts) (string, error) {
	policyID, p, err := policyFor(ctx, tx, policyStage, el.TypeID)
	if err != nil || p == nil {
		return "", err
	}
	rule, ok, err := s.match(ctx, tx, el, p.Rules, f)
	if err != nil {
		return "", err
	}
	if !ok || len(rule.Steps) == 0 {
		return "", engine.InvalidParams("validation.approval.no_approvers_for_case", "approval", map[string]any{"policy": policyStage}, "la politica %q non prevede approvatori per questo caso", policyStage)
	}
	return s.create(ctx, tx, actor, el, policyID, label, subject, f.AmountCents, rule)
}

// looseTitle: il titolo di una richiesta che non riguarda un elemento (un trasferimento tra due aree: «Da → A»).
func looseTitle(el *engine.Element) string {
	if el.ID != "" {
		return ""
	}
	return el.Title
}

// create scrive la richiesta e i suoi passi, risolve gli assegnatari e avvisa i primi.
func (s *Service) create(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, policyID, stage, subject string,
	amount *int64, rule Rule) (string, error) {
	id, _, err := s.createReq(ctx, tx, actor, el, policyID, stage, subject, amount, rule, Together{})
	return id, err
}

// createReq è create con, in più, l'approvazione insieme a un'altra catena (single_chain.go): i passi di chi ha già
// approvato quella catena nascono «saltati» con la nota come commento. Se non ne resta nessuno la richiesta
// nasce approvata, nessuno viene avvisato e restituisce closed; altrimenti prosegue con i passi rimasti.
func (s *Service) createReq(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, policyID, stage, subject string,
	amount *int64, rule Rule, tg Together) (reqID string, closed bool, err error) {
	var version *int
	if subject == "kb_document" {
		var strict bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from responsibility_rules where rules->>'controlled_docs'='true')`).Scan(&strict); err != nil {
			return "", false, err
		}
		if strict {
			if e := tx.QueryRow(ctx, "select version from kb_pages where element_id=$1", el.ID).Scan(&version); e != nil {
				return "", false, e
			}
			var review, sign bool
			for _, step := range rule.Steps {
				for _, a := range step.Approvers {
					if (a.Role == "doc_reviewer" || a.Role == "doc_approver") && step.Mode == ModeAny && len(step.Approvers) > 1 && !engine.ActsAsAdmin(actor) {
						return "", false, engine.Invalid("rules", "Per i documenti controllati la revisione e la firma devono essere obbligatorie. Chiedi al responsabile dell’iter di separarle dalle alternative.")
					}
					review = review || a.Role == "doc_reviewer"
					sign = sign || a.Role == "doc_approver"
				}
			}
			if !review {
				rule.Steps = append([]Step{{Approvers: []Approver{{Role: "doc_reviewer"}}}}, rule.Steps...)
			}
			if !sign {
				rule.Steps = append(rule.Steps, Step{Approvers: []Approver{{Role: "doc_approver"}}})
			}
		}
	}
	if tg.Note == "" {
		if e := checkCoverage(ctx, tx, actor, el, rule); e != nil {
			return "", false, e
		}
	}
	reqID = db.NewID()
	// policy_version: la versione in vigore, così alla chiusura valgono le regole di adesso (policies.go).
	if _, err := tx.Exec(ctx, `insert into approval_requests (tenant_id, id, element_id, policy_id, stage, subject, amount_cents, requested_by, policy_version, title, controlled_version)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, (select version from approval_policies where id = $3), $8,$9)`,
		reqID, sqlval.Nullable(el.ID), sqlval.Nullable(policyID), stage, subject, amount, sqlval.Nullable(actor.MemberID), looseTitle(el), version); err != nil {
		return "", false, err
	}
	for i, st := range rule.Steps {
		for _, a := range st.Approvers {
			var bodyID *string
			if a.Body != "" {
				// Un organo preciso o, nelle politiche di prima, il primo organo del tipo (bodies.go).
				id, err := resolveBody(ctx, tx, a.Body)
				if err != nil {
					return "", false, err
				}
				if id == "" {
					if bodyByID(a.Body) {
						return "", false, engine.InvalidCode("validation.approval.body_gone", "approval",
							"l'organo che deve decidere è archiviato o non c'è più: cambia chi approva in «Chi approva»")
					}
					name := bodyKindName(a.Body)
					return "", false, engine.InvalidParams("validation.approval.body_not_configured", "approval", map[string]any{"body": name, "body_key": a.Body},
						"nessun organo «%s» configurato: crealo in Governance o cambia chi approva in «Chi approva»", name)
				}
				bodyID = &id
			}
			var groupID *string
			if a.Group != "" {
				// Un gruppo senza membri attivi lascerebbe la richiesta ferma.
				var name string
				var n int
				err := tx.QueryRow(ctx, `select g.name, (select count(*) from group_effective_members(g.id) gm(member_id)
					join members m on m.tenant_id = g.tenant_id and m.id = gm.member_id and m.status = 'active')
					from groups g where g.id::text = $1`, a.Group).Scan(&name, &n)
				if errors.Is(err, pgx.ErrNoRows) {
					return "", false, engine.InvalidCode("validation.approval.group_gone", "approval",
						"il gruppo che deve decidere non c'è più: cambia chi approva in «Chi approva»")
				}
				if err != nil {
					return "", false, err
				}
				if n == 0 {
					return "", false, engine.InvalidParams("validation.approval.group_empty", "approval", map[string]any{"group": name},
						"il gruppo «%s» non ha membri attivi: aggiungili in «Persone e gruppi» o cambia chi approva in «Chi approva»", name)
				}
				groupID = &a.Group
			}
			var level signerLevel
			if a.Role != "" {
				var found bool
				if level, found, err = findSignerLevel(ctx, tx, el.ID, a.Role); err != nil {
					return "", false, err
				} else if !found {
					name, err := roleDisplayName(ctx, tx, a.Role)
					if err != nil {
						return "", false, err
					}
					// Dice anche dove si rimedia, secondo il tipo di elemento (empty_steps.go).
					return "", false, roleMissing(el, a.Role, name)
				}
			}
			if _, err := tx.Exec(ctx, `insert into approval_steps (tenant_id, id, request_id, ordinal, parallel_group,
				approver_member_id, approver_body_id, approver_role_key, approver_group_id, mode, review_exclusions,
				approver_level, approver_level_unit_id) values (app_tenant(), $1, $2, $3, $3, $4, $5, $6, $7, $8, $9::text[]::uuid[], $10, $11)`,
				db.NewID(), reqID, i+1, sqlval.Nullable(a.Member), bodyID, sqlval.Nullable(a.Role), groupID, stepMode(st), st.excluded,
				sqlval.Nullable(level.Level), sqlval.Nullable(level.UnitID)); err != nil {
				return "", false, err
			}
		}
	}
	if version != nil && !engine.ActsAsAdmin(actor) {
		if e := checkDocumentSignatures(ctx, tx, reqID); e != nil {
			return "", false, e
		}
	}
	var covered, remaining []string
	if tg.Note != "" {
		if covered, remaining, err = coverSteps(ctx, tx, reqID, tg.RequestID, tg.Note); err != nil {
			return "", false, err
		}
		if len(remaining) == 0 {
			return reqID, true, s.markTogether(ctx, tx, actor, el, reqID, stage, tg.Note, len(rule.Steps))
		}
	}
	if err := setDue(ctx, tx, reqID, policyID); err != nil {
		return "", false, err
	}
	if _, err := tx.Exec(ctx, "select approval_refresh_assignees($1)", reqID); err != nil {
		return "", false, err
	}
	if err := climbBlockedSteps(ctx, tx, actor, reqID); err != nil {
		return "", false, err
	}
	if err := notify.ApprovalActive(ctx, tx, actor.MemberID, reqID, 0); err != nil {
		return "", false, err
	}
	if len(s.opened) > 0 && el.ID != "" {
		rows, err := tx.Query(ctx, `select distinct approver_body_id::text from approval_steps where request_id = $1 and approver_body_id is not null`, reqID)
		if err != nil {
			return "", false, err
		}
		bodies, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return "", false, err
		}
		if len(bodies) > 0 {
			for _, fn := range s.opened {
				if err := fn(ctx, tx, actor, el, reqID, bodies); err != nil {
					return "", false, err
				}
			}
		}
	}
	if el.ID != "" {
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "approval", "requested", map[string]any{"request_id": reqID, "stage": stage, "steps": len(rule.Steps)}, nil); err != nil {
			return "", false, err
		}
	}
	payload := map[string]any{"element_id": sqlval.Nullable(el.ID), "stage": stage, "amount_cents": amount}
	if subject != "stage_gate" {
		payload["subject"] = subject
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "approval.open", EntityType: "approval_request", EntityID: reqID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return "", false, err
	}
	if el.ID == "" {
		return reqID, false, nil
	}
	if len(covered) > 0 {
		if err := s.recordPartial(ctx, tx, actor, el.ID, reqID, stage, tg.Note, covered, remaining); err != nil {
			return "", false, err
		}
	}
	// Avvisi dell'organizzazione: «quando si apre un'approvazione, avvisa…» (solo per le richieste di un processo).
	return reqID, false, s.eng.NotifyOrgRules(ctx, tx, actor, el, engine.OrgApprovalOpened, stage)
}

// match sceglie la prima regola la cui condizione è vera. I fatti dell'elemento per le condizioni libere (If)
// si calcolano una volta sola e solo se qualche regola ne ha una.
func (s *Service) match(ctx context.Context, tx pgx.Tx, el *engine.Element, rules []Rule, f Facts) (Rule, bool, error) {
	return s.matchUsing(ctx, tx, el, rules, f, nil)
}

// matchUsing riusa i fatti della stessa lettura di un piano. Extra viene unito
// su una copia per ciascun cancello e non può propagarsi alla fase successiva.
func (s *Service) matchUsing(ctx context.Context, tx pgx.Tx, el *engine.Element, rules []Rule, f Facts, ef engine.Facts) (Rule, bool, error) {
	for _, r := range rules {
		if !matches(r.When, f) {
			continue
		}
		if r.When.If != "" {
			cond, err := engine.ParseCondition(r.When.If)
			if err != nil {
				return Rule{}, false, fmt.Errorf("condizione di una regola della politica non valida: %w", err)
			}
			if ef == nil {
				var err error
				if ef, err = s.eng.ElementFacts(ctx, tx, el); err != nil {
					return Rule{}, false, err
				}
			}
			if len(f.Extra) > 0 {
				// Copia: i fatti dell'elemento non cambiano da una richiesta all'altra, i dati della richiesta sì.
				merged := make(engine.Facts, len(ef)+len(f.Extra))
				for k, v := range ef {
					merged[k] = v
				}
				for k, v := range f.Extra {
					merged.Set(k, v)
				}
				if !cond.Eval(merged) {
					continue
				}
			} else if !cond.Eval(ef) {
				continue
			}
		}
		if err := bindIndependent(ctx, tx, el.ID, f.PhaseID, &r); err != nil {
			return Rule{}, false, err
		}
		return r, true, nil
	}
	return Rule{}, false, nil
}

// matches: le chiavi di soglia (importo, driver, rischio) della condizione sono vere per i fatti.
func matches(w When, f Facts) bool {
	if w.AmountLTE != nil && (f.AmountCents == nil || *f.AmountCents > *w.AmountLTE) {
		return false
	}
	if w.AmountGT != nil && (f.AmountCents == nil || *f.AmountCents <= *w.AmountGT) {
		return false
	}
	if w.Driver != "" && w.Driver != f.Driver {
		return false
	}
	if w.RiskLTE != nil && (f.Risk == nil || *f.Risk > *w.RiskLTE) {
		return false
	}
	if w.RiskGT != nil && (f.Risk == nil || *f.Risk <= *w.RiskGT) {
		return false
	}
	return true
}

// candidatesSQL: membri che possono decidere un passo ($1 = id del passo), prima delle deleghe. Con l'ultimo
// «except» chi ha già firmato un passo «devono firmare tutti» non lo firma due volte e non risulta più
// tra chi deve decidere.
const candidatesSQL = `
	select st.approver_member_id from approval_steps st where st.id = $1 and st.approver_member_id is not null
	union
	select sh.member_id
	from approval_steps st
	join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
	join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
	cross join lateral signer_holders(rq.element_id, r.id, coalesce(st.approver_level, 'element'), st.approver_level_unit_id) sh(member_id)
	where st.id = $1
	union
	select bm.member_id from approval_steps st
	cross join lateral body_effective_members(st.approver_body_id) bm
	where st.id = $1 and bm.voting
	union
	select pm.member_id from approval_step_members pm where pm.step_id = $1
	union
	select gm.member_id from approval_steps st
	cross join lateral group_effective_members(st.approver_group_id) gm(member_id)
	where st.id = $1 and st.approver_group_id is not null
	except
	select sg.member_id from approval_step_signatures sg where sg.step_id = $1`

// Separazione dei passi: chi ha chiesto l'approvazione, o ne ha già deciso un
// passo, non decide un altro passo della stessa richiesta, nemmeno da sostituto o tramite il gruppo; la
// decisione resta agli altri del passo o al sostituto di uno di loro. Il sostituto di chi è escluso non
// decide al suo posto: altrimenti chi chiede l'approvazione se la farebbe dare da una persona scelta da lui.
// Le decisioni registrate in seduta sono dell'organo e non contano.
const (
	ExcludedContributor = "contributor" // partecipa al lavoro sottoposto a verifica
	ExcludedRequested   = "requested"   // ha chiesto l'approvazione
	ExcludedDecided     = "decided"     // ha deciso un altro passo
)

// excludedBase: chi non può decidere il passo $1, con il motivo.
const excludedBase = `
	select rq.requested_by, 'requested' from approval_steps st
	join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
	where st.id = $1 and rq.requested_by is not null
 union all
 select coalesce(sg.signed_by,sg.member_id), 'decided' from approval_steps st
 join approval_steps o on o.tenant_id=st.tenant_id and o.request_id=st.request_id and o.id<>st.id
 join approval_step_signatures sg on sg.tenant_id=o.tenant_id and sg.step_id=o.id
 where st.id=$1 and o.meeting_id is null and o.decision<>'skipped'
	union all
	select o.decided_by, 'decided' from approval_steps st
	join approval_steps o on o.tenant_id = st.tenant_id and o.request_id = st.request_id and o.id <> st.id
	where st.id = $1 and o.decided_by is not null and o.meeting_id is null and o.decision not in ('pending', 'skipped')`

// Preparatori: chi ha preparato l'oggetto della richiesta non lo approva, nemmeno da sostituto, come chi
// l'ha inviata. Il modulo del soggetto registra una query che, dato l'id della richiesta (rq.id), restituisce
// i membri che l'hanno preparato; il motivo è lo stesso della separazione dei compiti.
var (
	preparersMu  sync.RWMutex
	preparersSQL = map[string]preparerRule{}
)

// RegisterPreparers registra, per un soggetto, la query dei preparatori: una colonna (member id) e il riferimento
// «rq.id» alla richiesta, per esempio `select b.created_by from budgets b where b.approval_request_id = rq.id`.
func RegisterPreparers(subject, sql string) {
	registerPreparerRule(subject, preparerRule{sql, ExcludedRequested})
}

// RegisterContributors identifica le persone che hanno svolto il lavoro,
// distinguendole da chi ha solo inviato la richiesta.
func RegisterContributors(subject, sql string) {
	registerPreparerRule(subject, preparerRule{sql, ExcludedContributor})
}

type preparerRule struct{ sql, reason string }

func registerPreparerRule(subject string, rule preparerRule) {
	preparersMu.Lock()
	defer preparersMu.Unlock()
	preparersSQL[subject] = rule
}

// excludedQuery è excludedBase più i preparatori dei soggetti registrati.
func excludedQuery() string {
	preparersMu.RLock()
	defer preparersMu.RUnlock()
	q := excludedBase
	subjects := make([]string, 0, len(preparersSQL))
	for k := range preparersSQL {
		subjects = append(subjects, k)
	}
	sort.Strings(subjects)
	for _, k := range subjects {
		q += `
	union all
	select p.member_id, '` + preparersSQL[k].reason + `' from approval_steps st
	join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.subject = '` + strings.ReplaceAll(k, "'", "''") + `'
	cross join lateral (` + preparersSQL[k].sql + `) p(member_id)
	where st.id = $1 and p.member_id is not null`
	}
	return q
}

// excludedWhy dice perché il membro non può decidere il passo ("" = non è escluso).
func excludedWhy(ctx context.Context, tx pgx.Tx, stepID, memberID string) (string, error) {
	if memberID == "" {
		return "", nil
	}
	// In un'organizzazione con una sola persona attiva (per esempio un laboratorio personale) non c'è
	// nessun altro a cui lasciare la decisione: la separazione non si applica.
	var attivi int
	if err := tx.QueryRow(ctx, `select count(*) from members where status = 'active'`).Scan(&attivi); err != nil {
		return "", err
	}
	if attivi <= 1 {
		return "", nil
	}
	var why string
	err := tx.QueryRow(ctx, `select x.why from (`+excludedQuery()+`) x(member_id, why) where x.member_id = $2
		order by x.why = 'decided' desc limit 1`, stepID, memberID).Scan(&why)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return why, err
}

// mayDecideWhy: l'attore può decidere il passo (direttamente o da sostituto) e non ne è escluso;
// restituisce anche il motivo dell'esclusione, quando l'attore sarebbe tra chi decide.
func mayDecideWhy(ctx context.Context, tx pgx.Tx, stepID, memberID string) (bool, *string, string, error) {
	ok, from, err := mayDecideRaw(ctx, tx, stepID, memberID)
	if err != nil || !ok {
		return false, nil, "", err
	}
	why, err := excludedWhy(ctx, tx, stepID, memberID)
	if err != nil || why != "" {
		return false, nil, why, err
	}
	if from != nil {
		// Da sostituto: vale l'esclusione di chi ha delegato. Fra più deleganti si sceglie uno non escluso.
		froms, err := delegatorsFor(ctx, tx, stepID, memberID)
		if err != nil {
			return false, nil, "", err
		}
		first := ""
		for _, f := range froms {
			w, err := excludedWhy(ctx, tx, stepID, f)
			if err != nil {
				return false, nil, "", err
			}
			if w == "" {
				return true, &f, "", nil
			}
			if first == "" {
				first = w
			}
		}
		return false, nil, first, nil
	}
	return true, nil, "", nil
}

// delegatorsFor: chi, tra quelli che possono decidere il passo, ha delegato oggi le approvazioni al membro.
func delegatorsFor(ctx context.Context, tx pgx.Tx, stepID, memberID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select distinct d.from_member_id::text from delegations d
		where d.to_member_id = $2 and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to
		  and d.from_member_id in (`+candidatesSQL+`) order by 1`, stepID, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// mayDecideRaw: l'attore è tra i candidati, oppure ha una delega valida da uno di loro. Non guarda la
// separazione dei passi (mayDecideWhy): serve anche a dire chi vede la richiesta.
func mayDecideRaw(ctx context.Context, tx pgx.Tx, stepID, memberID string) (bool, *string, error) {
	var direct bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from (`+candidatesSQL+`) c(member_id) where c.member_id = $2)`, stepID, memberID).Scan(&direct); err != nil {
		return false, nil, err
	}
	if direct {
		return true, nil, nil
	}
	var from string
	err := tx.QueryRow(ctx, `select d.from_member_id from delegations d
		where d.to_member_id = $2 and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to
		  and d.from_member_id in (`+candidatesSQL+`) limit 1`, stepID, memberID).Scan(&from)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	return true, &from, nil
}

// DecideInput è la decisione su un passo.
type DecideInput struct {
	Decision   string // approved | approved_with_conditions | rejected | deferred
	Comment    string
	Conditions string
	// ConditionItems: le condizioni una per una, con responsabile e scadenza (conditions.go).
	// Senza, ogni riga di Conditions diventa una voce.
	ConditionItems []ConditionInput
	// MeetingID: decisione presa in seduta dall'organo a cui è assegnato il passo. La
	// registra il presidente o il segretario dell'organo a nome del collegio (anche se
	// non votante); il passo ricorda la seduta.
	MeetingID string
}

// meetingAuthority: il passo è assegnato all'organo della seduta e l'attore ne è
// presidente o segretario.
func meetingAuthority(ctx context.Context, tx pgx.Tx, stepID, meetingID, memberID string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from approval_steps st
		join meetings m on m.tenant_id = st.tenant_id and m.id = $2 and m.body_id = st.approver_body_id
		join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
		where st.id = $1 and $3::uuid in (b.chair_id, b.secretary_id))`, stepID, meetingID, memberID).Scan(&ok)
	return ok, err
}

// Yours: il passo tocca a chi guarda. Lo è anche quello che un amministratore decide d'ufficio perché ha chiesto lui
// l'approvazione pur essendo tra chi decide; non lo è il passo di altri, che può decidere ma non gli tocca.
func (v StepView) Yours() bool { return v.CanDecide && (!v.ByAdmin || v.NotYou != "") }

// Decide registra la decisione e, se il passo chiude la richiesta, fa avanzare lo stato.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID string, in DecideInput) error {
	in.Comment, in.Conditions = strings.TrimSpace(in.Comment), strings.TrimSpace(in.Conditions)
	var conds []ConditionInput
	switch in.Decision {
	case "approved":
	case "approved_with_conditions":
		var err error
		if conds, err = conditionsFrom(in.ConditionItems, in.Conditions); err != nil {
			return err
		}
		if len(conds) == 0 {
			return engine.Required("conditions", "indica le condizioni dell'approvazione")
		}
		if in.Conditions == "" {
			in.Conditions = conditionsText(conds)
		}
	case "rejected", "deferred":
		if in.Comment == "" {
			return engine.InvalidCode("validation.reason_required", "comment", "serve una motivazione")
		}
	default:
		return engine.InvalidValue("decision", "decisione non valida")
	}
	var reqID, elementID, reqStatus, stepDecision, policyID, subject, requestedBy, stage, mode string
	var everyone bool
	var ordinal int
	err := tx.QueryRow(ctx, `select st.request_id, coalesce(rq.element_id::text, ''), rq.status, st.decision, st.ordinal, coalesce(rq.policy_id::text, ''), rq.subject,
		coalesce(rq.requested_by::text, ''), rq.stage, coalesce(st.mode, ''), (st.approver_role_key is not null)
		from approval_steps st join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		where st.id = $1 for update of st, rq`, stepID).Scan(&reqID, &elementID, &reqStatus, &stepDecision, &ordinal, &policyID, &subject, &requestedBy, &stage, &mode, &everyone)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if reqStatus != "pending" || stepDecision != "pending" {
		return ErrNotPending
	}
	if elementID == "" && len(conds) > 0 {
		// Senza un elemento le condizioni non si leggerebbero da nessuna parte.
		return engine.InvalidCode("validation.approval.no_conditions", "decision", "questa approvazione non si può condizionare: approva, oppure respingi e scrivi perché")
	}
	var active int
	if err := tx.QueryRow(ctx, `select min(ordinal) from approval_steps where request_id = $1 and decision = 'pending'`, reqID).Scan(&active); err != nil {
		return err
	}
	if ordinal != active {
		return ErrNotYourTurn
	}
	var ok bool
	var onBehalfOf *string
	var why string
	if in.MeetingID != "" {
		ok, err = meetingAuthority(ctx, tx, stepID, in.MeetingID, actor.MemberID)
	} else {
		ok, onBehalfOf, why, err = mayDecideWhy(ctx, tx, stepID, actor.MemberID)
	}
	if err != nil {
		return err
	}
	var denied error
	switch {
	case why == ExcludedContributor:
		denied = fmt.Errorf("%w: la verifica richiede una persona indipendente dal lavoro della fase", engine.ErrForbidden)
	case why == ExcludedRequested:
		denied = ErrSelfApproval
	case why == ExcludedDecided:
		denied = ErrOtherStep
	case !ok:
		denied = engine.ErrForbidden
	case s.separate[subject] && requestedBy != "" && requestedBy == actor.MemberID:
		denied = ErrSelfApproval
	}
	// Decisione d'ufficio: chi amministra l'organizzazione decide il passo attivo anche se non è tra
	// chi lo decide e anche su una richiesta sua; anche in seduta, al posto di chi presiede (il modulo delle
	// sedute registra la decisione d'ufficio sull'organo). Storia e audit lo segnano (by_admin).
	byAdmin := false
	if denied != nil {
		if !AdminDecides(actor) {
			return denied
		}
		if in.Comment == "" {
			in.Comment = engine.ByAdminReasonOf(ctx)
		}
		// La motivazione è obbligatoria e chi avrebbe deciso il passo riceve l'avviso (ufficio.go). Il codice è
		// quello di ogni azione d'ufficio: il client la chiede nel dialogo unico, da qualunque pagina si decida.
		if in.Comment == "" {
			who := ""
			if why == "" { // se l'attore è tra chi decide, «al posto di …» farebbe il suo nome
				if err := tx.QueryRow(ctx, approverLabelSQL, stepID).Scan(&who); err != nil {
					return err
				}
			}
			return engine.ErrByAdminReason(who)
		}
		byAdmin, onBehalfOf = true, nil
		if err := notifyByAdmin(ctx, tx, actor, stepID, reqID, elementID, stage, in.Decision, in.Comment); err != nil {
			return err
		}
	}
	if s.Guard != nil && (in.Decision == "approved" || in.Decision == "approved_with_conditions") {
		if err := s.Guard(ctx, tx, elementID, stage); err != nil {
			return err
		}
	}
	// In un passo «devono firmare tutti» con un ruolo, la firma di un titolare non chiude il passo: si
	// registra e si attendono gli altri titolari (un gruppo titolare firma con uno dei suoi membri). La decisione d'ufficio e quella in seduta chiudono il passo da sole.
	if mode == ModeAll && everyone && !byAdmin && in.MeetingID == "" && (in.Decision == "approved" || in.Decision == "approved_with_conditions") {
		done, err := s.sign(ctx, tx, actor, stepID, reqID, elementID, requestedBy, onBehalfOf, &in, conds)
		if err != nil || !done {
			if err == nil {
				// Ha firmato: il suo avviso non serve più (gli altri titolari restano in attesa).
				err = notify.ResolveApproval(ctx, tx, reqID, actor.MemberID)
			}
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update approval_steps set decision = $2, comment = $3, conditions = $4, decided_by = $5, decided_at = now(), meeting_id = $6
		where id = $1`, stepID, in.Decision, sqlval.Nullable(in.Comment), sqlval.Nullable(in.Conditions), actor.MemberID, sqlval.Nullable(in.MeetingID)); err != nil {
		return err
	}
	if err := writeConditions(ctx, tx, actor, reqID, stepID, requestedBy, conds); err != nil {
		return err
	}
	// L'avviso di firma si chiude da solo: chi ha deciso (e chi decideva al suo posto) non ha più nulla da fare; se la
	// decisione chiude il passo o la richiesta, vale per tutti i destinatari.
	resolveFor := actor.MemberID
	if in.Decision == "rejected" || in.Decision == "deferred" || mode == ModeAny || byAdmin || in.MeetingID != "" {
		resolveFor = ""
	}
	if err := notify.ResolveApproval(ctx, tx, reqID, resolveFor); err != nil {
		return err
	}
	if onBehalfOf != nil && resolveFor != "" {
		if err := notify.ResolveApproval(ctx, tx, reqID, *onBehalfOf); err != nil {
			return err
		}
	}
	payload := map[string]any{"request_id": reqID, "step_id": stepID, "decision": in.Decision}
	if len(conds) > 0 {
		payload["conditions"] = len(conds)
	}
	if onBehalfOf != nil {
		payload["on_behalf_of"] = *onBehalfOf
	}
	if in.MeetingID != "" {
		payload["meeting_id"] = in.MeetingID
	}
	if byAdmin {
		payload["by_admin"] = true
	}
	if elementID != "" {
		added := map[string]any{"decision": in.Decision, "comment": in.Comment, "conditions": in.Conditions}
		if byAdmin {
			added["by_admin"] = true
		}
		if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", "decision", added, nil); err != nil {
			return err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "approval.decision", EntityType: "approval_step", EntityID: stepID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return err
	}

	// Esito della richiesta.
	outcome := ""
	switch in.Decision {
	case "rejected", "deferred":
		outcome = in.Decision
		if _, err := tx.Exec(ctx, `update approval_steps set decision = 'skipped' where request_id = $1 and decision = 'pending'`, reqID); err != nil {
			return err
		}
	default:
		if mode == ModeAny {
			// «ne basta uno»: la prima firma chiude il passo, gli altri approvatori dello stesso passo non servono più.
			if _, err := tx.Exec(ctx, `update approval_steps set decision = 'skipped' where request_id = $1 and ordinal = $2 and id <> $3 and decision = 'pending'`, reqID, ordinal, stepID); err != nil {
				return err
			}
		}
		var pending int
		var withConditions bool
		if err := tx.QueryRow(ctx, `select count(*) filter (where decision = 'pending'), bool_or(decision = 'approved_with_conditions')
			from approval_steps where request_id = $1`, reqID).Scan(&pending, &withConditions); err != nil {
			return err
		}
		if pending > 0 {
			// Se il gruppo di passi corrente è concluso si attiva il successivo, e i suoi
			// assegnatari ricevono la notifica.
			if _, err := tx.Exec(ctx, "select approval_refresh_assignees($1)", reqID); err != nil {
				return err
			}
			if err := climbBlockedSteps(ctx, tx, actor, reqID); err != nil {
				return err
			}
			return notify.ApprovalActive(ctx, tx, actor.MemberID, reqID, active)
		}
		outcome = "approved"
		if withConditions {
			outcome = "approved_with_conditions"
		}
	}
	if _, err := tx.Exec(ctx, `update approval_requests set status = $2, closed_at = now() where id = $1`, reqID, outcome); err != nil {
		return err
	}
	if err := notify.ResolveApproval(ctx, tx, reqID, ""); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "select approval_refresh_assignees($1)", reqID); err != nil {
		return err
	}
	return s.finish(ctx, tx, actor, reqID, elementID, policyID, subject, outcome, in.Comment)
}

// finish applica l'esito di una richiesta già chiusa: la reazione del modulo (budget, trasferimenti…) oppure
// il passaggio di fase previsto dalla politica.
func (s *Service) finish(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, elementID, policyID, subject, outcome, comment string) error {
	// Budget e trasferimenti: l'esito lo applica il modulo, lo stato dell'elemento non cambia.
	if fn, ok := s.closers[subject]; ok {
		return fn(ctx, tx, actor, reqID, outcome, comment)
	}
	var p Policy
	if policyID != "" {
		// Gli esiti della versione con cui la richiesta si è aperta (policies.go).
		raw, err := requestRules(ctx, tx, reqID, policyID)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
	}
	to := map[string]string{"approved": p.Outcomes.Approve, "approved_with_conditions": p.Outcomes.Approve,
		"rejected": p.Outcomes.Reject, "deferred": p.Outcomes.Defer}[outcome]
	if to == "" {
		return nil
	}
	_, err := s.eng.Transition(ctx, tx, actor, elementID, to, comment, engine.TransitionOpts{System: true})
	return err
}

// StepView è un passo di approvazione da mostrare.
type StepView struct {
	Eligible   []string   `json:"eligible"`
	ID         string     `json:"id"`
	Ordinal    int        `json:"ordinal"`
	Approver   string     `json:"approver"` // descrizione: "Ruolo: sponsor", nome del membro o dell'organo
	Decision   string     `json:"decision"`
	Comment    *string    `json:"comment"`
	Conditions *string    `json:"conditions"`
	DecidedBy  *string    `json:"decided_by"`
	DecidedAt  *time.Time `json:"decided_at"`
	CanDecide  bool       `json:"can_decide"`
	// InlineDecision: si può decidere dall'elenco senza aprire il pacchetto. Per un passo di un
	// organo vale l'impostazione dell'organo; negli altri casi è sempre vero.
	InlineDecision bool `json:"inline_decision"`
	// CanReassign e Reassigned…: riassegnazione di un passo fermo (reassign.go, fillReassign).
	CanReassign bool `json:"can_reassign"`
	// CanRecompute: il passo chiede un ruolo e chi lo amministra può ricalcolare chi firma (signer_level.go).
	CanRecompute   bool       `json:"can_recompute"`
	ReassignedFrom *string    `json:"reassigned_from"` // chi decideva prima, come lo si leggeva
	ReassignedBy   *string    `json:"reassigned_by"`   // nome di chi l'ha riassegnato
	ReassignedAt   *time.Time `json:"reassigned_at"`
	ReassignReason *string    `json:"reassign_reason"`
	// OnBehalfOf: nome di chi l'attore sostituisce, se può decidere il passo solo per sostituzione.
	OnBehalfOf *string `json:"on_behalf_of,omitempty"`
	// NotYou: l'attore sarebbe tra chi decide il passo ma non può, e perché: «requested» (ha chiesto
	// l'approvazione) o «decided» (ne ha deciso un altro passo). Decidono gli altri o il loro sostituto;
	// con ByAdmin lo decide lo stesso lui, d'ufficio, perché amministra l'organizzazione.
	NotYou string `json:"not_you,omitempty"`
	// ByAdmin: l'attore può decidere il passo solo d'ufficio, da amministratore dell'organizzazione.
	ByAdmin bool `json:"by_admin,omitempty"`
	// Mode: «all» (devono firmare tutti), «any» (ne basta uno) o vuoto (richiesta aperta prima della scelta:
	// si chiude con una firma). Signed: chi ha già firmato un passo «tutti»; Missing: quante firme mancano;
	// Everyone: il passo si chiude solo quando hanno firmato tutti; YouSigned: l'attore ha già firmato.
	Mode      string   `json:"mode,omitempty"`
	Signed    []string `json:"signed,omitempty"`
	Missing   int      `json:"missing,omitempty"`
	Everyone  bool     `json:"everyone,omitempty"`
	YouSigned bool     `json:"you_signed,omitempty"`
	// ClimbedFrom: il passo è salito da questo livello (element, unit, unit_sub) perché lì nessuno poteva
	// firmare (signer_climb.go); ClimbedFromUnit è il nome dell'unità di quel livello.
	ClimbedFrom     string  `json:"climbed_from,omitempty"`
	ClimbedFromUnit *string `json:"climbed_from_unit,omitempty"`
}

type RequestView struct {
	ID          string     `json:"id"`
	Stage       string     `json:"stage"`
	Status      string     `json:"status"`
	AmountCents *int64     `json:"amount_cents"`
	RequestedAt time.Time  `json:"requested_at"`
	ClosedAt    *time.Time `json:"closed_at"`
	Steps       []StepView `json:"steps"`
	// Subject: «stage_gate», «budget», «budget_transfer»…; RequestedBy: il nome di chi l'ha chiesta.
	Subject     string  `json:"subject"`
	RequestedBy *string `json:"requested_by"`
	// CanWithdraw: chi guarda può ritirare la richiesta (withdraw.go).
	CanWithdraw bool `json:"can_withdraw"`
	// DueAt e Overdue: scadenza della decisione, se l'iter ne prevede una (reminders.go).
	DueAt     *time.Time `json:"due_at"`
	Overdue   bool       `json:"overdue"`
	CanRemind bool       `json:"can_remind"`
	// RemindedAt: l'ultimo sollecito.
	RemindedAt *time.Time `json:"reminded_at"`
}

// ForElement elenca le richieste di approvazione di un elemento, la più recente prima.
func (s *Service) ForElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) ([]RequestView, error) {
	return s.views(ctx, tx, actor, "rq.element_id = $1", elementID, elementID)
}

// ForRequest è la richiesta con i suoi passi, per chi la mostra fuori da un elemento (i trasferimenti tra aree); nil se
// non c'è o se è legata a un elemento.
func (s *Service) ForRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (*RequestView, error) {
	l, err := s.views(ctx, tx, actor, "rq.id = $1 and rq.element_id is null", requestID, "")
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

// views legge le richieste che rispettano la condizione, con chi decide e cosa può fare chi guarda.
func (s *Service) views(ctx context.Context, tx pgx.Tx, actor engine.Actor, where, arg, elementID string) ([]RequestView, error) {
	rows, err := tx.Query(ctx, `select rq.id, rq.stage, rq.status, rq.amount_cents, rq.requested_at, rq.closed_at, rq.subject, coalesce(rq.requested_by::text, ''),
		m.display_name, rq.due_at, rq.reminded_at
		from approval_requests rq left join members m on m.tenant_id = rq.tenant_id and m.id = rq.requested_by
		where `+where+` order by rq.requested_at desc`, arg)
	if err != nil {
		return nil, err
	}
	selfRequested := map[string]bool{} // separazione dei compiti: chi ha chiesto non decide
	subjects, requesters := map[string]string{}, map[string]string{}
	reqs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (RequestView, error) {
		var v RequestView
		var by string
		err := r.Scan(&v.ID, &v.Stage, &v.Status, &v.AmountCents, &v.RequestedAt, &v.ClosedAt, &v.Subject, &by, &v.RequestedBy, &v.DueAt, &v.RemindedAt)
		selfRequested[v.ID] = s.separate[v.Subject] && by != "" && by == actor.MemberID
		subjects[v.ID], requesters[v.ID] = v.Subject, by
		v.Overdue = v.Status == "pending" && v.DueAt != nil && v.DueAt.Before(time.Now())
		return v, err
	})
	if err != nil {
		return nil, err
	}
	for i := range reqs {
		rows, err := tx.Query(ctx, `
			select st.id, st.ordinal,
			       coalesce(m.display_name, b.name, 'Gruppo ' || ag0.name, coalesce(r.name, st.approver_role_key) || coalesce(' · ' || (
			         select string_agg(coalesce(am.display_name, 'gruppo ' || ag.name), ', ' order by coalesce(am.display_name, ag.name))
			         from approval_step_assignees a
			         left join members am on am.tenant_id = a.tenant_id and am.id = a.member_id
			         left join groups ag on ag.tenant_id = a.tenant_id and ag.id = a.group_id
			         where a.tenant_id = st.tenant_id and a.step_id = st.id), '')),
			       st.decision, st.comment, st.conditions, d.display_name, st.decided_at,
			       coalesce(b.inline_decision, true), coalesce(st.approver_level_from, ''), fu.name
			from approval_steps st
			left join org_units fu on fu.tenant_id = st.tenant_id and fu.id = st.approver_level_from_unit_id
			left join members m on m.tenant_id = st.tenant_id and m.id = st.approver_member_id
			left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
			left join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
			left join groups ag0 on ag0.tenant_id = st.tenant_id and ag0.id = st.approver_group_id
			left join members d on d.tenant_id = st.tenant_id and d.id = st.decided_by
			where st.request_id = $1 order by st.ordinal, st.id`, reqs[i].ID)
		if err != nil {
			return nil, err
		}
		steps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (StepView, error) {
			var v StepView
			err := r.Scan(&v.ID, &v.Ordinal, &v.Approver, &v.Decision, &v.Comment, &v.Conditions, &v.DecidedBy, &v.DecidedAt, &v.InlineDecision,
				&v.ClimbedFrom, &v.ClimbedFromUnit)
			return v, err
		})
		if err != nil {
			return nil, err
		}
		if reqs[i].Status == "pending" {
			active := 0
			for _, st := range steps {
				if st.Decision == "pending" && (active == 0 || st.Ordinal < active) {
					active = st.Ordinal
				}
			}
			for j := range steps {
				if steps[j].Decision == "pending" && elementID != "" {
					steps[j].Eligible, err = pendingSigners(ctx, tx, steps[j].ID)
					if err != nil {
						return nil, err
					}
				}
				if steps[j].Decision == "pending" && steps[j].Ordinal == active {
					ok, from, why, err := mayDecideWhy(ctx, tx, steps[j].ID, actor.MemberID)
					if err != nil {
						return nil, err
					}
					steps[j].CanDecide = ok && !selfRequested[reqs[i].ID]
					steps[j].NotYou = why
					if ok && selfRequested[reqs[i].ID] {
						steps[j].NotYou = ExcludedRequested
					}
					if steps[j].CanDecide {
						if steps[j].OnBehalfOf, err = delegatorName(ctx, tx, from); err != nil {
							return nil, err
						}
					} else if AdminDecides(actor) {
						// Decisione d'ufficio (Decide): l'interfaccia lo dice prima di far decidere.
						steps[j].CanDecide, steps[j].ByAdmin = true, true
					}
				}
			}
		}
		if err := fillSignatures(ctx, tx, actor, steps); err != nil {
			return nil, err
		}
		reqs[i].Steps = steps
	}
	// Nessun comando di firma per un perimetro non più valido. Il ritiro
	// resta disponibile a chi ha inviato la richiesta e agli amministratori.
	if elementID != "" && len(reqs) > 0 {
		var stale bool
		if err := tx.QueryRow(ctx, `select exists(select from changes where element_id=$1 and scope_review<>'')`, elementID).Scan(&stale); err != nil {
			return nil, err
		}
		if stale {
			for i := range reqs {
				if reqs[i].Status == "pending" && reqs[i].Stage == "In autorizzazione" {
					for j := range reqs[i].Steps {
						st := &reqs[i].Steps[j]
						st.CanDecide = false
						st.ByAdmin = false
					}
				}
			}
		}
	}
	if err := s.fillWithdraw(ctx, tx, actor, reqs, subjects, requesters, elementID); err != nil {
		return nil, err
	}
	if err := s.fillRemind(ctx, tx, actor, reqs, subjects, requesters, elementID); err != nil {
		return nil, err
	}
	return reqs, s.fillReassign(ctx, tx, actor, reqs)
}

// InboxItem è un passo che attende la decisione dell'attore.
type InboxItem struct {
	StepID      string    `json:"step_id"`
	ElementID   string    `json:"element_id"`
	ElementKey  string    `json:"element_key"`
	Title       string    `json:"title"`
	Stage       string    `json:"stage"`
	AmountCents *int64    `json:"amount_cents"`
	RequestedAt time.Time `json:"requested_at"`
	// InlineDecision: false se ogni organo che aspetta la decisione vuole prima l'apertura del pacchetto; senza un
	// elemento non c'è pacchetto da aprire.
	InlineDecision bool `json:"inline_decision"`
	// ApprovalSubject: «stage_gate», «budget», … o «timesheet». Una settimana di timesheet non ha
	// un elemento (ElementID e ElementKey sono vuoti, Title è il nome della persona): la apre
	// il timesheet della persona (TimesheetMember, TimesheetWeek). Nemmeno un trasferimento tra due aree
	// («budget_transfer», Title «Da → A»): si apre nel budget per area.
	ApprovalSubject string  `json:"approval_subject"`
	TimesheetMember *string `json:"timesheet_member"`
	TimesheetWeek   *string `json:"timesheet_week"`
	// ElementType: chiave del tipo dell'elemento (project, page…): il portale sceglie dove far firmare.
	ElementType string `json:"element_type"`
	// ByAdmin: l'attore è tra chi decide il passo ma ha chiesto lui l'approvazione (o ne ha deciso un altro
	// passo): lo decide d'ufficio, perché amministra l'organizzazione. Agli altri il passo non arriva.
	ByAdmin bool `json:"by_admin,omitempty"`
	// OnBehalfOf: nome di chi l'attore sostituisce, se il passo arriva solo per sostituzione (substitutes.go).
	OnBehalfOf *string `json:"on_behalf_of" db:"-"`
}

// Inbox: passi attivi che l'attore può decidere, direttamente o per delega.
// Gli assegnatari dei passi attivi sono già risolti (approval_step_assignees, migrazione
// 0004), quindi il costo dipende dai passi dell'attore, non da quelli del tenant.
func (s *Service) Inbox(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]InboxItem, error) {
	return s.assignedInbox(ctx, tx, actor, false)
}

// ChangeInbox esclude le decisioni d'ufficio e non perde un change dietro
// centinaia di altre pratiche nella coda generale.
func (s *Service) ChangeInbox(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]InboxItem, error) {
	return s.assignedInbox(ctx, tx, actor, true)
}

func (s *Service) assignedInbox(ctx context.Context, tx pgx.Tx, actor engine.Actor, changesOnly bool) ([]InboxItem, error) {
	rows, err := tx.Query(ctx, `
		with who as (
			select $1::uuid as member_id
			union
			select d.from_member_id from delegations d
			where d.to_member_id = $1 and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to
		),
		mine as (
			select a.step_id from approval_step_assignees a where a.member_id in (select member_id from who)
			union
			select a.step_id from approval_step_assignees a
			where a.group_id in (select member_groups(w.member_id) from who w)
			union
			select a.step_id from approval_step_assignees a
			where a.body_id in (select bm.body_id from governance_body_members bm where bm.voting and bm.member_id in (select member_id from who)
				union select bg.body_id from governance_body_groups bg where bg.voting and bg.group_id in (select member_groups(w.member_id) from who w))
		)
		select st.id, coalesce(e.id::text, ''), coalesce(e.ref, ''), coalesce(e.title, tm.display_name, rq.title), rq.stage, rq.amount_cents, rq.requested_at,
		       rq.element_id is null or coalesce((select b.inline_decision from governance_bodies b where b.tenant_id = st.tenant_id and b.id = st.approver_body_id), true),
		       rq.subject, rq.timesheet_member_id::text, to_char(rq.timesheet_week, 'YYYY-MM-DD'), coalesce(et.key, ''), x.excluded
		from mine
		join approval_steps st on st.id = mine.step_id and st.decision = 'pending'
			and not exists (select 1 from approval_step_signatures sg where sg.step_id = st.id and sg.member_id = $1::uuid)
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
		-- separazione dei passi, salvo che nell'organizzazione ci sia una sola persona attiva; chi amministra
		-- li riceve lo stesso e li decide d'ufficio (ByAdmin)
		cross join lateral (select ((select count(*) from members where status = 'active') > 1 and (rq.requested_by is not distinct from $1::uuid
			or exists (select 1 from approval_steps o where o.tenant_id = st.tenant_id and o.request_id = st.request_id and o.id <> st.id
				and o.decided_by = $1::uuid and o.meeting_id is null and o.decision not in ('pending', 'skipped')))) as excluded) x
		left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
		left join members tm on tm.tenant_id = rq.tenant_id and tm.id = rq.timesheet_member_id
		where (not x.excluded or $2) and ((e.id is not null and conf_can_see(e.confidential_root_id, $1::uuid)) or rq.element_id is null)
		  -- la variazione di un progetto chiuso o annullato non ha più oggetto: torna se il progetto si riapre
		  and not (rq.subject = 'change_request' and e.resolved_at is not null)
          and not (et.key='change' and rq.stage='In autorizzazione'
           and exists(select from changes ch where ch.element_id=e.id and ch.scope_review<>''))
          and (not $3::boolean or et.key='change')
		order by rq.requested_at,st.id
		limit case when $3 then null else 500 end`, actor.MemberID, AdminDecides(actor) && !changesOnly, changesOnly)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[InboxItem])
	if err != nil {
		return nil, err
	}
	if out, err = withoutPrepared(ctx, tx, actor, out); err != nil {
		return nil, err
	}
	if out, err = markOnBehalf(ctx, tx, actor, out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []InboxItem{}
	}
	return out, nil
}

// withoutPrepared toglie dalla casella i passi che l'attore non può decidere perché ha preparato ciò che si
// approva (RegisterPreparers: il budget), come farebbe Decide; a chi amministra restano, d'ufficio.
func withoutPrepared(ctx context.Context, tx pgx.Tx, actor engine.Actor, items []InboxItem) ([]InboxItem, error) {
	out := items[:0]
	for _, it := range items {
		preparersMu.RLock()
		_, special := preparersSQL[it.ApprovalSubject]
		preparersMu.RUnlock()
		if special && !it.ByAdmin {
			why, err := excludedWhy(ctx, tx, it.StepID, actor.MemberID)
			if err != nil {
				return nil, err
			}
			if why != "" {
				if !AdminDecides(actor) {
					continue
				}
				it.ByAdmin = true
			}
		}
		out = append(out, it)
	}
	return out, nil
}
