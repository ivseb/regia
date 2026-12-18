package devsecops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/sqlval"
)

// Correzioni: elenco, dettaglio come linea del tempo, firme sul giallo e sul rosso, ritiro,
// blocco per Renovate e debito degli override.

// FixItem è una correzione nell'elenco.
type FixItem struct {
	ID          string     `json:"id"`
	Number      int        `json:"number"`
	Code        string     `json:"code"` // FX-n
	ServiceID   string     `json:"service_id"`
	Service     string     `json:"service"`
	AppID       *string    `json:"application_id"`
	AppKey      *string    `json:"application_key"`
	App         *string    `json:"application"`
	Criticality *string    `json:"criticality"`
	Ref         string     `json:"ref"`
	BaseVersion string     `json:"base_version"`
	Version     string     `json:"version"`
	Status      string     `json:"status"`
	Engine      string     `json:"engine"`
	URL         *string    `json:"url"`
	Strategy    string     `json:"strategy"`
	Verdict     string     `json:"verdict"`
	Recheck     string     `json:"recheck"`
	Fixed       []string   `json:"fixed"`
	FirstAt     time.Time  `json:"first_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ReleasedAt  *time.Time `json:"released_at"`
	WithdrawnAt *time.Time `json:"withdrawn_at"`
	// Firma: Approval è none (verde o già firmata), pending, rejected. Approvals/Needed contano
	// le firme raccolte e quelle che servono al livello del verdetto.
	Approval      string     `json:"approval"`
	ApprovedLevel string     `json:"approved_level"`
	AskedAt       *time.Time `json:"approval_asked_at"`
	Approvals     int        `json:"approvals"`
	Needed        int        `json:"approvals_needed"`
	// SignBy dice chi firma: security, oppure security_or_lead (anche il responsabile dell'applicazione).
	SignBy string `json:"sign_by"`
}

const fixCols = `fa.id::text, fa.number, fa.service_id::text, sv.name, fa.application_element_id::text, ae.ref, ae.title, a.criticality,
	fa.ref, fa.base_version, fa.version, fa.status, fa.engine, fa.url, fa.strategy, fa.verdict, fa.recheck, fa.fixed, fa.first_at, fa.updated_at,
	fa.released_at, fa.withdrawn_at, fa.approved_level, fa.approval_asked_at, fa.rejected,
	(select count(distinct d.member_id) from fix_attempt_decisions d where d.tenant_id = fa.tenant_id and d.attempt_id = fa.id
	   and d.decision = 'approved' and d.level = fa.verdict and fa.approval_asked_at is not null and d.at >= fa.approval_asked_at)::int`

const fixFrom = `
	from fix_attempts fa
	join services sv on sv.tenant_id = fa.tenant_id and sv.id = fa.service_id
	left join elements ae on ae.tenant_id = fa.tenant_id and ae.id = fa.application_element_id
	left join ext_application a on a.tenant_id = fa.tenant_id and a.element_id = fa.application_element_id`

// fixPending: la condizione SQL «aspetta una firma».
const fixPending = `(fa.status not in ('failed','abandoned','withdrawn') and not fa.rejected and fa.verdict <> 'green'
	and array_position(array['green','yellow','red'], fa.verdict) > array_position(array['green','yellow','red'], fa.approved_level))`

func scanFix(row pgx.Row, pol FixPolicy) (FixItem, error) {
	var f FixItem
	var rejected bool
	err := row.Scan(&f.ID, &f.Number, &f.ServiceID, &f.Service, &f.AppID, &f.AppKey, &f.App, &f.Criticality, &f.Ref, &f.BaseVersion, &f.Version,
		&f.Status, &f.Engine, &f.URL, &f.Strategy, &f.Verdict, &f.Recheck, &f.Fixed, &f.FirstAt, &f.UpdatedAt, &f.ReleasedAt, &f.WithdrawnAt,
		&f.ApprovedLevel, &f.AskedAt, &rejected, &f.Approvals)
	f.Code = fmt.Sprintf("FX-%d", f.Number)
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
	case rejected:
		f.Approval = "rejected"
	case active && levelRank[f.Verdict] > levelRank[f.ApprovedLevel]:
		f.Approval = "pending"
	default:
		f.Approval = "none"
	}
	return f, err
}

func neededApprovals(verdict string, pol FixPolicy) int {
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
	Items []FixItem `json:"items"`
	Total int       `json:"total"`
}

// ListFixes elenca le correzioni, prima quelle che aspettano una firma.
func (s *Service) ListFixes(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl FixFilter) (*FixList, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	pol, _, err := loadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	var cond []string
	var args []any
	arg := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
	switch fl.Status {
	case "", "open":
		cond = append(cond, "fa.status in ('proposed','ready','merged')")
	case "pending":
		cond = append(cond, fixPending)
	case "all":
	default:
		cond = append(cond, "fa.status = "+arg(fl.Status))
	}
	if fl.Verdict != "" {
		cond = append(cond, "fa.verdict = "+arg(fl.Verdict))
	}
	if fl.Application != "" {
		p := arg(fl.Application)
		cond = append(cond, "(fa.application_element_id::text = "+p+" or ae.id = element_ref_id("+p+"))")
	}
	if fl.Service != "" {
		p := arg(fl.Service)
		cond = append(cond, "(fa.service_id::text = "+p+" or lower(sv.name) = lower("+p+"))")
	}
	if q := strings.TrimSpace(fl.Q); q != "" {
		p := arg("%" + strings.ToLower(q) + "%")
		cond = append(cond, "(lower(sv.name) like "+p+" or lower(coalesce(ae.title, '')) like "+p+" or lower(fa.ref) like "+p+
			" or exists (select 1 from unnest(fa.fixed) x where lower(x) like "+p+") or ('fx-' || fa.number) = lower("+arg(strings.TrimSpace(q))+"))")
	}
	where := "true"
	if len(cond) > 0 {
		where = strings.Join(cond, " and ")
	}
	out := &FixList{Items: []FixItem{}}
	if err := tx.QueryRow(ctx, "select count(*)"+fixFrom+" where "+where, args...).Scan(&out.Total); err != nil {
		return nil, err
	}
	limit := fl.Limit
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := tx.Query(ctx, "select "+fixCols+fixFrom+" where "+where+" order by "+fixPending+" desc, array_position(array['green','yellow','red'], fa.verdict) desc, fa.updated_at desc, fa.id desc limit "+
		strconv.Itoa(limit)+" offset "+strconv.Itoa(max(fl.Offset, 0)), args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		f, err := scanFix(rows, pol)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out.Items = append(out.Items, f)
	}
	rows.Close()
	return out, rows.Err()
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
	FixItem
	Branch       string          `json:"branch"`
	Summary      string          `json:"summary"`
	Changes      []FixChangeView `json:"changes"`
	Checks       json.RawMessage `json:"checks"`
	TestsBefore  *int            `json:"tests_before"`
	TestsAfter   *int            `json:"tests_after"`
	CovBefore    *float64        `json:"coverage_before"`
	CovAfter     *float64        `json:"coverage_after"`
	CodeFiles    *int            `json:"code_files"`
	CodeLines    *int            `json:"code_lines"`
	Remaining    []string        `json:"remaining"`
	Overrides    []string        `json:"overrides"`
	Reasons      []FixReason     `json:"reasons"`
	Decisions    []FixDecision   `json:"decisions"`
	Findings     []VulnItem      `json:"findings"`
	Timeline     []FixStep       `json:"timeline"`
	WithdrawBy   *string         `json:"withdrawn_by"`
	WithdrawNote string          `json:"withdraw_note"`
	CanDecide    bool            `json:"can_decide"`
	// ByAdmin: chi guarda firma solo d'ufficio, da amministratore (ha già firmato e serve un'altra persona,
	// oppure non è tra chi firma): la firma chiede la motivazione e vale per le firme che mancano.
	ByAdmin     bool `json:"by_admin,omitempty"`
	CanWithdraw bool `json:"can_withdraw"`
	// Clean: la produzione non ha più le CVE dichiarate corrette (vero solo dopo il rilascio).
	Clean bool `json:"clean"`
}

// FixDetail legge una correzione (id o FX-n).
func (s *Service) FixDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*FixDetail, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	pol, _, err := loadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	ref = strings.TrimSpace(ref)
	f, err := scanFix(tx.QueryRow(ctx, "select "+fixCols+fixFrom+" where fa.id::text = $1 or ('FX-' || fa.number) = upper($1)", ref), pol)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d := &FixDetail{FixItem: f, Changes: []FixChangeView{}, Decisions: []FixDecision{}, Findings: []VulnItem{}, Timeline: []FixStep{}, Reasons: []FixReason{}}
	var reasons []byte
	var overrides []string
	if err := tx.QueryRow(ctx, `select fa.branch, fa.summary, fa.checks, fa.tests_before, fa.tests_after, fa.coverage_before::float8, fa.coverage_after::float8,
		fa.code_files, fa.code_lines, fa.remaining, fa.overrides, fa.reasons, wm.display_name, fa.withdraw_note
		from fix_attempts fa left join members wm on wm.tenant_id = fa.tenant_id and wm.id = fa.withdrawn_by where fa.id = $1`, f.ID).
		Scan(&d.Branch, &d.Summary, &d.Checks, &d.TestsBefore, &d.TestsAfter, &d.CovBefore, &d.CovAfter, &d.CodeFiles, &d.CodeLines, &d.Remaining,
			&overrides, &reasons, &d.WithdrawBy, &d.WithdrawNote); err != nil {
		return nil, err
	}
	d.Overrides = overrides
	if d.Overrides == nil {
		d.Overrides = []string{}
	}
	if d.Remaining == nil {
		d.Remaining = []string{}
	}
	_ = json.Unmarshal(reasons, &d.Reasons)
	if d.Reasons == nil {
		d.Reasons = []FixReason{}
	}
	rows, err := tx.Query(ctx, `select package, from_version, to_version, strategy, parent, layer from fix_attempt_changes where attempt_id = $1 order by position`, f.ID)
	if err != nil {
		return nil, err
	}
	var c FixChangeView
	if _, err := pgx.ForEachRow(rows, []any{&c.Package, &c.From, &c.To, &c.Strategy, &c.Parent, &c.Layer}, func() error {
		d.Changes = append(d.Changes, c)
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `select m.display_name, d.decision, d.level, d.note, d.at from fix_attempt_decisions d
		left join members m on m.tenant_id = d.tenant_id and m.id = d.member_id where d.attempt_id = $1 order by d.at`, f.ID)
	if err != nil {
		return nil, err
	}
	var dec FixDecision
	if _, err := pgx.ForEachRow(rows, []any{&dec.Member, &dec.Decision, &dec.Level, &dec.Note, &dec.At}, func() error {
		d.Decisions = append(d.Decisions, dec)
		return nil
	}); err != nil {
		return nil, err
	}
	now := s.now()
	vrows, err := tx.Query(ctx, "select "+vulnCols+vulnFrom+" where f.id in (select finding_id from fix_attempt_findings where attempt_id = $1) order by f.cve limit 200", f.ID)
	if err != nil {
		return nil, err
	}
	for vrows.Next() {
		v, err := scanVuln(vrows, now)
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
	d.CanWithdraw = canAct(actor) && f.Status != "withdrawn" && f.Status != "abandoned" && f.Status != "failed"
	return d, nil
}

func fixTimeline(d *FixDetail) []FixStep {
	t := func(x time.Time) *time.Time { return &x }
	steps := []FixStep{{At: t(d.FirstAt), Kind: "proposed", Text: fmt.Sprintf("Correzione preparata (%s), verdetto %s", d.Engine, verdictName[d.Verdict]), Done: true}}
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
		steps = append(steps, FixStep{At: t(d.UpdatedAt), Kind: d.Status, Text: "Correzione " + fixStatusName[d.Status], Done: true})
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
func (s *Service) mayDecideFix(ctx context.Context, tx pgx.Tx, actor engine.Actor, f FixItem, pol FixPolicy) (bool, error) {
	if f.Approval != "pending" || actor.MemberID == "" {
		return false, nil
	}
	var already bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from fix_attempt_decisions where attempt_id = $1 and member_id = $2::uuid and level = $3
		and at >= coalesce($4, '-infinity'::timestamptz))`, f.ID, actor.MemberID, f.Verdict, f.AskedAt).Scan(&already); err != nil {
		return false, err
	}
	if already {
		return false, nil
	}
	if canSecure(actor) {
		return true, nil
	}
	if f.Verdict != "yellow" || pol.Approvers != "security_or_lead" || f.AppID == nil {
		return false, nil
	}
	led, err := ledApps(ctx, tx, actor)
	return slices.Contains(led, *f.AppID), err
}

