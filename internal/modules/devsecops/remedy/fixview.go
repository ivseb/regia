package remedy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// fixItemFromRow porta una riga delle correzioni nell'elemento dell'elenco, con le firme che servono.
func fixItemFromRow(r remedysql.FixByRefRow, pol metrics.FixPolicy) vulns.FixItem {
	f := vulns.FixItem{ID: r.ID, Number: int(r.Number), Code: fmt.Sprintf("FX-%d", r.Number), ServiceID: r.ServiceID, Service: r.ServiceName,
		AppID: r.ApplicationElementID, AppKey: r.ApplicationRef, App: r.ApplicationTitle, Criticality: r.Criticality, Ref: r.Ref, BaseVersion: r.BaseVersion,
		Version: r.Version, Status: r.Status, Engine: r.Engine, URL: r.Url, Strategy: r.Strategy, Verdict: r.Verdict, Recheck: r.Recheck, Fixed: r.Fixed,
		FirstAt: r.FirstAt, UpdatedAt: r.UpdatedAt, ReleasedAt: r.ReleasedAt, WithdrawnAt: r.WithdrawnAt, ApprovedLevel: r.ApprovedLevel, AskedAt: r.ApprovalAskedAt,
		Approvals: int(r.Approvals)}
	if f.Fixed == nil {
		f.Fixed = []string{}
	}
	f.Needed = neededApprovals(f.Verdict, pol)
	f.SignBy = "security"
	if f.Verdict == "yellow" && pol.Approvers == "security_or_lead" {
		f.SignBy = "security_or_lead"
	}
	active := f.Status != "failed" && f.Status != "abandoned" && f.Status != "withdrawn"
	switch {
	case r.Rejected:
		f.Approval = "rejected"
	case active && metrics.LevelRank[f.Verdict] > metrics.LevelRank[f.ApprovedLevel]:
		f.Approval = "pending"
	default:
		f.Approval = "none"
	}
	return f
}

func neededApprovals(verdict string, pol metrics.FixPolicy) int {
	switch verdict {
	case "red":
		if pol.RedTwoPeople {
			return 2
		}
		return 1
	case "yellow":
		return 1
	}
	return 0
}

// FixFilter filtra l'elenco. Status: open (in corso, il predefinito), pending (aspettano una
// firma), withdrawn, all.
type FixFilter struct {
	Status      string
	Verdict     string
	Application string
	Service     string
	Q           string
	Limit       int
	Offset      int
}

// FixList è una pagina dell'elenco.
type FixList struct {
	Items []vulns.FixItem `json:"items"`
	Total int             `json:"total"`
}

// ListFixes elenca le correzioni, prima quelle che aspettano una firma.
func (s *Service) ListFixes(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl FixFilter) (*FixList, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	pol, _, err := metrics.LoadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	mode, status := "status", fl.Status
	switch fl.Status {
	case "", "open":
		mode = "open"
	case "pending", "all":
		mode = fl.Status
	}
	q := strings.TrimSpace(fl.Q)
	like := ""
	if q != "" {
		like = "%" + strings.ToLower(q) + "%"
	}
	limit := int64(fl.Limit)
	if fl.Limit < 1 || fl.Limit > 200 {
		limit = 50
	}
	rq := remedysql.New(tx)
	total, err := rq.CountFixes(ctx, remedysql.CountFixesParams{StatusMode: mode, Status: status, Verdict: fl.Verdict, Application: fl.Application, Service: fl.Service, QLike: like, QExact: q})
	if err != nil {
		return nil, err
	}
	rows, err := rq.ListFixes(ctx, remedysql.ListFixesParams{StatusMode: mode, Status: status, Verdict: fl.Verdict, Application: fl.Application, Service: fl.Service,
		QLike: like, QExact: q, RowLimit: limit, RowOffset: int64(max(fl.Offset, 0))})
	if err != nil {
		return nil, err
	}
	out := &FixList{Items: make([]vulns.FixItem, 0, len(rows)), Total: int(total)}
	for _, r := range rows {
		out.Items = append(out.Items, fixItemFromRow(remedysql.FixByRefRow(r), pol))
	}
	return out, nil
}

