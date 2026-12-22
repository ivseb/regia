package deploy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/modules/requirements"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// IngestRelease salva un rilascio (uno per servizio, ambiente e versione), crea il suo
// deploy, collega il change alla richiesta e verifica i requisiti da evidenza. Senza ambiente è
// una versione pubblicata: niente deploy, perché nessuno ha detto dove gira.
func (s *Service) IngestRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, r contract.Release) error {
	_, err := s.ReceiveRelease(ctx, tx, actor, r)
	return err
}

// ReceiveRelease salva un rilascio come IngestRelease e restituisce anche il riepilogo per
// la risposta dell'API di push.
func (s *Service) ReceiveRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, r contract.Release) (*vulns.Receipt, error) {
	return s.IngestReleaseAs(ctx, tx, actor, r, false)
}

// IngestReleaseAs è l'ingest del rilascio; manual: lo registra a mano il release manager (plans_manual.go),
// quindi un servizio nuovo nasce dall'interfaccia e non risulta visto da una pipeline.
func (s *Service) IngestReleaseAs(ctx context.Context, tx pgx.Tx, actor engine.Actor, r contract.Release, manual bool) (*vulns.Receipt, error) {
	version := core.Clip(r.Version, 200)
	if version == "" {
		return nil, engine.Required("version", "serve la versione rilasciata")
	}
	checks, err := vulns.NormChecks(r.Checks)
	if err != nil {
		return nil, err
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	source, touch := "pipeline", true
	if manual {
		source, touch = "manual", false
	}
	ref, err := s.EnsureService(ctx, tx, actor, r.Service, source, touch)
	if err != nil {
		return nil, err
	}
	application, err := validatePublication(ctx, tx, ref.Name, r, manual)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/rel/"+ref.ID); err != nil {
		return nil, err
	}
	switch r.State = strings.ToLower(strings.TrimSpace(r.State)); r.State {
	case "", "published":
		r.State = ""
	case "candidate", "approved", "withdrawn":
		return s.ingestCandidate(ctx, tx, actor, ref, r, version, checks, st)
	default:
		return nil, engine.InvalidValue("state", "stato non ammesso (candidate, approved, published, withdrawn)")
	}
	in := &releaseIngest{s: s, actor: actor, ref: ref, r: r, version: version, checks: checks, st: st, application: application}
	if err := in.prepare(ctx, tx); err != nil {
		return nil, err
	}
	// È uscita: non è più una candidata. Ciò che la candidata sapeva, e il rilascio non ripete, resta.
	if application {
		if err := s.publishCandidate(ctx, tx, ref.ID, &in.r); err != nil {
			return nil, err
		}
	}
	if in.alreadyReceived(ctx, tx) {
		return in.rc, nil
	}
	if err := in.resolveChange(ctx, tx); err != nil {
		return nil, err
	}
	if err := in.save(ctx, tx); err != nil {
		return nil, err
	}
	if err := in.recordDeploy(ctx, tx); err != nil {
		return nil, err
	}
	if err := in.verifyEvidence(ctx, tx); err != nil {
		return nil, err
	}
	in.rc.Summary = fmt.Sprintf("%s %s %s", ref.Name, version, in.where)
	if ref.AppID == "" {
		in.rc.Warnings = append(in.rc.Warnings, "servizio non associato a un'applicazione del catalogo: indicare service.application o associarlo da Configurazione → DevSecOps")
	}
	return in.rc, nil
}

// releaseIngest tiene i valori che i passi dell'ingest di un rilascio pubblicato si passano.
type releaseIngest struct {
	s           *Service
	actor       engine.Actor
	ref         vulns.SvcRef
	r           contract.Release
	version     string
	checks      []contract.CheckResult
	st          core.Settings
	application bool

	envID        string
	prod         bool
	hash         string
	rc           *vulns.Receipt
	where        string
	existing     string
	oldHash      string
	known        bool
	voided       bool
	changeID     string
	requestID    string
	checksSource string
}

