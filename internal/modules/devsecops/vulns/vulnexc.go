package vulns

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Eccezioni sulle vulnerabilità (accettazione del rischio). Chi corregge motiva, indica fino
// a quando e, se vuole, il rischio del registro dei rischi a cui si collega; l'approvazione
// passa dal motore delle approvazioni con la politica «@vuln_exception», a soglie sulla
// gravità più alta tra le vulnerabilità coperte (1 bassa … 4 critica). Chi chiede non decide.
// Approvata, l'eccezione ferma l'orologio; alla scadenza (o alla revoca) le vulnerabilità
// tornano da correggere e l'escalation riparte.

const (
	// SubjectVulnException è il tipo di soggetto delle approvazioni delle eccezioni sulle vulnerabilità.
	SubjectVulnException = "vuln_exception"
	// PolicyVulnException è la politica di approvazione delle eccezioni, a soglie sulla gravità.
	PolicyVulnException = "@vuln_exception"
)

// UseApprovals collega le eccezioni al motore delle approvazioni: la reazione all'esito e la
// separazione dei compiti. Senza, le eccezioni non si possono chiedere.
func (s *Service) UseApprovals(ap *approval.Service) {
	if ap == nil {
		return
	}
	s.Ap = ap
	ap.OnClose(SubjectVulnException, s.closeException)
	ap.SeparateRequester(SubjectVulnException)
}

// ExceptionInput è la richiesta di eccezione su una o più vulnerabilità.
type ExceptionInput struct {
	IDs          []string `json:"ids"`
	Reason       string   `json:"reason"`
	Until        string   `json:"until"` // AAAA-MM-GG
	Compensating string   `json:"compensating"`
	Risk         string   `json:"risk"` // chiave di un rischio del registro, facoltativa
	// Kind: «eccezione» (accetta il rischio, default) o «piano_rimedio» (si impegna a tappe, con Until come data obiettivo).
	Kind  string      `json:"kind"`
	Steps []StepInput `json:"steps"`
}

// Tipi di eccezione.
const (
	KindException = "exception"
	KindPlan      = "remediation_plan"
)

// StepInput è una tappa di un piano di rimedio.
type StepInput struct {
	Action string `json:"action"`
	Due    string `json:"due"` // AAAA-MM-GG, non oltre la data obiettivo
	Owner  string `json:"owner"`
}

// StepView è una tappa con il suo stato.
type StepView struct {
	ID       string     `json:"id"`
	Ordinal  int        `json:"ordinal"`
	Action   string     `json:"action"`
	Due      string     `json:"due"`
	DaysLeft int        `json:"days_left"`
	Late     bool       `json:"late"`
	OwnerID  *string    `json:"owner_id"`
	Owner    *string    `json:"owner"`
	Done     bool       `json:"done"`
	DoneBy   *string    `json:"done_by"`
	DoneAt   *time.Time `json:"done_at"`
	Note     string     `json:"note"`
}

// ExceptionView è un'eccezione con le sue vulnerabilità.
type ExceptionView struct {
	ID             string     `json:"id"`
	Key            string     `json:"key"`
	ApplicationID  string     `json:"application_id"`
	ApplicationKey string     `json:"application_key"`
	Application    string     `json:"application"`
	Reason         string     `json:"reason"`
	Compensating   string     `json:"compensating"`
	Until          string     `json:"until"`
	DaysLeft       int        `json:"days_left"`
	Status         string     `json:"status"`
	RiskScore      int        `json:"risk_score"`
	RiskKey        *string    `json:"risk_key"`
	RiskTitle      *string    `json:"risk_title"`
	Findings       int        `json:"findings"`
	Worst          string     `json:"worst"`
	RequestedBy    *string    `json:"requested_by"`
	RequestedAt    time.Time  `json:"requested_at"`
	DecidedAt      *time.Time `json:"decided_at"`
	Waiting        []string   `json:"waiting"`
	CVEs           []string   `json:"cves,omitempty"`
	// Piano di rimedio, classe di deroga e catena dei rinnovi.
	Kind         string     `json:"kind"`
	Steps        []StepView `json:"steps"`
	ClassKey     *string    `json:"class_key"`
	ClassName    *string    `json:"class_name"`
	RenewalCount int        `json:"renewal_count"`
	MaxRenewals  *int       `json:"max_renewals"`
	RenewalOf    *string    `json:"renewal_of"`
	RenewedBy    *string    `json:"renewed_by"`
}