// FixChangeView è una libreria mossa.
type FixChangeView struct {
	Package  string `json:"package"`
	From     string `json:"from"`
	To       string `json:"to"`
	Strategy string `json:"strategy"`
	Parent   string `json:"parent"`
	Layer    string `json:"layer"`
}

// FixDecision è una firma.
type FixDecision struct {
	Member   *string   `json:"member"`
	Decision string    `json:"decision"`
	Level    string    `json:"level"`
	Note     string    `json:"note"`
	At       time.Time `json:"at"`
}

// FixStep è un passo della linea del tempo.
type FixStep struct {
	At   *time.Time `json:"at"`
	Kind string     `json:"kind"` // proposed, approval_asked, approved, rejected, merged, released, withdrawn, clean, waiting
	Text string     `json:"text"`
	Done bool       `json:"done"`
}

// FixDetail è una correzione con il resoconto, i motivi del verdetto e la linea del tempo.
type FixDetail struct {
	vulns.FixItem
	Branch       string              `json:"branch"`
	Summary      string              `json:"summary"`
	Changes      []FixChangeView     `json:"changes"`
	Checks       json.RawMessage     `json:"checks"`
	TestsBefore  *int                `json:"tests_before"`
	TestsAfter   *int                `json:"tests_after"`
	CovBefore    *float64            `json:"coverage_before"`
	CovAfter     *float64            `json:"coverage_after"`
	CodeFiles    *int                `json:"code_files"`
	CodeLines    *int                `json:"code_lines"`
	Remaining    []string            `json:"remaining"`
	Overrides    []string            `json:"overrides"`
	Reasons      []metrics.FixReason `json:"reasons"`
	Decisions    []FixDecision       `json:"decisions"`
	Findings     []vulns.VulnItem    `json:"findings"`
	Timeline     []FixStep           `json:"timeline"`
	WithdrawBy   *string             `json:"withdrawn_by"`
	WithdrawNote string              `json:"withdraw_note"`
	CanDecide    bool                `json:"can_decide"`
	// ByAdmin: chi guarda firma solo d'ufficio, da amministratore (ha già firmato e serve un'altra persona,
	// oppure non è tra chi firma): la firma chiede la motivazione e vale per le firme che mancano.
	ByAdmin     bool `json:"by_admin,omitempty"`
	CanWithdraw bool `json:"can_withdraw"`
	// Clean: la produzione non ha più le CVE dichiarate corrette (vero solo dopo il rilascio).
	Clean bool `json:"clean"`
}

// FixDetail legge una correzione (id o FX-n).
func (s *Service) FixDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*FixDetail, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	pol, _, err := metrics.LoadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	ref = strings.TrimSpace(ref)
	row, err := remedysql.New(tx).FixByRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	f := fixItemFromRow(row, pol)
	d := &FixDetail{FixItem: f, Changes: []FixChangeView{}, Decisions: []FixDecision{}, Findings: []vulns.VulnItem{}, Timeline: []FixStep{}, Reasons: []metrics.FixReason{}}
	if err := loadFixDetailRows(ctx, tx, d); err != nil {
		return nil, err
	}
	now := s.NowUTC()
	// Testuale: colonne e join delle vulnerabilità sono i frammenti vulnCols e vulnFrom, condivisi con la vista delle vulnerabilità.
	vrows, err := tx.Query(ctx, "select "+vulns.VulnCols+vulns.VulnFrom+" where f.id in (select finding_id from fix_attempt_findings where attempt_id = $1) order by f.cve limit 200", f.ID)
	if err != nil {
		return nil, err
	}
	for vrows.Next() {
		v, err := vulns.ScanVuln(vrows, now)
		if err != nil {
			vrows.Close()
			return nil, err
		}
		d.Findings = append(d.Findings, v)
	}
	vrows.Close()
	if err := vrows.Err(); err != nil {
		return nil, err
	}
	if d.Findings, err = vulns.VisibleVulns(ctx, tx, d.Findings); err != nil {
		return nil, err
	}
	// Pulita: rilasciata, e nessuna delle vulnerabilità dichiarate è ancora da correggere.
	d.Clean = f.ReleasedAt != nil && len(d.Findings) > 0
	for _, v := range d.Findings {
		if slices.Contains([]string{"open", "taken", "in_progress", "exception"}, v.Stage) {
			d.Clean = false
		}
	}
	d.Timeline = fixTimeline(d)
	if d.CanDecide, d.ByAdmin, err = s.mayDecideFixAdmin(ctx, tx, actor, f, pol); err != nil {
		return nil, err
	}
	d.CanWithdraw = vulns.CanAct(actor) && f.Status != "withdrawn" && f.Status != "abandoned" && f.Status != "failed"
	return d, nil
}

