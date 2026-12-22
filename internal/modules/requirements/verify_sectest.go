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
	"regia/internal/modules/requirements/internal/reqsql"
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
	methods, err := sectestVerifyMethods(t, in)
	if err != nil {
		return nil, err
	}
	appFilter, wpFilter, err := s.sectestFilters(ctx, tx, actor, t, in)
	if err != nil {
		return nil, err
	}
	excl := map[string]bool{}
	for _, k := range in.Exclude {
		excl[strings.ToUpper(strings.TrimSpace(k))] = true
	}
	cells, err := sectestCells(ctx, tx, in.DryRun, reqsql.SectestCellsParams{Methods: methods, Project: t.project, Apps: t.apps})
	if err != nil {
		return nil, err
	}
	run := &sectestRun{s: s, t: t, in: in, lang: lang, at: s.Now().UTC().Truncate(time.Microsecond), res: newBulkResult(in.DryRun, "verify"),
		byApp: map[string]*BulkApplicationCount{}, outcomeName: i18n.T(lang, "requirements.bulk.outcome."+t.outcome, nil),
		verifiers: map[string]bool{}, impls: map[string]bool{}, touched: map[string]bool{}, isAdmin: engine.ActsAsAdmin(actor), excl: excl}
	for _, c := range cells {
		if len(appFilter) > 0 && !appFilter[c.ApplicationID] {
			continue
		}
		if len(wpFilter) > 0 && !wpFilter[c.ImpactID] {
			continue
		}
		if err := run.processCell(ctx, tx, actor, c); err != nil {
			return nil, err
		}
	}
	if err := run.finish(ctx, tx, actor, methods); err != nil {
		return nil, err
	}
	return run.res, nil
}

// finish chiude il passo: la registrazione d'ufficio, le fasi e la storia dei requisiti toccati, il riepilogo e la traccia delle verifiche.
func (cr *sectestRun) finish(ctx context.Context, tx pgx.Tx, actor engine.Actor, methods []string) error {
	res := cr.res
	if cr.adminUsed && !cr.in.DryRun {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "requirement.verify_bulk", ElementID: cr.t.el.ID,
			InPlaceOf: engine.InPlaceOfRole(nil, "i verificatori dei requisiti"), Members: cr.t.ownerMembers, Reason: cr.in.Note, NeedReason: true,
			Extra: map[string]any{"verified": len(res.Verified), "rejected": len(res.Rejected)}}); err != nil {
			return err
		}
	}
	res.ByAdmin = cr.adminUsed
	if !cr.in.DryRun {
		for reqID := range cr.touched {
			if err := cr.s.syncPhase(ctx, tx, actor, reqID); err != nil {
				return err
			}
			if err := engine.AddActivity(ctx, tx, reqID, actor.MemberID, "verification", "bulk",
				bulkVerifyActivity{Test: cr.t.el.Key, Method: "automatic", Collector: SectestCollector}, nil); err != nil {
				return err
			}
		}
	}
	cr.summarize()
	if !cr.in.DryRun {
		if err := cr.s.bulkVerifiedTrail(ctx, tx, actor, cr.t, res, methods); err != nil {
			return err
		}
	}
	return nil
}

// sectestVerifyMethods controlla che il test sia concluso e non fallito e sceglie i metodi di verifica che chiude (di ripiego il suo tipo).
func sectestVerifyMethods(t *sectestInfo, in BulkVerifyInput) ([]string, error) {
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
	return methods, nil
}

// sectestFilters risolve le applicazioni (che devono far parte del test) e i work package a cui la persona restringe la verifica.
func (s *Service) sectestFilters(ctx context.Context, tx pgx.Tx, actor engine.Actor, t *sectestInfo, in BulkVerifyInput) (map[string]bool, map[string]bool, error) {
	appFilter, err := s.resolveIDs(ctx, tx, actor, in.Applications, true)
	if err != nil {
		return nil, nil, err
	}
	for id := range appFilter {
		if !slices.Contains(t.apps, id) {
			return nil, nil, engine.InvalidCode("validation.sectest.finding_app", "applications", "l'applicazione non fa parte del test")
		}
	}
	wpFilter, err := s.resolveIDs(ctx, tx, actor, in.WorkPackages, false)
	if err != nil {
		return nil, nil, err
	}
	return appFilter, wpFilter, nil
}

// sectestRun tiene l'esito in costruzione della verifica in blocco da un test e le cache per requisito e impatto.
type sectestRun struct {
	s           *Service
	t           *sectestInfo
	in          BulkVerifyInput
	lang        string
	at          time.Time
	res         *BulkResult
	byApp       map[string]*BulkApplicationCount
	outcomeName string
	verifiers   map[string]bool
	impls       map[string]bool
	touched     map[string]bool
	adminUsed   bool
	isAdmin     bool
	excl        map[string]bool
}

