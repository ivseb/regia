package posture

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/modules/devsecops/vulns"
)

func waiverKey(n int32) string { return fmt.Sprintf("EV-%d", n) }

var severities = []string{"", "low", "medium", "high", "critical"}

// waivers raccoglie i rischi da accettare o rifiutare e quelli accettati che stanno per scadere.
func (b *builder) waivers(ctx context.Context) error {
	today := b.s.Today()
	lost, unprotected, err := b.lostShields(ctx)
	if err != nil {
		return err
	}
	rows, err := b.q.Waivers(ctx, posturesql.WaiversParams{Ids: b.sc.ids, Until: today.AddDate(0, 0, waiverHorizonDays), Also: unprotected})
	if err != nil {
		return err
	}
	pol, err := vulns.LoadVulnPolicy(ctx, b.tx)
	if err != nil {
		return err
	}
	steps, err := b.s.decidable(ctx, b.tx, b.actor)
	if err != nil {
		return err
	}
	b.out.Waivers = []Waiver{}
	for _, r := range rows {
		w := Waiver{ID: r.ID, Key: waiverKey(r.Number), Application: *b.sc.byID[r.ApplicationID], Reason: r.Reason, Compensating: r.Compensating,
			Until: r.Until.Format(time.DateOnly), DaysLeft: days(today, r.Until), AskedDays: days(r.RequestedAt, r.Until), MaxDays: pol.MaxExceptionDays,
			Pending: r.Status == "pending", Plan: r.Kind == vulns.KindPlan, Worst: severities[r.Worst], Exploited: r.Kev, NewlyExploited: r.NewlyExploited, CVEs: r.Cves, Packages: r.Packages,
			RequestedBy: r.RequestedBy, ByYou: b.isYou(r.RequestedByID), RequestedAt: r.RequestedAt, Renewals: int(r.RenewalCount), Renewing: r.Renewing, Waiting: []string{},
			Then: append([]string{}, r.NextSteps...), Ask: b.byKey[askKey{AskWaiver, r.ID}]}
		if !w.Pending {
			w.LostProtection = lost[r.ID]
		}
		if r.MaxDays != nil {
			w.MaxDays = int(*r.MaxDays)
		}
		if r.MaxRenewals != nil {
			n := int(*r.MaxRenewals)
			w.MaxRenewals = &n
		}
		if w.Pending {
			if w.Waiting, err = vulnsql.New(b.tx).ExceptionWaiting(ctx, r.ApprovalRequestID); err != nil {
				return err
			}
			_, w.CanDecide, w.ByAdmin = steps.pick(r.StepIds)
		} else {
			b.renewal(&w, r, pol, today)
		}
		w.CanRevoke = core.CanConfigure(b.actor) || (r.RequestedByID != "" && r.RequestedByID == b.actor.MemberID && vulns.CanAct(b.actor))
		b.out.Waivers = append(b.out.Waivers, w)
	}
	// Prima ciò che aspetta una risposta di chi guarda, poi le altre richieste, poi le scadenze.
	slices.SortStableFunc(b.out.Waivers, func(x, y Waiver) int { return waiverRank(x) - waiverRank(y) })
	return nil
}

// lostShields dice quali rischi accettati contavano su una protezione che non vale più, e quale: sono da ridecidere
// subito, non alla scadenza.
func (b *builder) lostShields(ctx context.Context) (map[string]string, []string, error) {
	rows, err := b.q.LostShields(ctx, b.sc.ids)
	if err != nil {
		return nil, nil, err
	}
	names, ids := make(map[string]string, len(rows)), make([]string, 0, len(rows))
	for _, r := range rows {
		names[r.ID] = r.Protection
		ids = append(ids, r.ID)
	}
	return names, ids, nil
}

func waiverRank(w Waiver) int {
	switch {
	case w.Pending && w.CanDecide:
		return 0
	case w.Pending:
		return 1
	case w.LostProtection != "" || w.NewlyExploited:
		return 2
	}
	return 3
}

// renewal dice se la deroga si può rinnovare adesso, o da quando.
func (b *builder) renewal(w *Waiver, r posturesql.WaiversRow, pol vulns.VulnPolicy, today time.Time) {
	notice := pol.ExceptionNoticeDays
	if r.NoticeDays != nil {
		notice = int(*r.NoticeDays)
	}
	if !vulns.CanAct(b.actor) || w.Renewing || (w.MaxRenewals != nil && w.Renewals >= *w.MaxRenewals) {
		return
	}
	w.CanRenew = vulns.CanRenew(w.DaysLeft, notice, w.Renewals, w.MaxRenewals)
	if from := r.Until.AddDate(0, 0, -notice); !w.CanRenew && from.After(today) {
		w.RenewFrom = from.Format(time.DateOnly)
	}
}

func days(from, to time.Time) int {
	d := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	return int(to.Sub(d).Hours() / 24)
}

// myDecisions sono i passi di approvazione che chi guarda può decidere adesso.
type myDecisions struct {
	byAdmin map[string]bool
	admin   bool
}