// mayDecideFixAdmin è mayDecideFix con la regola dell'amministratore (engine/by_admin.go): chi amministra
// l'organizzazione firma d'ufficio una correzione che aspetta una firma, anche la seconda dopo la sua.
func (s *Service) mayDecideFixAdmin(ctx context.Context, tx pgx.Tx, actor engine.Actor, f FixItem, pol FixPolicy) (ok, byAdmin bool, err error) {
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
	if !canAct(actor) {
		return nil, engine.ErrForbidden
	}
	if decision != "approved" && decision != "rejected" {
		return nil, engine.InvalidValue("decision", "firma o respingi")
	}
	note = clip(note, 2000)
	if decision == "rejected" && note == "" {
		return nil, engine.Required("note", "spiega perché la respingi: lo leggerà chi la rifà")
	}
	d, err := s.FixDetail(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "select 1 from fix_attempts where id = $1 for update", d.ID); err != nil {
		return nil, err
	}
	if d.Approval != "pending" {
		return nil, engine.InvalidCode("validation.devsecops.fix_not_pending", "decision", "questa correzione non aspetta una firma")
	}
	if !d.CanDecide {
		code, msg := "validation.devsecops.fix_cannot_decide", "non puoi firmare questa correzione"
		if d.Verdict == "red" {
			code, msg = "validation.devsecops.fix_red_security", "una correzione rossa la firma chi fa sicurezza"
		}
		var already bool
		_ = tx.QueryRow(ctx, `select exists (select 1 from fix_attempt_decisions where attempt_id = $1 and member_id = $2::uuid and level = $3
			and at >= coalesce($4, '-infinity'::timestamptz))`, d.ID, actor.MemberID, d.Verdict, d.AskedAt).Scan(&already)
		if already {
			code, msg = "validation.devsecops.fix_same_person", "hai già firmato: serve la firma di un'altra persona"
		}
		return nil, engine.InvalidCode(code, "decision", "%s", msg)
	}
	// Firma d'ufficio: con la motivazione, e chiude le firme che mancano (la seconda persona è chi amministra).
	complete := false
	if d.ByAdmin {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "devsecops.fix_decision", InPlaceOf: "chi fa sicurezza",
			Reason: note, NeedReason: true, Extra: map[string]any{"fix": d.Code, "number": d.Number, "decision": decision}}); err != nil {
			return nil, err
		}
		complete = true
	}
	now := s.now()
	if _, err := tx.Exec(ctx, `insert into fix_attempt_decisions (tenant_id, attempt_id, member_id, decision, level, note, at)
		values (app_tenant(), $1, $2, $3, $4, $5, $6)`, d.ID, actor.MemberID, decision, d.Verdict, note, now); err != nil {
		return nil, err
	}
	pol, _, err := loadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	eventNote := ""
	switch {
	case decision == "rejected":
		if _, err := tx.Exec(ctx, "update fix_attempts set rejected = true, approval_decided_at = $2 where id = $1", d.ID, now); err != nil {
			return nil, err
		}
		eventNote = fmt.Sprintf("%s: correzione respinta (%s)", d.Code, note)
	case complete || d.Approvals+1 >= neededApprovals(d.Verdict, pol):
		if _, err := tx.Exec(ctx, "update fix_attempts set approved_level = verdict, approval_decided_at = $2 where id = $1", d.ID, now); err != nil {
			return nil, err
		}
		eventNote = fmt.Sprintf("%s: correzione %s firmata", d.Code, verdictName[d.Verdict])
	}
	if eventNote != "" {
		if _, err := tx.Exec(ctx, `insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
			select app_tenant(), f.id, $2, $3::uuid, 'fix_decision', f.stage, f.stage, $4 from findings f
			where f.id in (select finding_id from fix_attempt_findings where attempt_id = $1)`, d.ID, now, sqlval.NullableTrim(actor.MemberID), eventNote); err != nil {
			return nil, err
		}
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.fix_decision", "fix_attempt", d.ID, map[string]any{"number": d.Number, "decision": decision,
		"level": d.Verdict, "note": note, "by_admin": d.ByAdmin}); err != nil {
		return nil, err
	}
	return s.FixDetail(ctx, tx, actor, d.ID)
}