func fixTimeline(d *FixDetail) []FixStep {
	t := func(x time.Time) *time.Time { return &x }
	steps := []FixStep{{At: t(d.FirstAt), Kind: "proposed", Text: fmt.Sprintf("Correzione preparata (%s), verdetto %s", d.Engine, metrics.VerdictName[d.Verdict]), Done: true}}
	if d.AskedAt != nil {
		steps = append(steps, FixStep{At: d.AskedAt, Kind: "approval_asked", Text: "Chiesta la firma", Done: true})
	}
	for _, dec := range d.Decisions {
		who := ""
		if dec.Member != nil {
			who = *dec.Member
		}
		k := "approved"
		text := "Firmata da " + who
		if dec.Decision == "rejected" {
			k, text = "rejected", "Respinta da "+who
		}
		steps = append(steps, FixStep{At: t(dec.At), Kind: k, Text: text, Done: true})
	}
	switch {
	case d.Approval == "pending":
		who := "chi fa sicurezza"
		if d.SignBy == "security_or_lead" {
			who += " o del responsabile dell'applicazione"
		}
		steps = append(steps, FixStep{Kind: "waiting", Text: fmt.Sprintf("Aspetta la firma di %s (%d di %d)", who, d.Approvals, d.Needed)})
	}
	if d.Status == "withdrawn" {
		steps = append(steps, FixStep{At: d.WithdrawnAt, Kind: "withdrawn", Text: "Ritirata: " + d.WithdrawNote, Done: true})
		return steps
	}
	if d.Status == "failed" || d.Status == "abandoned" {
		steps = append(steps, FixStep{At: t(d.UpdatedAt), Kind: d.Status, Text: "Correzione " + metrics.FixStatusName[d.Status], Done: true})
		return steps
	}
	if d.ReleasedAt != nil {
		steps = append(steps, FixStep{At: d.ReleasedAt, Kind: "released", Text: "Rilasciata in produzione", Done: true})
	} else {
		steps = append(steps, FixStep{Kind: "released", Text: "Rilascio in produzione"})
	}
	steps = append(steps, FixStep{Kind: "clean", Text: "Verifica: la produzione non ha più le CVE corrette", Done: d.Clean})
	return steps
}

// mayDecideFix: la firma serve, l'attore non ha già firmato a questo livello, e può firmare:
// il rosso chi fa sicurezza; il giallo anche il referente del team owner se la politica lo dice.
func (s *Service) mayDecideFix(ctx context.Context, tx pgx.Tx, actor engine.Actor, f vulns.FixItem, pol metrics.FixPolicy) (bool, error) {
	if f.Approval != "pending" || actor.MemberID == "" {
		return false, nil
	}
	already, err := remedysql.New(tx).HasSigned(ctx, remedysql.HasSignedParams{AttemptID: f.ID, MemberID: actor.MemberID, Level: f.Verdict, AskedAt: f.AskedAt})
	if err != nil {
		return false, err
	}
	if already {
		return false, nil
	}
	if vulns.CanSecure(actor) {
		return true, nil
	}
	if f.Verdict != "yellow" || pol.Approvers != "security_or_lead" || f.AppID == nil {
		return false, nil
	}
	led, err := vulns.LedApps(ctx, tx, actor)
	return slices.Contains(led, *f.AppID), err
}