// prepare risolve l'ambiente, normalizza il rilascio e cerca quello già registrato.
func (in *releaseIngest) prepare(ctx context.Context, tx pgx.Tx) error {
	if err := in.environment(ctx, tx); err != nil {
		return err
	}
	if err := in.normalize(); err != nil {
		return err
	}
	return in.lookup(ctx, tx)
}

// environment risolve l'ambiente del rilascio; senza ambiente è una versione pubblicata.
func (in *releaseIngest) environment(ctx context.Context, tx pgx.Tx) error {
	if core.NormEnv(in.r.Environment) == "" {
		return nil
	}
	var err error
	in.envID, in.prod, err = ensureEnv(ctx, tx, in.r.Environment, in.st)
	return err
}

// normalize porta il rilascio in forma canonica e ne calcola l'impronta per riconoscere i reinvii.
func (in *releaseIngest) normalize() error {
	r := &in.r
	at := r.At
	if at.IsZero() {
		at = in.s.NowUTC()
	}
	if r.IncludedKeys != nil {
		if len(*r.IncludedKeys) > 500 {
			return engine.Invalid("included_keys", "massimo 500 elementi")
		}
		for i, k := range *r.IncludedKeys {
			k = strings.ToUpper(strings.TrimSpace(k))
			if k == "" || len(k) > 80 {
				return engine.Invalid("included_keys", "chiave non valida")
			}
			(*r.IncludedKeys)[i] = k
		}
	}
	r.Version, r.Checks, r.At, r.CVEsAtRelease = in.version, in.checks, at.UTC(), normSummary(r.CVEsAtRelease)
	r.Environment = core.NormEnv(r.Environment)
	r.Service = contract.Service{Name: in.ref.Name}
	norm, _ := json.Marshal(*r)
	sum := sha256.Sum256(norm)
	in.hash = hex.EncodeToString(sum[:])
	return nil
}

// lookup prepara la ricevuta e cerca il rilascio già registrato per servizio, versione e ambiente.
func (in *releaseIngest) lookup(ctx context.Context, tx pgx.Tx) error {
	ref := in.ref
	in.rc = &vulns.Receipt{Kind: "release", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Production: in.prod}
	in.where = "pubblicata"
	q := deploysql.New(tx)
	if in.envID != "" {
		if name, err := q.EnvironmentName(ctx, in.envID); err == nil {
			in.rc.Environment = name
		}
		in.where = "in " + in.rc.Environment
	}
	// Una versione sta in una riga sola finché si può: il primo rilascio che dice l'ambiente prende la
	// riga della versione pubblicata, e una pubblicazione non si aggiunge a un rilascio che l'ambiente
	// ce l'ha già (known: non c'è niente da cambiare).
	prev, err := q.ReleaseForIngest(ctx, deploysql.ReleaseForIngestParams{ServiceID: ref.ID, Version: in.version, EnvironmentID: core.IngestOptional(in.envID)})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err == nil {
		in.existing, in.oldHash, in.known, in.voided = prev.ID, prev.PayloadSha256, prev.Known, prev.Voided
	}
	return nil
}

// alreadyReceived completa la ricevuta se il rilascio è già registrato e identico.
func (in *releaseIngest) alreadyReceived(ctx context.Context, tx pgx.Tx) bool {
	// Una registrazione annullata a mano (release_void.go) si riapre con un rilascio nuovo: non è «già ricevuto».
	if in.existing == "" || in.voided || (in.oldHash != in.hash && !in.known) {
		return false
	}
	rc := in.rc
	rc.ID, rc.Summary = in.existing, fmt.Sprintf("%s %s %s: già ricevuto, nessuna modifica", in.ref.Name, in.version, in.where)
	if cr, err := deploysql.New(tx).ReleaseChangeRequest(ctx, in.existing); err == nil {
		rc.Change, rc.Request = cr.Change, cr.Request
	}
	return true
}