// WithdrawFix ritira una correzione che ha rotto qualcosa (o che non va più rilasciata). Conta
// tra le «correzioni ritirate»; l'orologio delle vulnerabilità non si ferma: se la produzione
// torna indietro, i report le riaprono da soli.
func (s *Service) WithdrawFix(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*FixDetail, error) {
	if !canAct(actor) {
		return nil, engine.ErrForbidden
	}
	note = clip(note, 2000)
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
	now := s.now()
	if _, err := tx.Exec(ctx, `update fix_attempts set status = 'withdrawn', withdrawn_at = $2, withdrawn_by = $3, withdraw_note = $4 where id = $1`,
		d.ID, now, sqlval.NullableTrim(actor.MemberID), note); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
		select app_tenant(), f.id, $2, $3::uuid, 'fix_withdrawn', f.stage, f.stage, $4 from findings f
		where f.id in (select finding_id from fix_attempt_findings where attempt_id = $1)`, d.ID, now, sqlval.NullableTrim(actor.MemberID), d.Code+": correzione ritirata ("+note+")"); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.fix_withdraw", "fix_attempt", d.ID, map[string]any{"number": d.Number, "note": note, "status": d.Status}); err != nil {
		return nil, err
	}
	return s.FixDetail(ctx, tx, actor, d.ID)
}

// ---------------------------------------------------------------------------
// Blocco per Renovate e debito degli override

// FixLock è un pacchetto che Renovate non deve toccare: c'è una correzione in corso.
type FixLock struct {
	Package string  `json:"package"`
	Service string  `json:"service"`
	Fix     string  `json:"fix"`
	Status  string  `json:"status"`
	URL     *string `json:"url"`
}

// FixLocks elenca i pacchetti delle correzioni in corso (proposte, pronte, unite ma non ancora
// rilasciate) di un repository o di un servizio, e la regola pronta per Renovate.
func (s *Service) FixLocks(ctx context.Context, tx pgx.Tx, actor engine.Actor, repository, service string) (map[string]any, error) {
	if !actor.Has(PermRead) && !actor.Has("devsecops.write") {
		return nil, engine.ErrForbidden
	}
	repository, service = strings.TrimSpace(repository), strings.TrimSpace(service)
	if repository == "" && service == "" {
		return nil, engine.Required("repository", "indica il repository (o il servizio)")
	}
	rows, err := tx.Query(ctx, `select distinct c.package, sv.name, 'FX-' || fa.number, fa.status, fa.url
		from fix_attempts fa join services sv on sv.tenant_id = fa.tenant_id and sv.id = fa.service_id
		join fix_attempt_changes c on c.tenant_id = fa.tenant_id and c.attempt_id = fa.id and c.strategy <> 'undeclared' and c.layer = 'app'
		where fa.status in ('proposed','ready','merged')
		  and (($1 <> '' and lower(coalesce(sv.repository, '')) = lower($1)) or ($2 <> '' and lower(sv.name) = lower($2)))
		order by 1`, repository, service)
	if err != nil {
		return nil, err
	}
	locks := []FixLock{}
	var l FixLock
	names := []string{}
	if _, err := pgx.ForEachRow(rows, []any{&l.Package, &l.Service, &l.Fix, &l.Status, &l.URL}, func() error {
		locks = append(locks, l)
		if !slices.Contains(names, l.Package) {
			names = append(names, l.Package)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	out := map[string]any{"locks": locks}
	rules := []any{}
	if len(names) > 0 {
		rules = append(rules, map[string]any{"matchPackageNames": names, "enabled": false,
			"description": "Correzione delle vulnerabilità in corso in Regia: non aggiornare questi pacchetti finché non è rilasciata."})
	}
	out["renovate"] = map[string]any{"packageRules": rules}
	return out, nil
}

// OverrideDebt è un override entrato nel ramo principale e non ancora tolto dai file.
type OverrideDebt struct {
	Service   string    `json:"service"`
	ServiceID string    `json:"service_id"`
	AppKey    *string   `json:"application_key"`
	App       *string   `json:"application"`
	Package   string    `json:"package"`
	Fix       *string   `json:"fix"`
	OpenedAt  time.Time `json:"opened_at"`
	Days      int       `json:"days"`
}

// OverrideDebts elenca gli override ancora aperti, i più vecchi prima.
func (s *Service) OverrideDebts(ctx context.Context, tx pgx.Tx, actor engine.Actor, page *HistoryPage) ([]OverrideDebt, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	from := `from fix_overrides o join services sv on sv.tenant_id = o.tenant_id and sv.id = o.service_id
		left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id
		left join fix_attempts fa on fa.tenant_id = o.tenant_id and fa.id = o.opened_by
		where o.closed_at is null`
	args := []any{s.now()}
	if page != nil && page.Search != "" {
		from += ` and strpos(lower(concat_ws(' ',sv.name,o.package,ae.title,ae.ref)),lower($2::text))>0`
		args = append(args, page.Search)
	}
	if err := page.count(ctx, tx, from+" and $1::timestamptz is not null", args...); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select sv.name, o.service_id::text, ae.ref, ae.title, o.package, case when fa.id is null then null else 'FX-' || fa.number end,
		o.opened_at, greatest(0, extract(day from ($1::timestamptz - o.opened_at)))::int
		`+from+" order by o.opened_at,o.service_id,o.package"+page.window(""), args...)
	if err != nil {
		return nil, err
	}
	out := []OverrideDebt{}
	var d OverrideDebt
	_, err = pgx.ForEachRow(rows, []any{&d.Service, &d.ServiceID, &d.AppKey, &d.App, &d.Package, &d.Fix, &d.OpenedAt, &d.Days}, func() error {
		out = append(out, d)
		return nil
	})
	return out, err
}