// mayDecideFixAdmin è mayDecideFix con la regola dell'amministratore (engine/by_admin.go): chi amministra
// l'organizzazione firma d'ufficio una correzione che aspetta una firma, anche la seconda dopo la sua.
func (s *Service) mayDecideFixAdmin(ctx context.Context, tx pgx.Tx, actor engine.Actor, f vulns.FixItem, pol metrics.FixPolicy) (ok, byAdmin bool, err error) {
	if ok, err = s.mayDecideFix(ctx, tx, actor, f, pol); err != nil || ok {
		return ok, false, err
	}
	if f.Approval == "pending" && engine.ActsAsAdmin(actor) {
		return true, true, nil
	}
	return false, false, nil
}

// DecideFix firma o respinge una correzione gialla o rossa.
func (s *Service) DecideFix(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, decision, note string) (*FixDetail, error) {
	if !vulns.CanAct(actor) {
		return nil, engine.ErrForbidden
	}
	if decision != "approved" && decision != "rejected" {
		return nil, engine.InvalidValue("decision", "firma o respingi")
	}
	note = core.Clip(note, 2000)
	if decision == "rejected" && note == "" {
		return nil, engine.Required("note", "spiega perché la respingi: lo leggerà chi la rifà")
	}
	d, err := s.FixDetail(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	q := remedysql.New(tx)
	if err := q.LockFix(ctx, d.ID); err != nil {
		return nil, err
	}
	if d.Approval != "pending" {
		return nil, engine.InvalidCode("validation.devsecops.fix_not_pending", "decision", "questa correzione non aspetta una firma")
	}
	if !d.CanDecide {
		return nil, fixDecisionDenied(ctx, q, actor, d)
	}
	// Firma d'ufficio: con la motivazione, e chiude le firme che mancano (la seconda persona è chi amministra).
	complete := false
	if d.ByAdmin {
		if err := recordFixAdminDecision(ctx, tx, actor, d, decision, note); err != nil {
			return nil, err
		}
		complete = true
	}
	now := s.NowUTC()
	if err := q.InsertFixDecision(ctx, remedysql.InsertFixDecisionParams{AttemptID: d.ID, MemberID: &actor.MemberID, Decision: decision, Level: d.Verdict, Note: note, At: now}); err != nil {
		return nil, err
	}
	pol, _, err := metrics.LoadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	eventNote, err := applyFixDecision(ctx, q, d, decision, note, now, complete, pol)
	if err != nil {
		return nil, err
	}
	if eventNote != "" {
		if err := q.InsertFixEvents(ctx, remedysql.InsertFixEventsParams{AttemptID: d.ID, At: now, ActorID: sqlval.OptionalString(actor.MemberID), Kind: "fix_decision", Note: eventNote}); err != nil {
			return nil, err
		}
	}
	if err := remedyAudit(ctx, tx, actor, "devsecops.fix_decision", "fix_attempt", d.ID, FixDecisionAudit{Number: d.Number, Decision: decision,
		Level: d.Verdict, Note: note, ByAdmin: d.ByAdmin}); err != nil {
		return nil, err
	}
	return s.FixDetail(ctx, tx, actor, d.ID)
}

// fixDecisionDenied costruisce l'errore di chi non può firmare, con il motivo che gli serve.
func fixDecisionDenied(ctx context.Context, q *remedysql.Queries, actor engine.Actor, d *FixDetail) error {
	code, msg := "validation.devsecops.fix_cannot_decide", "non puoi firmare questa correzione"
	if d.Verdict == "red" {
		code, msg = "validation.devsecops.fix_red_security", "una correzione rossa la firma chi fa sicurezza"
	}
	if already, _ := q.HasSigned(ctx, remedysql.HasSignedParams{AttemptID: d.ID, MemberID: actor.MemberID, Level: d.Verdict, AskedAt: d.AskedAt}); already {
		code, msg = "validation.devsecops.fix_same_person", "hai già firmato: serve la firma di un'altra persona"
	}
	return engine.InvalidCode(code, "decision", "%s", msg)
}

func recordFixAdminDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *FixDetail, decision, note string) error {
	// Extra è una mappa per contratto del nucleo: ogni chiamante porta chiavi sue.
	return engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "devsecops.fix_decision", InPlaceOf: "chi fa sicurezza",
		Reason: note, NeedReason: true, Extra: map[string]any{"fix": d.Code, "number": d.Number, "decision": decision}})
}