func (s *Service) decidable(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*myDecisions, error) {
	m := &myDecisions{byAdmin: map[string]bool{}, admin: approval.AdminDecides(actor)}
	if s.Ap == nil {
		return m, nil
	}
	items, err := s.Ap.Inbox(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.ApprovalSubject == vulns.SubjectVulnException {
			m.byAdmin[it.StepID] = it.ByAdmin
		}
	}
	return m, nil
}

// pick sceglie il passo da decidere fra quelli in attesa di una richiesta. Chi amministra l'organizzazione decide
// anche ciò che non gli tocca, d'ufficio.
func (m *myDecisions) pick(steps []string) (step string, ok, byAdmin bool) {
	for _, id := range steps {
		if admin, mine := m.byAdmin[id]; mine {
			return id, true, admin
		}
	}
	if m.admin && len(steps) > 0 {
		return steps[0], true, true
	}
	return "", false, false
}

// DecideInput è la risposta a chi chiede di accettare un rischio.
type DecideInput struct {
	Accept bool   `json:"accept"`
	Reason string `json:"reason"`
	// Until anticipa la scadenza chiesta; vuoto la lascia com'è. Non la può allungare.
	Until string `json:"until"`
}

// DecideResult dice che cosa è successo alla deroga.
type DecideResult struct {
	// Status è lo stato della deroga dopo la risposta: resta «pending» se devono rispondere anche altri.
	Status  string   `json:"status"`
	Until   string   `json:"until"`
	Waiting []string `json:"waiting"`
}

// DecideWaiver registra la risposta di chi guarda sulla deroga. Chi accetta può anticipare la scadenza.
func (s *Service) DecideWaiver(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in DecideInput) (*DecideResult, error) {
	q := posturesql.New(tx)
	x, err := q.WaiverForDecision(ctx, id)
	if err != nil {
		return nil, notFound(err)
	}
	if err := core.AppReadable(ctx, tx, x.ApplicationID); err != nil {
		return nil, err
	}
	if x.Status != "pending" || s.Ap == nil {
		return nil, engine.InvalidCode("validation.devsecops.exception_closed", "status", "l'eccezione è già conclusa")
	}
	mine, err := s.decidable(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	step, ok, byAdmin := mine.pick(x.StepIds)
	if !ok {
		return nil, engine.ErrForbidden
	}
	comment := in.Reason
	if byAdmin {
		if comment, err = exOfficio(ctx, tx, x.ApprovalRequestID, in.Reason); err != nil {
			return nil, err
		}
	}
	if in.Accept {
		if err := s.shorten(ctx, tx, actor, id, x.Until, in.Until); err != nil {
			return nil, err
		}
	}
	decision := "rejected"
	if in.Accept {
		decision = "approved"
	}
	if err := s.Ap.Decide(ctx, tx, actor, step, approval.DecideInput{Decision: decision, Comment: core.Clip(comment, 2000)}); err != nil {
		return nil, err
	}
	after, err := q.WaiverForDecision(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &DecideResult{Status: after.Status, Until: after.Until.Format(time.DateOnly), Waiting: []string{}}
	if after.Status == "pending" {
		out.Waiting, err = vulnsql.New(tx).ExceptionWaiting(ctx, after.ApprovalRequestID)
	}
	return out, err
}

// exOfficio unisce al motivo della decisione quello di chi la prende al posto di altri. Il primo può essere una
// frase pronta dell'interfaccia: da solo non spiega perché non ha risposto chi doveva.
func exOfficio(ctx context.Context, tx pgx.Tx, requestID, reason string) (string, error) {
	why := engine.ByAdminReasonOf(ctx)
	if why == "" {
		waiting, err := vulnsql.New(tx).ExceptionWaiting(ctx, requestID)
		if err != nil {
			return "", err
		}
		return "", engine.ErrByAdminReason(strings.Join(waiting, ", "))
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		return why, nil
	}
	return why + "\n" + reason, nil
}

// shorten anticipa la scadenza della deroga prima di accettarla.
func (s *Service) shorten(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, asked time.Time, until string) error {
	until = strings.TrimSpace(until)
	if until == "" || until == asked.Format(time.DateOnly) {
		return nil
	}
	d, err := time.Parse(time.DateOnly, until)
	if err != nil {
		return engine.InvalidValue("until", "la data non è valida (AAAA-MM-GG)")
	}
	if !d.After(s.Today()) {
		return engine.InvalidCode("validation.devsecops.exception_until_past", "until", "la scadenza dell'eccezione deve essere futura")
	}
	if d.After(asked) {
		return engine.InvalidCode("validation.devsecops.waiver_only_earlier", "until", "chi decide può solo anticipare la scadenza chiesta")
	}
	if err := posturesql.New(tx).ShortenWaiver(ctx, posturesql.ShortenWaiverParams{ID: id, Until: d}); err != nil {
		return err
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.vuln_exception_shortened", "vuln_exception", id,
		shortenedAudit{From: asked.Format(time.DateOnly), To: until})
}
