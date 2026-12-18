package requirements

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Verifica in blocco dall'esito di un test di sicurezza (pentest, audit): un'evidenza sola chiude i requisiti
// verificati con quel metodo sui work package del progetto del test o sulle applicazioni del test, invece di una
// verifica per cella. Segue VerifyFromEvidence (evidence.go): verifica firmata con metodo «automatic» e raccoglitore
// «security_test», l'elemento del test come evidenza.

// SectestCollector è il raccoglitore delle verifiche che nascono da un test di sicurezza.
const SectestCollector = "security_test"

// BulkVerifyInput è la verifica in blocco.
type BulkVerifyInput struct {
	Applications []string `json:"applications"`  // restringe alle applicazioni indicate (tra quelle del test)
	WorkPackages []string `json:"work_packages"` // restringe ai work package indicati
	Methods      []string `json:"methods"`       // metodi di verifica dei requisiti; predefinito: il tipo del test
	Exclude      []string `json:"exclude"`       // chiavi di requisiti da lasciare fuori
	Note         string   `json:"note"`
	DryRun       bool     `json:"dry_run"`
}

// sectestMethods sono i metodi di verifica che un test può chiudere.
var sectestMethods = []string{"manual", "evidence", "pentest", "audit"}

type sectestInfo struct {
	el            *engine.Element
	kind, stage   string
	outcome       string
	project       string
	apps          []string
	external      string
	label         string // «pentest PT-2026-14»
	owner         bool
	ownerMembers  []string
	findingsByReq map[string][]findingRef // requisito → rilievi aperti
	projectEl     *engine.Element
}

type findingRef struct{ ref, app string }