// applyFixDecision porta la correzione allo stato che la firma comporta e restituisce la nota dell'evento (vuota se lo stato non cambia).
func applyFixDecision(ctx context.Context, q *remedysql.Queries, d *FixDetail, decision, note string, now time.Time, complete bool, pol metrics.FixPolicy) (string, error) {
	switch {
	case decision == "rejected":
		if err := q.RejectFix(ctx, remedysql.RejectFixParams{ID: d.ID, At: &now}); err != nil {
			return "", err
		}
		return fmt.Sprintf("%s: correzione respinta (%s)", d.Code, note), nil
	case complete || d.Approvals+1 >= neededApprovals(d.Verdict, pol):
		if err := q.ApproveFixLevel(ctx, remedysql.ApproveFixLevelParams{ID: d.ID, At: &now}); err != nil {
			return "", err
		}
		return fmt.Sprintf("%s: correzione %s firmata", d.Code, metrics.VerdictName[d.Verdict]), nil
	}
	return "", nil
}

// WithdrawFix ritira una correzione che ha rotto qualcosa (o che non va più rilasciata). Conta
// tra le «correzioni ritirate»; l'orologio delle vulnerabilità non si ferma: se la produzione
// torna indietro, i report le riaprono da soli.
func (s *Service) WithdrawFix(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*FixDetail, error) {
	if !vulns.CanAct(actor) {
		return nil, engine.ErrForbidden
	}
	note = core.Clip(note, 2000)
	if note == "" {
		return nil, engine.Required("note", "spiega perché la ritiri: cosa si è rotto")
	}
	d, err := s.FixDetail(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if !d.CanWithdraw {
		return nil, engine.InvalidCode("validation.devsecops.fix_not_withdrawable", "id", "la correzione è già chiusa")
	}
	now := s.NowUTC()
	q := remedysql.New(tx)
	if err := q.WithdrawFix(ctx, remedysql.WithdrawFixParams{ID: d.ID, At: &now, ActorID: sqlval.OptionalString(actor.MemberID), Note: note}); err != nil {
		return nil, err
	}
	if err := q.InsertFixEvents(ctx, remedysql.InsertFixEventsParams{AttemptID: d.ID, At: now, ActorID: sqlval.OptionalString(actor.MemberID), Kind: "fix_withdrawn",
		Note: d.Code + ": correzione ritirata (" + note + ")"}); err != nil {
		return nil, err
	}
	if err := remedyAudit(ctx, tx, actor, "devsecops.fix_withdraw", "fix_attempt", d.ID, FixWithdrawAudit{Number: d.Number, Note: note, Status: d.Status}); err != nil {
		return nil, err
	}
	return s.FixDetail(ctx, tx, actor, d.ID)
}

// FixStats conta le correzioni degli ultimi vulns.PhaseDays giorni per verdetto e quelle ritirate
// nel periodo; quelle in attesa di decisione e gli override aperti si contano tutti, senza periodo.
// Non controlla i permessi: lo fa chi chiama.
func (s *Service) FixStats(ctx context.Context, tx pgx.Tx) (vulns.FixStats, error) {
	r, err := remedysql.New(tx).FixStats(ctx, remedysql.FixStatsParams{Now: s.NowUTC(), Days: vulns.PhaseDays})
	return vulns.FixStats{Total: int(r.Total), Green: int(r.Green), Yellow: int(r.Yellow), Red: int(r.Red), Withdrawn: int(r.Withdrawn), Pending: int(r.Pending),
		OverrideDebts: int(r.OverrideDebts)}, err
}

// FixesOfFinding: le correzioni che dichiarano di correggere una vulnerabilità.
func (s *Service) FixesOfFinding(ctx context.Context, tx pgx.Tx, findingID string) ([]vulns.FixItem, error) {
	pol, _, err := metrics.LoadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := remedysql.New(tx).FixesOfFinding(ctx, findingID)
	if err != nil {
		return nil, err
	}
	out := make([]vulns.FixItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, fixItemFromRow(remedysql.FixByRefRow(r), pol))
	}
	return out, nil
}