const selectVulnExc = `
	select x.id::text, 'EV-' || x.number, x.application_id::text, e.ref, e.title, x.reason, x.compensating, x.until,
	       x.status, x.risk_score, re.ref, re.title,
	       (select count(*) from vuln_exception_findings l where l.exception_id = x.id),
	       coalesce((select (array_agg(f.severity order by case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end desc))[1]
	                 from vuln_exception_findings l join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id where l.exception_id = x.id), ''),
	       m.display_name, x.requested_at, x.decided_at, x.approval_request_id::text,
	       x.kind, x.renewal_count, wc.key, wc.name, wc.max_renewals,
	       (select 'EV-' || o.number from vuln_exceptions o where o.tenant_id = x.tenant_id and o.id = x.renewal_of),
	       (select 'EV-' || n.number from vuln_exceptions n where n.tenant_id = x.tenant_id and n.renewal_of = x.id order by n.number desc limit 1)
` + exceptionFrom

// exceptionAppVisible è la condizione sull'applicazione (alias e di exceptionFrom) per chi non vede
// le riservate; sta fuori dalle costanti di selezione, che non si toccano.
const exceptionAppVisible = `(e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))`

const exceptionFrom = ` from vuln_exceptions x
	left join waiver_classes wc on wc.tenant_id = x.tenant_id and wc.id = x.waiver_class_id
	join elements e on e.tenant_id = x.tenant_id and e.id = x.application_id
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	left join elements re on re.tenant_id = x.tenant_id and re.id = x.risk_element_id
	left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
	left join members m on m.tenant_id = x.tenant_id and m.id = x.requested_by`

// scanExceptions resta con SQL testuale: il filtro, l'ordine, la finestra di pagina e il perimetro dei team (deadlines.TeamExceptionSQL)
// si compongono a runtime e lo stesso frammento serve anche al conteggio della pagina.
func (s *Service) scanExceptions(ctx context.Context, tx pgx.Tx, where, order string, args ...any) ([]ExceptionView, error) {
	rows, err := tx.Query(ctx, selectVulnExc+" "+where+" "+order, args...)
	if err != nil {
		return nil, err
	}
	today := s.Today()
	type row struct {
		v   ExceptionView
		req *string
	}
	var list []row
	for rows.Next() {
		var r row
		var until time.Time
		if err := rows.Scan(&r.v.ID, &r.v.Key, &r.v.ApplicationID, &r.v.ApplicationKey, &r.v.Application, &r.v.Reason, &r.v.Compensating, &until,
			&r.v.Status, &r.v.RiskScore, &r.v.RiskKey, &r.v.RiskTitle, &r.v.Findings, &r.v.Worst, &r.v.RequestedBy, &r.v.RequestedAt, &r.v.DecidedAt, &r.req,
			&r.v.Kind, &r.v.RenewalCount, &r.v.ClassKey, &r.v.ClassName, &r.v.MaxRenewals, &r.v.RenewalOf, &r.v.RenewedBy); err != nil {
			rows.Close()
			return nil, err
		}
		r.v.Until = until.Format(time.DateOnly)
		r.v.DaysLeft = int(until.Sub(today).Hours() / 24)
		r.v.Waiting = []string{}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]ExceptionView, 0, len(list))
	for _, r := range list {
		if r.v.Status == "pending" && r.req != nil {
			w, err := waitingFor(ctx, tx, *r.req)
			if err != nil {
				return nil, err
			}
			r.v.Waiting = w
		}
		r.v.Steps = []StepView{}
		if r.v.Kind == KindPlan {
			if r.v.Steps, err = s.stepsOf(ctx, tx, r.v.ID); err != nil {
				return nil, err
			}
		}
		out = append(out, r.v)
	}
	return out, nil
}

// waitingFor: chi deve ancora decidere il passo attivo di una richiesta.
func waitingFor(ctx context.Context, tx pgx.Tx, requestID string) ([]string, error) {
	return vulnsql.New(tx).ExceptionWaiting(ctx, requestID)
}