// VerifyFromSecurityTest verifica, o respinge, in blocco le celle dei requisiti coperti dal test. Solo a test concluso
// con esito diverso da «non superato». Con DryRun non scrive niente e dice cosa succederebbe.
func (s *Service) VerifyFromSecurityTest(ctx context.Context, tx pgx.Tx, actor engine.Actor, testRef string, in BulkVerifyInput) (*BulkResult, error) {
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) > 5000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	lang := i18n.Lang(ctx)
	t, err := s.loadSectest(ctx, tx, actor, testRef, lang)
	if err != nil {
		return nil, err
	}
	if t.stage != "concluded" {
		return nil, engine.InvalidCode("validation.sectest.not_concluded", "ref", "il test non è concluso: si verifica dall'esito di un test concluso")
	}
	if t.outcome == "failed" {
		return nil, engine.InvalidCode("validation.sectest.outcome_failed", "ref", "il test non è superato: non chiude nessun requisito")
	}
	methods := in.Methods
	if len(methods) == 0 {
		if t.kind != "pentest" && t.kind != "audit" {
			return nil, engine.Required("methods", "indica i metodi di verifica dei requisiti che questo test chiude")
		}
		methods = []string{t.kind}
	}
	for _, m := range methods {
		if !slices.Contains(sectestMethods, m) {
			return nil, engine.InvalidValue("methods", "metodo di verifica non ammesso: %s", m)
		}
	}
	appFilter, err := s.resolveIDs(ctx, tx, actor, in.Applications, true)
	if err != nil {
		return nil, err
	}
	for id := range appFilter {
		if !slices.Contains(t.apps, id) {
			return nil, engine.InvalidCode("validation.sectest.finding_app", "applications", "l'applicazione non fa parte del test")
		}
	}
	wpFilter, err := s.resolveIDs(ctx, tx, actor, in.WorkPackages, false)
	if err != nil {
		return nil, err
	}
	excl := map[string]bool{}
	for _, k := range in.Exclude {
		excl[strings.ToUpper(strings.TrimSpace(k))] = true
	}
	lock := "for update of c"
	if in.DryRun {
		lock = ""
	}
	rows, err := tx.Query(ctx, `
		select x.element_id::text, re.ref, re.title, c.target_element_id::text, ie.ref, coalesce(coalesce(xi.application_id, xw.application_id)::text, ''),
		       coalesce(nullif(ax.code, ''), ap.ref, ''), c.progress, c.implemented_by::text,
		       coalesce(lv.outcome, ''), coalesce(lv.evidence_element_id::text, ''), coalesce(lv.note, '')
		from ext_requirement x
		join elements re on re.tenant_id = x.tenant_id and re.id = x.element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
		join applicability c on c.tenant_id = x.tenant_id and c.requirement_element_id = x.element_id
		left join ext_impact xi on xi.tenant_id = c.tenant_id and xi.element_id = c.target_element_id
		left join ext_work_package xw on xw.tenant_id = c.tenant_id and xw.element_id = c.target_element_id
		join elements ie on ie.tenant_id = c.tenant_id and ie.id = c.target_element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
		left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
		left join elements ap on ap.tenant_id = c.tenant_id and ap.id = coalesce(xi.application_id, xw.application_id)
		left join ext_application ax on ax.tenant_id = ap.tenant_id and ax.element_id = ap.id
		left join requirement_verifications lv on lv.tenant_id = c.tenant_id and lv.id = c.last_verification_id
		where x.verification_method = any($1)
		  and x.stage not in ('proposed', 'not_applicable')
		  and coalesce(c.status, '') <> 'not_applicable' and c.progress in ('open', 'to_verify')
		  and coalesce(io.category, '') not in ('done', 'cancelled')
		  and (($2 <> '' and xw.project_id::text = $2) or coalesce(xi.application_id, xw.application_id) = any($3::uuid[]))
		order by re.number, ie.number `+lock, methods, t.project, t.apps)
	if err != nil {
		return nil, err
	}
	type cell struct {
		reqID, reqKey, title, impID, impKey, appID, appCode, progress string
		implBy                                                        *string
		lastOutcome, lastEvidence, lastNote                           string
	}
	cells, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (cell, error) {
		var c cell
		err := r.Scan(&c.reqID, &c.reqKey, &c.title, &c.impID, &c.impKey, &c.appID, &c.appCode, &c.progress, &c.implBy, &c.lastOutcome, &c.lastEvidence, &c.lastNote)
		return c, err
	})
	if err != nil {
		return nil, err
	}
	res := newBulkResult(in.DryRun, "verify")
	byApp := map[string]*BulkApplicationCount{}
	count := func(app string) *BulkApplicationCount {
		if app == "" {
			app = "—"
		}
		c := byApp[app]
		if c == nil {
			c = &BulkApplicationCount{Application: app}
			byApp[app] = c
		}
		return c
	}
	at := s.Now().UTC().Truncate(time.Microsecond)
	outcomeName := i18n.T(lang, "requirements.bulk.outcome."+t.outcome, nil)
	verifiers := map[string]bool{}
	impls := map[string]bool{}
	touched := map[string]bool{}
	adminUsed := false
	isAdmin := engine.ActsAsAdmin(actor)
	for _, c := range cells {
		if len(appFilter) > 0 && !appFilter[c.appID] {
			continue
		}
		if len(wpFilter) > 0 && !wpFilter[c.impID] {
			continue
		}
		line := BulkLine{Requirement: c.reqKey, Title: c.title, Impact: c.impKey, Application: c.appCode}
		skip := func(reason string) {
			line.Reason, line.Detail = reason, i18n.T(lang, "requirements.bulk.reason."+reason, nil)
			res.Skipped = append(res.Skipped, line)
			count(c.appCode).Skipped++
		}
		if excl[strings.ToUpper(c.reqKey)] {
			skip(SkipExcluded)
			continue
		}
		// Chi può verificare: il responsabile del test (che per questo diventa verificatore), il verificatore del requisito,
		// o chi amministra d'ufficio.
		ver, seen := verifiers[c.reqID]
		if !seen {
			if ver, err = engine.HasRole(ctx, tx, c.reqID, actor.MemberID, []string{RoleVerifier}); err != nil {
				return nil, err
			}
			verifiers[c.reqID] = ver
		}
		allowed := ver || t.owner
		impl, seen := impls[c.impID]
		if !seen {
			if impl, err = implementer(ctx, tx, c.impID, actor.MemberID, nil); err != nil {
				return nil, err
			}
			impls[c.impID] = impl
		}
		if c.implBy != nil && *c.implBy == actor.MemberID {
			impl = true
		}
		switch {
		case allowed && !impl:
		case isAdmin:
			adminUsed = true // d'ufficio: senza il ruolo o avendo realizzato; la motivazione è nella nota
		case !allowed:
			skip(SkipNotVerifier)
			continue
		default:
			skip(SkipSoD)
			continue
		}
		// Un rilievo aperto del test che cita il requisito, sulla stessa applicazione, lo respinge.
		var blocking []string
		for _, f := range t.findingsByReq[c.reqID] {
			if f.app == "" || c.appID == "" || f.app == c.appID {
				blocking = append(blocking, f.ref)
			}
		}
		if len(blocking) > 0 {
			line.Finding = strings.Join(blocking, ", ")
			note := i18n.T(lang, "requirements.bulk.verify.note.rejected", i18n.P{"test": t.label, "finding": line.Finding})
			res.Rejected = append(res.Rejected, line)
			count(c.appCode).Rejected++
			if in.DryRun {
				continue
			}
			if c.lastOutcome == "rejected" && c.lastEvidence == t.el.ID && c.lastNote == note {
				continue // già registrato con lo stesso rilievo: nessuna riga nuova
			}
			if err := s.writeSectestVerification(ctx, tx, actor, t, c.reqID, c.impID, "rejected", note, at); err != nil {
				return nil, err
			}
			touched[c.reqID] = true
			continue
		}
		res.Verified = append(res.Verified, line)
		count(c.appCode).Verified++
		if in.DryRun {
			continue
		}
		note := i18n.T(lang, "requirements.bulk.verify.note", i18n.P{"test": t.label, "outcome": outcomeName})
		if in.Note != "" {
			note += "\n" + in.Note
		}
		if c.progress == "open" {
			if _, err := tx.Exec(ctx, `update applicability set implemented_at = coalesce(implemented_at, $3),
					implementation_note = case when implementation_note = '' then $4 else implementation_note end
				where requirement_element_id = $1 and target_element_id = $2`, c.reqID, c.impID, at,
				i18n.T(lang, "requirements.bulk.verify.realized", i18n.P{"test": t.label})); err != nil {
				return nil, err
			}
		}
		if err := s.writeSectestVerification(ctx, tx, actor, t, c.reqID, c.impID, "verified", note, at); err != nil {
			return nil, err
		}
		touched[c.reqID] = true
	}
	if adminUsed && !in.DryRun {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "requirement.verify_bulk", ElementID: t.el.ID,
			InPlaceOf: engine.InPlaceOfRole(nil, "i verificatori dei requisiti"), Members: t.ownerMembers, Reason: in.Note, NeedReason: true,
			Extra: map[string]any{"verified": len(res.Verified), "rejected": len(res.Rejected)}}); err != nil {
			return nil, err
		}
	}
	res.ByAdmin = adminUsed
	if !in.DryRun {
		for reqID := range touched {
			if err := s.syncPhase(ctx, tx, actor, reqID); err != nil {
				return nil, err
			}
			if err := engine.AddActivity(ctx, tx, reqID, actor.MemberID, "verification", "bulk",
				map[string]any{"test": t.el.Key, "method": "automatic", "collector": SectestCollector}, nil); err != nil {
				return nil, err
			}
		}
	}
	for _, c := range byApp {
		res.Applications = append(res.Applications, *c)
	}
	slices.SortFunc(res.Applications, func(a, b BulkApplicationCount) int { return strings.Compare(a.Application, b.Application) })
	reqs := map[string]bool{}
	for _, l := range res.Verified {
		reqs[l.Requirement] = true
	}
	res.Counts = map[string]int{"verified": len(res.Verified), "rejected": len(res.Rejected), "skipped": len(res.Skipped), "requirements": len(reqs)}
	res.Message = bulkVerifyMessage(lang, res, in.DryRun)
	if !in.DryRun {
		if err := s.bulkVerifiedTrail(ctx, tx, actor, t, res, methods); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// bulkVerifyMessage è la frase dell'anteprima o dell'esito: «Chiude 214 requisiti su CRM-CLI e POL-CORE; 3 restano aperti per
// il rilievo F01».
func bulkVerifyMessage(lang string, r *BulkResult, dry bool) string {
	var apps []string
	for _, a := range r.Applications {
		if a.Verified > 0 {
			apps = append(apps, a.Application)
		}
	}
	joined := strings.Join(apps, ", ")
	if len(apps) > 1 {
		joined = strings.Join(apps[:len(apps)-1], ", ") + i18n.T(lang, "requirements.bulk.and", nil) + apps[len(apps)-1]
	}
	if joined == "" {
		joined = "—"
	}
	var refs []string
	for _, l := range r.Rejected {
		for _, f := range strings.Split(l.Finding, ", ") {
			if f != "" && !slices.Contains(refs, f) {
				refs = append(refs, f)
			}
		}
	}
	p := i18n.P{"verified": len(r.Verified), "rejected": len(r.Rejected), "skipped": len(r.Skipped), "apps": joined, "findings": strings.Join(refs, ", ")}
	key := "requirements.bulk.verify"
	if len(refs) > 0 {
		key += ".refs"
	}
	if dry {
		if len(refs) > 0 {
			return i18n.T(lang, "requirements.bulk.verify.preview.refs", p)
		}
		return i18n.T(lang, "requirements.bulk.verify.preview", p)
	}
	return i18n.T(lang, key, p)
}

// loadSectest legge il test e chi lo segue; l'attore deve poter leggerlo.
func (s *Service) loadSectest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, lang string) (*sectestInfo, error) {
	el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if el.TypeKey != "security_test" {
		return nil, engine.NotFound("ref", "", "test di sicurezza %q inesistente", ref)
	}
	t := &sectestInfo{el: el, findingsByReq: map[string][]findingRef{}}
	var proj, ext, outcome *string
	err = tx.QueryRow(ctx, `select kind, stage, outcome, project_element_id::text, application_ids::text[], external_ref from ext_security_test where element_id = $1`, el.ID).
		Scan(&t.kind, &t.stage, &outcome, &proj, &t.apps, &ext)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("ref", "", "test %q senza dati", ref)
	}
	if err != nil {
		return nil, err
	}
	t.outcome, t.project, t.external = sqlval.Deref(outcome), sqlval.Deref(proj), sqlval.Deref(ext)
	code := el.Key
	if t.external != "" {
		code = t.external
	}
	t.label = i18n.T(lang, "sectest.kind."+t.kind+".of", nil) + " " + code
	if t.owner, err = engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{"security_test_owner"}); err != nil {
		return nil, err
	}
	t.ownerMembers, _, err = engine.RoleHolders(ctx, tx, el.ID, []string{"security_test_owner"})
	if err != nil {
		return nil, err
	}
	frows, err := tx.Query(ctx, `select r.id::text, f.cve, coalesce(f.application_element_id::text, '') from findings f, unnest(f.requirement_ids) r(id)
		where f.security_test_element_id = $1 and f.stage in ('open', 'taken', 'in_progress')`, el.ID)
	if err != nil {
		return nil, err
	}
	var rid, fref, fapp string
	if _, err := pgx.ForEachRow(frows, []any{&rid, &fref, &fapp}, func() error {
		t.findingsByReq[rid] = append(t.findingsByReq[rid], findingRef{fref, fapp})
		return nil
	}); err != nil {
		return nil, err
	}
	if t.project != "" {
		if t.projectEl, err = s.eng.Get(ctx, tx, reader(actor.MemberID), t.project); err != nil {
			t.projectEl = nil
		}
	}
	return t, nil
}

