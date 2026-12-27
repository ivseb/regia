package approval

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
)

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
	ExcludedOpened      = "opened"      // ha aperto la richiesta che si approva
	ExcludedDecided     = "decided"     // ha deciso un altro passo
)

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

// excludedBase: chi non può decidere il passo $1, con il motivo. Chi ha chiesto l'approvazione e chi ha aperto la
// richiesta li dà approval_requesters_barred (migrazione 0630), la stessa regola della casella e delle richieste ferme.
const excludedBase = `
	select b.member_id, b.why from approval_steps st
	cross join lateral approval_requesters_barred(st.request_id) b
	where st.id = $1
 union all
 select coalesce(sg.signed_by,sg.member_id), 'decided' from approval_steps st
 join approval_steps o on o.tenant_id=st.tenant_id and o.request_id=st.request_id and o.id<>st.id
 join approval_step_signatures sg on sg.tenant_id=o.tenant_id and sg.step_id=o.id
 where st.id=$1 and o.meeting_id is null and o.decision<>'skipped'
	union all
	select o.decided_by, 'decided' from approval_steps st
	join approval_steps o on o.tenant_id = st.tenant_id and o.request_id = st.request_id and o.id <> st.id
	where st.id = $1 and o.decided_by is not null and o.meeting_id is null and o.decision not in ('pending', 'skipped')`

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
	where st.id = $1 and p.member_id is not null
	  and not (p.member_id is not distinct from approval_request_opener(rq.id) and request_opener_may_sign())`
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
	attivi, err := approvalsql.New(tx).CountActiveMembers(ctx)
	if err != nil {
		return "", err
	}
	if attivi <= 1 {
		return "", nil
	}
	var why string
	// SQL testuale: il testo si compone a runtime con le query dei preparatori registrati dai moduli (RegisterPreparers).
	err = tx.QueryRow(ctx, `select x.why from (`+excludedQuery()+`) x(member_id, why) where x.member_id = $2
		order by x.why = 'decided' desc limit 1`, stepID, memberID).Scan(&why)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return why, err
}