// Today è la data di oggi alla mezzanotte UTC, per confrontare le scadenze delle deroghe.
func (s *Service) Today() time.Time {
	n := s.NowUTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// ListExceptions elenca le eccezioni (le più recenti prima); status vuoto = tutte.
func (s *Service) ListExceptions(ctx context.Context, tx pgx.Tx, actor engine.Actor, status string, page *core.HistoryPage) ([]ExceptionView, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	// Le eccezioni di un'applicazione riservata nascosta a chi legge non esistono.
	where, args := "where "+exceptionAppVisible, []any{}
	if status != "" {
		where, args = where+" and x.status = $1", []any{status}
	}
	if err := page.Count(ctx, tx, exceptionFrom+" "+where, args...); err != nil {
		return nil, err
	}
	out, err := s.scanExceptions(ctx, tx, where, "order by x.number desc,x.id"+page.Window(" limit 300"), args...)
	if out == nil {
		out = []ExceptionView{}
	}
	return out, err
}

// ListTeamExceptions elenca eccezioni e piani di rimedio dei team di cui il membro è referente: è ciò che apre
// chi non legge le vulnerabilità ma risponde di un team (stesso perimetro della coda delle scadenze). Chi non è
// referente di nessun team non ha un elenco da aprire.
func (s *Service) ListTeamExceptions(ctx context.Context, tx pgx.Tx, memberID, status string, page *core.HistoryPage) ([]ExceptionView, error) {
	out := []ExceptionView{}
	var leads bool
	if memberID != "" {
		var err error
		if leads, err = vulnsql.New(tx).ManagesTeam(ctx, memberID); err != nil {
			return nil, err
		}
	}
	if !leads {
		return nil, engine.ErrForbidden
	}
	where, args := "where "+deadlines.TeamExceptionSQL("x", "$1::uuid"), []any{memberID}
	if status != "" {
		where, args = where+" and x.status = $2", append(args, status)
	}
	// Solo le applicazioni che può vedere: la riservatezza vale comunque.
	where += " and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))"
	if err := page.Count(ctx, tx, exceptionFrom+" "+where, args...); err != nil {
		return nil, err
	}
	list, err := s.scanExceptions(ctx, tx, where, "order by x.number desc,x.id"+page.Window(" limit 300"), args...)
	if list != nil {
		out = list
	}
	return out, err
}

func asReader(memberID string) engine.Actor {
	if memberID == "" {
		memberID = "00000000-0000-0000-0000-000000000000"
	}
	return engine.Actor{MemberID: memberID, Permissions: []string{rbac.ElementRead}}
}

// RevokeException ritira un'eccezione in attesa o in vigore: le vulnerabilità tornano da correggere.
func (s *Service) RevokeException(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, comment string) (*ExceptionView, error) {
	exc, err := vulnsql.New(tx).ExceptionRequester(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if !core.CanConfigure(actor) && !(exc.RequestedBy != nil && *exc.RequestedBy == actor.MemberID && CanAct(actor)) {
		return nil, engine.ErrForbidden
	}
	if exc.Status != "pending" && exc.Status != "approved" {
		return nil, engine.InvalidCode("validation.devsecops.exception_closed", "status", "l'eccezione è già conclusa")
	}
	comment = core.Clip(comment, 1000)
	if comment == "" {
		return nil, engine.Required("comment", "spiega perché la revochi")
	}
	if err := s.endException(ctx, tx, actor, id, "revoked", comment); err != nil {
		return nil, err
	}
	if err := s.notifyRevoked(ctx, tx, actor, id, exc.Status == "approved"); err != nil {
		return nil, err
	}
	v, err := s.exceptionsByID(ctx, tx, []string{id})
	if err != nil || len(v) == 0 {
		return nil, err
	}
	return &v[0], nil
}

// notifyRevoked avvisa chi aveva chiesto l'eccezione; se era già in vigore anche chi risponde dell'applicazione,
// perché le vulnerabilità tornano da correggere.
func (s *Service) notifyRevoked(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, inForce bool) error {
	exc, err := vulnsql.New(tx).LapsedExceptionDetail(ctx, id)
	if err != nil {
		return err
	}
	members := []string{}
	if exc.RequestedBy != nil {
		members = append(members, *exc.RequestedBy)
	}
	if inForce {
		contacts, err := ApplicationContacts(ctx, tx, exc.ApplicationID)
		if err != nil {
			return err
		}
		members = append(members, contacts...)
	}
	return s.NotifyVuln(ctx, tx, exc.ApplicationID, actor.MemberID, members, nil,
		vulnExceptionNotice{Event: "vuln_exception_revoked", Exception: fmt.Sprintf("EV-%d", exc.Number)})
}

// endException chiude un'eccezione (scaduta o revocata): annulla l'approvazione ancora in
// corso, rimette le vulnerabilità da correggere e ne riallinea la presenza nei report.
func (s *Service) endException(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, status, note string) error {
	q := vulnsql.New(tx)
	closedAt := s.NowUTC()
	reqID, err := q.EndException(ctx, vulnsql.EndExceptionParams{ID: id, Status: status, ClosedAt: &closedAt})
	if err != nil {
		return err
	}
	if reqID != nil {
		cancelled, err := q.CancelExceptionApproval(ctx, vulnsql.CancelExceptionApprovalParams{ID: *reqID, ClosedAt: &closedAt})
		if err != nil {
			return err
		}
		if cancelled > 0 {
			if err := q.SkipPendingApprovalSteps(ctx, *reqID); err != nil {
				return err
			}
			if err := q.RefreshApprovalAssignees(ctx, *reqID); err != nil {
				return err
			}
		}
	}
	kind := "exception_" + status
	svcs, err := q.ReleaseExceptionFindings(ctx, vulnsql.ReleaseExceptionFindingsParams{ExceptionID: id, At: s.NowUTC(),
		ActorID: sqlval.OptionalString(actor.MemberID), Kind: kind, Note: note})
	if err != nil {
		return err
	}
	for _, sv := range svcs {
		if err := s.RefreshFindings(ctx, tx, sv); err != nil {
			return err
		}
	}
	return vulnAudit(ctx, tx, actor, "devsecops.vuln_"+kind, "vuln_exception", id, struct {
		Findings string `json:"findings"`
	}{"all"})
}

// closeException applica l'esito dell'approvazione.
func (s *Service) closeException(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	q := vulnsql.New(tx)
	exc, err := q.ExceptionByApproval(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	id, appID, number, until, renewalOf := exc.ID, exc.ApplicationID, exc.Number, exc.Until, exc.RenewalOf
	key := fmt.Sprintf("EV-%d", number)
	members := []string{}
	if exc.RequestedBy != nil {
		members = append(members, *exc.RequestedBy)
	}
	now := s.NowUTC()
	switch outcome {
	case "approved", "approved_with_conditions":
		if err := q.ApproveException(ctx, vulnsql.ApproveExceptionParams{ID: id, DecidedAt: &now}); err != nil {
			return err
		}
		if renewalOf != nil {
			// Il rinnovo prende le vulnerabilità della precedente (anche quelle che la scadenza aveva liberato), che passa a «rinnovata».
			if err := q.MoveFindingsToRenewal(ctx, vulnsql.MoveFindingsToRenewalParams{ID: id, RenewalOf: *renewalOf}); err != nil {
				return err
			}
			if err := q.MarkExceptionRenewed(ctx, vulnsql.MarkExceptionRenewedParams{ID: *renewalOf, ClosedAt: &now}); err != nil {
				return err
			}
		}
		if err := q.AcceptExceptionFindings(ctx, vulnsql.AcceptExceptionFindingsParams{ExceptionID: id, At: now,
			ActorID: sqlval.OptionalString(actor.MemberID), Note: key + " fino al " + until.Format(time.DateOnly)}); err != nil {
			return err
		}
		if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_exception_approved", "vuln_exception", id, vulnExceptionDecisionAudit{Number: number}); err != nil {
			return err
		}
		return s.NotifyVuln(ctx, tx, appID, actor.MemberID, members, nil, vulnExceptionNotice{Event: "vuln_exception_approved", Exception: key, Until: until.Format("02/01/2006")})
	default:
		if err := q.RejectException(ctx, vulnsql.RejectExceptionParams{ID: id, DecidedAt: &now}); err != nil {
			return err
		}
		if err := q.RejectExceptionFindings(ctx, vulnsql.RejectExceptionFindingsParams{ExceptionID: id, At: now,
			ActorID: sqlval.OptionalString(actor.MemberID), Note: core.Clip(key+": "+comment, 500)}); err != nil {
			return err
		}
		if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_exception_rejected", "vuln_exception", id, vulnExceptionDecisionAudit{Number: number, Outcome: &outcome}); err != nil {
			return err
		}
		return s.NotifyVuln(ctx, tx, appID, actor.MemberID, members, nil, vulnExceptionNotice{Event: "vuln_exception_rejected", Exception: key})
	}
}

// NotifyVuln manda una notifica sull'applicazione ai membri e ai gruppi indicati.
func (s *Service) NotifyVuln(ctx context.Context, tx pgx.Tx, appID, actorID string, members, groups []string, payload any) error {
	if len(members) == 0 && len(groups) == 0 {
		return nil
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindVulnerability, ElementID: appID, ActorID: actorID, Members: members, Groups: groups}, payload)
	return err
}