// FixStats sono i numeri delle correzioni per il cruscotto (ultimi PhaseDays giorni).
type FixStats struct {
	Total         int `json:"total"`
	Green         int `json:"green"`
	Yellow        int `json:"yellow"`
	Red           int `json:"red"`
	Withdrawn     int `json:"withdrawn"`
	Pending       int `json:"pending"`
	OverrideDebts int `json:"override_debts"`
}

func (s *Service) fixStats(ctx context.Context, tx pgx.Tx) (FixStats, error) {
	var st FixStats
	err := tx.QueryRow(ctx, `select count(*) filter (where fa.first_at >= $1::timestamptz - interval '`+strconv.Itoa(PhaseDays)+` days'),
		count(*) filter (where fa.first_at >= $1::timestamptz - interval '`+strconv.Itoa(PhaseDays)+` days' and fa.verdict = 'green'),
		count(*) filter (where fa.first_at >= $1::timestamptz - interval '`+strconv.Itoa(PhaseDays)+` days' and fa.verdict = 'yellow'),
		count(*) filter (where fa.first_at >= $1::timestamptz - interval '`+strconv.Itoa(PhaseDays)+` days' and fa.verdict = 'red'),
		count(*) filter (where fa.withdrawn_at >= $1::timestamptz - interval '`+strconv.Itoa(PhaseDays)+` days'),
		count(*) filter (where `+fixPending+`),
		(select count(*) from fix_overrides where closed_at is null)
		from fix_attempts fa`, s.now()).Scan(&st.Total, &st.Green, &st.Yellow, &st.Red, &st.Withdrawn, &st.Pending, &st.OverrideDebts)
	return st, err
}