// writeSectestVerification registra la verifica firmata di una cella e ne aggiorna l'avanzamento.
func (s *Service) writeSectestVerification(ctx context.Context, tx pgx.Tx, actor engine.Actor, t *sectestInfo, reqID, impID, outcome, note string, at time.Time) error {
	id := db.NewID()
	signed, _ := json.Marshal(map[string]any{"verification": id, "requirement": reqID, "impact": impID, "outcome": outcome,
		"method": "automatic", "collector": SectestCollector, "evidence": t.el.ID, "note": note, "verifier": actor.MemberID,
		"at": at.Format(time.RFC3339Nano)})
	sum := sha256.Sum256(signed)
	signature := hex.EncodeToString(sum[:])
	if _, err := tx.Exec(ctx, `insert into requirement_verifications (tenant_id, id, requirement_id, impact_id, outcome, method, collector,
			note, links, evidence_element_id, verified_by, verified_at, signature)
		values (app_tenant(), $1, $2, $3, $4, 'automatic', $5, $6, '{}', $7, $8, $9, $10)`,
		id, reqID, impID, outcome, SectestCollector, note, t.el.ID, sqlval.Nullable(actor.MemberID), at, signature); err != nil {
		return err
	}
	if outcome == "verified" {
		_, err := tx.Exec(ctx, `update applicability set progress = 'verified', verified_by = $3, verified_at = $4, last_verification_id = $5, updated_at = now()
			where requirement_element_id = $1 and target_element_id = $2`, reqID, impID, sqlval.Nullable(actor.MemberID), at, id)
		return err
	}
	_, err := tx.Exec(ctx, `update applicability set progress = 'open', last_verification_id = $3, updated_at = now()
		where requirement_element_id = $1 and target_element_id = $2`, reqID, impID, id)
	return err
}

// bulkVerifiedTrail: un solo audit con i conteggi e un'attività sul test e sul progetto.
func (s *Service) bulkVerifiedTrail(ctx context.Context, tx pgx.Tx, actor engine.Actor, t *sectestInfo, res *BulkResult, methods []string) error {
	payload := map[string]any{"test": t.el.Key, "verified": len(res.Verified), "rejected": len(res.Rejected), "skipped": len(res.Skipped),
		"requirements": res.Counts["requirements"], "methods": methods}
	if err := audited(ctx, tx, actor, "requirement.bulk_verified", "element", t.el.ID, payload); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, t.el.ID, actor.MemberID, "security_test", "bulk_verified", payload, nil); err != nil {
		return err
	}
	if t.projectEl != nil {
		return engine.AddActivity(ctx, tx, t.projectEl.ID, actor.MemberID, "security_test", "bulk_verified", payload, nil)
	}
	return nil
}