// count dà il conteggio dell'applicazione (le righe senza applicazione contano sotto «—»).
func (r *sectestRun) count(app string) *BulkApplicationCount {
	if app == "" {
		app = "—"
	}
	c := r.byApp[app]
	if c == nil {
		c = &BulkApplicationCount{Application: app}
		r.byApp[app] = c
	}
	return c
}

// skip lascia fuori la cella con il motivo tradotto.
func (r *sectestRun) skip(line BulkLine, app, reason string) {
	line.Reason, line.Detail = reason, i18n.T(r.lang, "requirements.bulk.reason."+reason, nil)
	r.res.Skipped = append(r.res.Skipped, line)
	r.count(app).Skipped++
}

// processCell decide che cosa fare di una cella: lasciarla fuori, respingerla per un rilievo aperto o verificarla.
func (r *sectestRun) processCell(ctx context.Context, tx pgx.Tx, actor engine.Actor, c reqsql.SectestCellsRow) error {
	line := BulkLine{Requirement: c.RequirementKey, Title: c.Title, Impact: c.ImpactKey, Application: c.ApplicationCode}
	if r.excl[strings.ToUpper(c.RequirementKey)] {
		r.skip(line, c.ApplicationCode, SkipExcluded)
		return nil
	}
	allowed, err := r.mayVerify(ctx, tx, actor, line, c)
	if err != nil || !allowed {
		return err
	}
	// Un rilievo aperto del test che cita il requisito, sulla stessa applicazione, lo respinge.
	var blocking []string
	for _, f := range r.t.findingsByReq[c.RequirementID] {
		if f.app == "" || c.ApplicationID == "" || f.app == c.ApplicationID {
			blocking = append(blocking, f.ref)
		}
	}
	if len(blocking) > 0 {
		line.Finding = strings.Join(blocking, ", ")
		return r.rejectCell(ctx, tx, actor, line, c)
	}
	return r.verifyCell(ctx, tx, actor, line, c)
}

// mayVerify dice se chi agisce può verificare la cella: il responsabile del test o il verificatore del requisito che non l'ha realizzata, oppure chi amministra d'ufficio; altrimenti mette la cella tra quelle lasciate fuori.
func (r *sectestRun) mayVerify(ctx context.Context, tx pgx.Tx, actor engine.Actor, line BulkLine, c reqsql.SectestCellsRow) (bool, error) {
	var err error
	ver, seen := r.verifiers[c.RequirementID]
	if !seen {
		if ver, err = engine.HasRole(ctx, tx, c.RequirementID, actor.MemberID, []string{RoleVerifier}); err != nil {
			return false, err
		}
		r.verifiers[c.RequirementID] = ver
	}
	allowed := ver || r.t.owner
	impl, seen := r.impls[c.ImpactID]
	if !seen {
		if impl, err = implementer(ctx, tx, c.ImpactID, actor.MemberID, nil); err != nil {
			return false, err
		}
		r.impls[c.ImpactID] = impl
	}
	if c.ImplementedBy != nil && *c.ImplementedBy == actor.MemberID {
		impl = true
	}
	switch {
	case allowed && !impl:
	case r.isAdmin:
		r.adminUsed = true // d'ufficio: senza il ruolo o avendo realizzato; la motivazione è nella nota
	case !allowed:
		r.skip(line, c.ApplicationCode, SkipNotVerifier)
		return false, nil
	default:
		r.skip(line, c.ApplicationCode, SkipSoD)
		return false, nil
	}
	return true, nil
}

// rejectCell conta la cella tra le respinte e, se non è un'anteprima, scrive la verifica negativa (salvo che sia già registrata con lo stesso rilievo).
func (r *sectestRun) rejectCell(ctx context.Context, tx pgx.Tx, actor engine.Actor, line BulkLine, c reqsql.SectestCellsRow) error {
	note := i18n.T(r.lang, "requirements.bulk.verify.note.rejected", i18n.P{"test": r.t.label, "finding": line.Finding})
	r.res.Rejected = append(r.res.Rejected, line)
	r.count(c.ApplicationCode).Rejected++
	if r.in.DryRun {
		return nil
	}
	if c.LastOutcome == "rejected" && c.LastEvidence == r.t.el.ID && c.LastNote == note {
		return nil // già registrato con lo stesso rilievo: nessuna riga nuova
	}
	if err := r.s.writeSectestVerification(ctx, tx, actor, r.t, c.RequirementID, c.ImpactID, "rejected", note, r.at); err != nil {
		return err
	}
	r.touched[c.RequirementID] = true
	return nil
}