// ExpireExceptions chiude le eccezioni scadute e avvisa di quelle che stanno per scadere.
// Restituisce quante ne ha chiuse e quanti avvisi ha mandato.
func (s *Service) ExpireExceptions(ctx context.Context, tx pgx.Tx, pol VulnPolicy) (expired, notices int, err error) {
	today := s.Today()
	q := vulnsql.New(tx)
	ids, err := q.LapsedExceptionIDs(ctx, today)
	if err != nil {
		return 0, 0, err
	}
	for _, id := range ids {
		exc, err := q.LapsedExceptionDetail(ctx, id)
		if err != nil {
			return expired, notices, err
		}
		appID, until := exc.ApplicationID, exc.Until
		key := fmt.Sprintf("EV-%d", exc.Number)
		if err := s.endException(ctx, tx, engine.Actor{}, id, "expired", "L'eccezione è scaduta il "+until.Format("02/01/2006")); err != nil {
			return expired, notices, err
		}
		members := []string{}
		if exc.RequestedBy != nil {
			members = append(members, *exc.RequestedBy)
		}
		contacts, err := ApplicationContacts(ctx, tx, appID)
		if err != nil {
			return expired, notices, err
		}
		if err := s.NotifyVuln(ctx, tx, appID, "", append(members, contacts...), nil, vulnExceptionNotice{Event: "vuln_exception_expired", Exception: key}); err != nil {
			return expired, notices, err
		}
		expired++
	}
	if pol.ExceptionNoticeDays > 0 {
		dues, err := q.ExpiringExceptions(ctx, vulnsql.ExpiringExceptionsParams{Today: today, Days: int32(pol.ExceptionNoticeDays)})
		if err != nil {
			return expired, notices, err
		}
		for _, d := range dues {
			sentAt := s.NowUTC()
			if err := q.MarkExceptionNoticeSent(ctx, vulnsql.MarkExceptionNoticeSentParams{ID: d.ID, NoticeSentAt: &sentAt}); err != nil {
				return expired, notices, err
			}
			members := []string{}
			if d.RequestedBy != nil {
				members = append(members, *d.RequestedBy)
			}
			contacts, err := ApplicationContacts(ctx, tx, d.ApplicationID)
			if err != nil {
				return expired, notices, err
			}
			if err := s.NotifyVuln(ctx, tx, d.ApplicationID, "", append(members, contacts...), nil, vulnExceptionNotice{Event: "vuln_exception_expiring",
				Exception: fmt.Sprintf("EV-%d", d.Number), Until: d.Until.Format("02/01/2006")}); err != nil {
				return expired, notices, err
			}
			notices++
		}
	}
	return expired, notices, nil
}

// ApplicationContacts sono le persone da avvisare per un'applicazione: il referente del team o, se il team non ne ha
// uno, i suoi componenti, così un avviso non resta senza destinatari.
func ApplicationContacts(ctx context.Context, tx pgx.Tx, appID string) ([]string, error) {
	return vulnsql.New(tx).ApplicationContacts(ctx, appID)
}

// teamLeads è il solo referente: serve a decidere chi può agire, non chi avvisare.
func teamLeads(ctx context.Context, tx pgx.Tx, appID string) ([]string, error) {
	return vulnsql.New(tx).ApplicationTeamManagers(ctx, appID)
}