// resolveChange trova o crea il change del rilascio e stabilisce da dove vengono i controlli.
func (in *releaseIngest) resolveChange(ctx context.Context, tx pgx.Tx) error {
	r := in.r
	changeID, requestID, err := in.s.EnsureChange(ctx, tx, in.actor, r.ChangeNumber, r.ChangeTitle, r.ChangeAliases, in.st)
	if err != nil {
		return err
	}
	in.changeID, in.requestID = changeID, requestID
	if err := markProvisional(ctx, tx, changeID, r.ChangeProvisional); err != nil {
		return err
	}
	// Controlli del commit rilasciato: dal rilascio, altrimenti dall'ultimo esito del commit.
	in.checksSource = "release"
	if len(in.checks) == 0 {
		in.checksSource = ""
		if c := core.Clip(r.Commit, 80); c != "" {
			raw, err := deploysql.New(tx).LatestCheckRunChecks(ctx, deploysql.LatestCheckRunChecksParams{ServiceID: in.ref.ID, Commit: c})
			if err == nil {
				_ = json.Unmarshal(raw, &in.checks)
				in.checksSource = "check_run"
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
	}
	return nil
}

// save scrive il rilascio (nuovo o aggiornato), le chiavi incluse, la riapertura e l'aggancio al piano.
func (in *releaseIngest) save(ctx context.Context, tx pgx.Tx) error {
	q := deploysql.New(tx)
	r, ref, version, envID := in.r, in.ref, in.version, in.envID
	rawChecks, _ := json.Marshal(in.checks)
	var cves []byte
	if r.CVEsAtRelease != nil {
		cves, _ = json.Marshal(r.CVEsAtRelease)
	}
	var err error
	// received_by: il membro del token che ha inviato il rilascio (migrazione 0190).
	if in.existing == "" {
		in.existing = db.NewID()
		in.rc.Created = true
		err = q.InsertRelease(ctx, deploysql.InsertReleaseParams{ID: in.existing, ServiceID: ref.ID, EnvironmentID: core.IngestOptional(envID), Version: version,
			Commit: core.IngestOptional(core.Clip(r.Commit, 80)), Image: core.IngestOptional(core.Clip(r.Image, 500)), Digest: core.IngestOptional(core.Clip(r.Digest, 200)), ChangeID: core.IngestOptional(in.changeID),
			ChangeNumber: core.IngestOptional(plan.NormChange(r.ChangeNumber)), RequestedBy: core.IngestOptional(core.Clip(r.RequestedBy, 200)), ApprovedBy: core.IngestOptional(core.Clip(r.ApprovedBy, 200)),
			ApprovedAt: r.ApprovedAt, PullRequest: core.IngestOptional(vulns.CleanURL(r.PullRequest)), ReleaseUrl: core.IngestOptional(vulns.CleanURL(r.ReleaseURL)), ReleasedAt: r.At,
			CvesAtRelease: cves, Checks: rawChecks, ChecksSource: core.IngestOptional(in.checksSource), PayloadSha256: in.hash, ReceivedBy: core.IngestOptional(in.actor.MemberID)})
	} else {
		err = q.UpdateRelease(ctx, deploysql.UpdateReleaseParams{ID: in.existing, ServiceID: ref.ID, EnvironmentID: core.IngestOptional(envID), Version: version,
			Commit: core.IngestOptional(core.Clip(r.Commit, 80)), Image: core.IngestOptional(core.Clip(r.Image, 500)), Digest: core.IngestOptional(core.Clip(r.Digest, 200)), ChangeID: core.IngestOptional(in.changeID),
			ChangeNumber: core.IngestOptional(plan.NormChange(r.ChangeNumber)), RequestedBy: core.IngestOptional(core.Clip(r.RequestedBy, 200)), ApprovedBy: core.IngestOptional(core.Clip(r.ApprovedBy, 200)),
			ApprovedAt: r.ApprovedAt, PullRequest: core.IngestOptional(vulns.CleanURL(r.PullRequest)), ReleaseUrl: core.IngestOptional(vulns.CleanURL(r.ReleaseURL)), ReleasedAt: r.At,
			CvesAtRelease: cves, Checks: rawChecks, ChecksSource: core.IngestOptional(in.checksSource), PayloadSha256: in.hash, ReceivedBy: core.IngestOptional(in.actor.MemberID)})
	}
	if err != nil {
		return err
	}
	var included []string
	if r.IncludedKeys != nil {
		included = *r.IncludedKeys
	}
	if err = q.SetReleaseIncludedKeys(ctx, deploysql.SetReleaseIncludedKeysParams{ID: in.existing, IncludedKeys: included}); err != nil {
		return err
	}
	in.rc.ID, in.rc.Changed = in.existing, true
	if err := q.ReopenRelease(ctx, deploysql.ReopenReleaseParams{ID: in.existing, PlannedFor: r.PlannedFor}); err != nil {
		return err
	}
	// Il rilascio pianificato con la stessa versione si aggancia (plans.go); se la pipeline non
	// dichiara il change, vale quello del piano.
	if err := in.s.MatchPlan(ctx, tx, in.actor, in.existing); err != nil {
		return err
	}
	if in.changeID == "" {
		pl, err := q.ReleasePlanChange(ctx, in.existing)
		if err != nil {
			return err
		}
		in.changeID, in.requestID = sqlval.Deref(pl.ChangeID), sqlval.Deref(pl.RequestElementID)
	}
	return nil
}

// recordDeploy registra il deploy dell'ambiente, aggiorna i rilievi, emette gli eventi del change
// e scrive l'attività sulla richiesta e il registro di audit.
func (in *releaseIngest) recordDeploy(ctx context.Context, tx pgx.Tx) error {
	q := deploysql.New(tx)
	s, ref, r, existing, envID, changeID, requestID, rc := in.s, in.ref, in.r, in.existing, in.envID, in.changeID, in.requestID, in.rc
	// Il rilascio in un ambiente è anche un deploy riuscito lì; una versione pubblicata no.
	if envID == "" {
		// niente deploy
	} else if err := q.UpsertReleaseDeployment(ctx, releaseDeployment(existing, envID, in.version, ref, r, changeID)); err != nil {
		return err
	} else if err := markInstalled(ctx, tx, ref.ID, envID, r.At); err != nil {
		return err
	}
	if err := s.RefreshFindings(ctx, tx, ref.ID); err != nil {
		return err
	}
	if changeID != "" {
		// Il rilascio ora c'è: l'elemento del change può annotarne l'origine.
		if err := s.Eng.Emit(ctx, tx, plan.EventChange, changeID); err != nil {
			return err
		}
	}
	if changeID != "" && envID != "" && in.prod {
		// Un rilascio riuscito in produzione porta il change in attuazione e in osservazione.
		if err := s.Eng.Emit(ctx, tx, plan.EventChangeInProduction, changeID); err != nil {
			return err
		}
	}
	if changeID != "" {
		if cr, err := q.ChangeNumberAndRequest(ctx, changeID); err == nil {
			rc.Change, rc.Request = cr.Number, cr.Request
		}
		if requestID != "" {
			if err := engine.AddActivity(ctx, tx, requestID, in.actor.MemberID, "release", "devsecops",
				releaseActivityPayload{Service: ref.Name, Version: in.version, Environment: rc.Environment, Change: rc.Change}, nil); err != nil {
				return err
			}
		}
	}
	return core.AuditDeployPayload(ctx, tx, in.actor, "devsecops.release", "release", existing, ReleaseAudit{Service: ref.ID, Environment: core.IngestOptional(envID),
		Change: changeID, Request: requestID, Created: rc.Created, Checks: len(in.checks)})
}

// verifyEvidence verifica i requisiti dalle evidenze del rilascio e registra quelle dei controlli GRC mappati.
func (in *releaseIngest) verifyEvidence(ctx context.Context, tx pgx.Tx) error {
	s, ref, r, rc, checks, application := in.s, in.ref, in.r, in.rc, in.checks, in.application
	// Requisiti da evidenza: i controlli in block superati senza eccezioni.
	if application && s.Req != nil && ref.AppID != "" {
		passed := evidenceKeys(checks, r.CVEsAtRelease)
		if len(passed) > 0 {
			note := fmt.Sprintf("Rilascio %s %s %s del %s: controlli in modalità block superati (%s).",
				ref.Name, in.version, in.where, r.At.Format("02/01/2006"), strings.Join(BlockPassed(checks), ", "))
			if rc.Change != "" {
				note += " Change " + rc.Change + "."
			}
			v, err := s.Req.VerifyFromEvidence(ctx, tx, in.actor, requirements.PipelineEvidence{ApplicationID: ref.AppID, RequestID: in.requestID,
				Checks: passed, Collector: "devsecops", Note: note, Links: []string{vulns.CleanURL(r.ReleaseURL), vulns.CleanURL(r.PullRequest)}, Ref: in.existing})
			if err != nil {
				return err
			}
			rc.Verified = v
		}
	}
	// Evidenze automatiche dei controlli GRC mappati (gate_evidence.go).
	if application && ref.AppID != "" {
		if _, err := s.ReleaseEvidence(ctx, tx, in.actor, ref.AppID, in.existing, ref.Name, in.version, rc.Environment, in.prod, checks, r.At, r.ReleaseURL, rc.Change); err != nil {
			return err
		}
	}
	return nil
}

// releaseDeployment è il deploy riuscito che un rilascio in un ambiente porta con sé.
func releaseDeployment(releaseID, envID, version string, ref vulns.SvcRef, r contract.Release, changeID string) deploysql.UpsertReleaseDeploymentParams {
	extRef := "release:" + releaseID
	return deploysql.UpsertReleaseDeploymentParams{ID: db.NewID(), ApplicationID: core.IngestOptional(ref.AppID), EnvironmentID: envID, Version: version, At: r.At,
		ExternalRef: &extRef, ServiceID: &ref.ID, Digest: core.IngestOptional(core.Clip(r.Digest, 200)), ReleaseID: &releaseID, ChangeID: core.IngestOptional(changeID),
		RequestedBy: core.IngestOptional(core.Clip(r.RequestedBy, 200)), ApprovedBy: core.IngestOptional(core.Clip(r.ApprovedBy, 200)), ApprovedAt: r.ApprovedAt}
}

// cveChecks sono i controlli delle dipendenze e dell'immagine: per l'evidenza vogliono anche
// zero CVE critiche o alte correggibili al rilascio, se il rilascio le dichiara.
var cveChecks = map[string]bool{"cves": true, "cve": true, "sca": true, "dependencies": true, "vulnerabilities": true, "image": true}

// checkAliases: chiavi dei cataloghi di requisiti che corrispondono a un controllo della
// pipeline (il catalogo di partenza usa secret_scan e sca_block).
var checkAliases = map[string][]string{
	"secrets": {"secret_scan", "secret-scan", "gitleaks"},
	"cves":    {"sca_block", "sca"}, "sca": {"sca_block"}, "dependencies": {"sca_block"},
}

// BlockPassed elenca i nomi dei controlli in modalità «block» superati e non saltati: sono
// quelli che valgono come evidenza dei requisiti del rilascio.
func BlockPassed(checks []contract.CheckResult) []string {
	out := []string{}
	for _, c := range checks {
		if c.Mode == "block" && c.Outcome == "passed" && c.Skip == nil {
			out = append(out, c.Name)
		}
	}
	return out
}

// evidenceKeys sono le chiavi di controllo che il rilascio soddisfa: nome, "release.<nome>"
// e gli alias del catalogo.
func evidenceKeys(checks []contract.CheckResult, cves *contract.VulnSummary) []string {
	keys := []string{}
	add := func(k string) {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	for _, name := range BlockPassed(checks) {
		if cveChecks[name] && cves != nil && cves.FixableCritical+cves.FixableHigh > 0 {
			continue
		}
		add(name)
		add("release." + name)
		for _, a := range checkAliases[name] {
			add(a)
		}
	}
	return keys
}