// verifyCell conta la cella tra le verificate e, se non è un'anteprima, la segna realizzata (se era aperta) e scrive la verifica positiva.
func (r *sectestRun) verifyCell(ctx context.Context, tx pgx.Tx, actor engine.Actor, line BulkLine, c reqsql.SectestCellsRow) error {
	r.res.Verified = append(r.res.Verified, line)
	r.count(c.ApplicationCode).Verified++
	if r.in.DryRun {
		return nil
	}
	note := i18n.T(r.lang, "requirements.bulk.verify.note", i18n.P{"test": r.t.label, "outcome": r.outcomeName})
	if r.in.Note != "" {
		note += "\n" + r.in.Note
	}
	if c.Progress == "open" {
		if err := reqsql.New(tx).ImplementCellFromTest(ctx, reqsql.ImplementCellFromTestParams{RequirementID: c.RequirementID, ImpactID: c.ImpactID,
			At: r.at, Note: i18n.T(r.lang, "requirements.bulk.verify.realized", i18n.P{"test": r.t.label})}); err != nil {
			return err
		}
	}
	if err := r.s.writeSectestVerification(ctx, tx, actor, r.t, c.RequirementID, c.ImpactID, "verified", note, r.at); err != nil {
		return err
	}
	r.touched[c.RequirementID] = true
	return nil
}

// summarize ordina i conteggi per applicazione e compone conteggi e messaggio dell'esito.
func (r *sectestRun) summarize() {
	res := r.res
	for _, c := range r.byApp {
		res.Applications = append(res.Applications, *c)
	}
	slices.SortFunc(res.Applications, func(a, b BulkApplicationCount) int { return strings.Compare(a.Application, b.Application) })
	reqs := map[string]bool{}
	for _, l := range res.Verified {
		reqs[l.Requirement] = true
	}
	res.Counts = map[string]int{"verified": len(res.Verified), "rejected": len(res.Rejected), "skipped": len(res.Skipped), "requirements": len(reqs)}
	res.Message = bulkVerifyMessage(r.lang, res, r.in.DryRun)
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

// sectestCells legge le celle da chiudere; salvo l'anteprima le blocca, perché le verifiche le riscrivono.
func sectestCells(ctx context.Context, tx pgx.Tx, dryRun bool, p reqsql.SectestCellsParams) ([]reqsql.SectestCellsRow, error) {
	q := reqsql.New(tx)
	if dryRun {
		return q.SectestCells(ctx, p)
	}
	rows, err := q.SectestCellsForUpdate(ctx, reqsql.SectestCellsForUpdateParams(p))
	out := make([]reqsql.SectestCellsRow, len(rows))
	for i, r := range rows {
		out[i] = reqsql.SectestCellsRow(r)
	}
	return out, err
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
	q := reqsql.New(tx)
	info, err := q.SectestInfo(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("ref", "", "test %q senza dati", ref)
	}
	if err != nil {
		return nil, err
	}
	t.kind, t.stage, t.apps = info.Kind, info.Stage, info.ApplicationIds
	t.outcome, t.project, t.external = sqlval.Deref(info.Outcome), sqlval.Deref(info.ProjectElementID), sqlval.Deref(info.ExternalRef)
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
	findings, err := q.SectestOpenFindings(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, f := range findings {
		t.findingsByReq[f.RequirementID] = append(t.findingsByReq[f.RequirementID], findingRef{f.Cve, f.ApplicationID})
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
	// Mappa di proposito: la firma è l'hash del JSON con le chiavi in ordine alfabetico, e quell'ordine non va cambiato.
	signed, _ := json.Marshal(map[string]any{"verification": id, "requirement": reqID, "impact": impID, "outcome": outcome,
		"method": "automatic", "collector": SectestCollector, "evidence": t.el.ID, "note": note, "verifier": actor.MemberID,
		"at": at.Format(time.RFC3339Nano)})
	sum := sha256.Sum256(signed)
	signature := hex.EncodeToString(sum[:])
	q := reqsql.New(tx)
	if err := q.InsertSectestVerification(ctx, reqsql.InsertSectestVerificationParams{ID: id, RequirementID: reqID, ImpactID: impID, Outcome: outcome,
		Collector: SectestCollector, Note: note, EvidenceElementID: t.el.ID, VerifiedBy: sqlval.OptionalString(actor.MemberID), VerifiedAt: at, Signature: signature}); err != nil {
		return err
	}
	if outcome == "verified" {
		return q.MarkCellVerified(ctx, reqsql.MarkCellVerifiedParams{RequirementID: reqID, ImpactID: impID,
			VerifiedBy: sqlval.OptionalString(actor.MemberID), VerifiedAt: at, VerificationID: id})
	}
	return q.MarkCellRejected(ctx, reqsql.MarkCellRejectedParams{RequirementID: reqID, ImpactID: impID, VerificationID: id})
}

// bulkVerifiedTrail: un solo audit con i conteggi e un'attività sul test e sul progetto.
func (s *Service) bulkVerifiedTrail(ctx context.Context, tx pgx.Tx, actor engine.Actor, t *sectestInfo, res *BulkResult, methods []string) error {
	payload := bulkVerifiedPayload{Test: t.el.Key, Verified: len(res.Verified), Rejected: len(res.Rejected), Skipped: len(res.Skipped),
		Requirements: res.Counts["requirements"], Methods: methods}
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