// fixIntPtr porta in int un contatore che ammette NULL.
func fixIntPtr(p *int32) *int {
	if p == nil {
		return nil
	}
	n := int(*p)
	return &n
}

// loadFixDetailRows completa il dettaglio con il resoconto, le librerie mosse e le firme.
func loadFixDetailRows(ctx context.Context, tx pgx.Tx, d *FixDetail) error {
	q := remedysql.New(tx)
	x, err := q.FixDetailExtra(ctx, d.ID)
	if err != nil {
		return err
	}
	d.Branch, d.Summary, d.Checks = x.Branch, x.Summary, x.Checks
	d.TestsBefore, d.TestsAfter, d.CovBefore, d.CovAfter = fixIntPtr(x.TestsBefore), fixIntPtr(x.TestsAfter), x.CoverageBefore, x.CoverageAfter
	d.CodeFiles, d.CodeLines, d.Remaining, d.Overrides = fixIntPtr(x.CodeFiles), fixIntPtr(x.CodeLines), x.Remaining, x.Overrides
	d.WithdrawBy, d.WithdrawNote = x.WithdrawnByName, x.WithdrawNote
	if d.Overrides == nil {
		d.Overrides = []string{}
	}
	if d.Remaining == nil {
		d.Remaining = []string{}
	}
	_ = json.Unmarshal(x.Reasons, &d.Reasons)
	if d.Reasons == nil {
		d.Reasons = []metrics.FixReason{}
	}
	changes, err := q.FixChanges(ctx, d.ID)
	if err != nil {
		return err
	}
	for _, c := range changes {
		d.Changes = append(d.Changes, FixChangeView{Package: c.Package, From: c.FromVersion, To: c.ToVersion, Strategy: c.Strategy, Parent: c.Parent, Layer: c.Layer})
	}
	decisions, err := q.FixDecisions(ctx, d.ID)
	if err != nil {
		return err
	}
	for _, dec := range decisions {
		d.Decisions = append(d.Decisions, FixDecision{Member: dec.MemberName, Decision: dec.Decision, Level: dec.Level, Note: dec.Note, At: dec.At})
	}
	return nil
}

// FixDecisionAudit è il dettaglio scritto nel registro quando si decide su una correzione: numero,
// decisione, livello del verdetto, nota e se ha deciso l'amministratore d'ufficio.
type FixDecisionAudit struct {
	Number   int    `json:"number"`
	Decision string `json:"decision"`
	Level    string `json:"level"`
	Note     string `json:"note"`
	ByAdmin  bool   `json:"by_admin"`
}

// FixWithdrawAudit è il dettaglio scritto nel registro quando una correzione viene ritirata, con
// la nota e lo stato in cui si trovava.
type FixWithdrawAudit struct {
	Number int    `json:"number"`
	Note   string `json:"note"`
	Status string `json:"status"`
}