// fixesOfFinding: le correzioni che dichiarano di correggere una vulnerabilità.
func (s *Service) fixesOfFinding(ctx context.Context, tx pgx.Tx, findingID string) ([]FixItem, error) {
	pol, _, err := loadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, "select "+fixCols+fixFrom+" where fa.id in (select attempt_id from fix_attempt_findings where finding_id = $1) order by fa.first_at desc limit 20", findingID)
	if err != nil {
		return nil, err
	}
	out := []FixItem{}
	for rows.Next() {
		f, err := scanFix(rows, pol)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, f)
	}
	rows.Close()
	return out, rows.Err()
}

// pendingFixesFor: per il cancello di rilascio, le correzioni di quelle versioni dei servizi
// che aspettano una firma o sono state respinte.
func pendingFixesFor(ctx context.Context, tx pgx.Tx, svcs, versions []string) (map[string][]string, error) {
	rows, err := tx.Query(ctx, `select fa.service_id::text, 'FX-' || fa.number || ' (' || case fa.verdict when 'red' then 'rossa' else 'gialla' end || ', ' ||
		  case when fa.rejected then 'respinta' else 'aspetta la firma' end || ')'
		from fix_attempts fa join unnest($1::uuid[], $2::text[]) v(sid, ver) on v.sid = fa.service_id and v.ver <> '' and lower(fa.version) = lower(v.ver)
		where fa.status not in ('failed','abandoned','withdrawn') and fa.verdict <> 'green'
		  and (fa.rejected or array_position(array['green','yellow','red'], fa.verdict) > array_position(array['green','yellow','red'], fa.approved_level))
		order by fa.number`, svcs, versions)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	var sid, text string
	_, err = pgx.ForEachRow(rows, []any{&sid, &text}, func() error { out[sid] = append(out[sid], text); return nil })
	return out, err
}
