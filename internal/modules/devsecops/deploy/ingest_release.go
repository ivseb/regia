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
	var envID string
	var prod bool
	if core.NormEnv(r.Environment) != "" {
		if envID, prod, err = ensureEnv(ctx, tx, r.Environment, st); err != nil {
			return nil, err
		}
	}
	at := r.At
	if at.IsZero() {
		at = s.NowUTC()
	}
	if r.IncludedKeys != nil {
		if len(*r.IncludedKeys) > 500 {
			return nil, engine.Invalid("included_keys", "massimo 500 elementi")
		}
		for i, k := range *r.IncludedKeys {
			k = strings.ToUpper(strings.TrimSpace(k))
			if k == "" || len(k) > 80 {
				return nil, engine.Invalid("included_keys", "chiave non valida")
			}
			(*r.IncludedKeys)[i] = k
		}
	}
	r.Version, r.Checks, r.At, r.CVEsAtRelease = version, checks, at.UTC(), normSummary(r.CVEsAtRelease)
	r.Environment = core.NormEnv(r.Environment)
	r.Service = contract.Service{Name: ref.Name}
	norm, _ := json.Marshal(r)
	sum := sha256.Sum256(norm)
	hash := hex.EncodeToString(sum[:])

	rc := &vulns.Receipt{Kind: "release", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Production: prod}
	where := "pubblicata"
	q := deploysql.New(tx)
	if envID != "" {
		if name, err := q.EnvironmentName(ctx, envID); err == nil {
			rc.Environment = name
		}
		where = "in " + rc.Environment
	}
	var existing, oldHash string
	var known, voided bool
	// Una versione sta in una riga sola finché si può: il primo rilascio che dice l'ambiente prende la
	// riga della versione pubblicata, e una pubblicazione non si aggiunge a un rilascio che l'ambiente
	// ce l'ha già (known: non c'è niente da cambiare).
	prev, err := q.ReleaseForIngest(ctx, deploysql.ReleaseForIngestParams{ServiceID: ref.ID, Version: version, EnvironmentID: core.IngestOptional(envID)})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		existing, oldHash, known, voided = prev.ID, prev.PayloadSha256, prev.Known, prev.Voided
	}
	// È uscita: non è più una candidata. Ciò che la candidata sapeva, e il rilascio non ripete, resta.
	if application {
		if err := s.publishCandidate(ctx, tx, ref.ID, &r); err != nil {
			return nil, err
		}
	}
	// Una registrazione annullata a mano (release_void.go) si riapre con un rilascio nuovo: non è «già ricevuto».
	if existing != "" && !voided && (oldHash == hash || known) {
		rc.ID, rc.Summary = existing, fmt.Sprintf("%s %s %s: già ricevuto, nessuna modifica", ref.Name, version, where)
		if cr, err := q.ReleaseChangeRequest(ctx, existing); err == nil {
			rc.Change, rc.Request = cr.Change, cr.Request
		}
		return rc, nil
	}
	changeID, requestID, err := s.EnsureChange(ctx, tx, actor, r.ChangeNumber, r.ChangeTitle, r.ChangeAliases, st)
	if err != nil {
		return nil, err
	}
	if err := markProvisional(ctx, tx, changeID, r.ChangeProvisional); err != nil {
		return nil, err
	}
	// Controlli del commit rilasciato: dal rilascio, altrimenti dall'ultimo esito del commit.
	checksSource := "release"
	if len(checks) == 0 {
		checksSource = ""
		if c := core.Clip(r.Commit, 80); c != "" {
			raw, err := q.LatestCheckRunChecks(ctx, deploysql.LatestCheckRunChecksParams{ServiceID: ref.ID, Commit: c})
			if err == nil {
				_ = json.Unmarshal(raw, &checks)
				checksSource = "check_run"
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
		}
	}
	rawChecks, _ := json.Marshal(checks)
	var cves []byte
	if r.CVEsAtRelease != nil {
		cves, _ = json.Marshal(r.CVEsAtRelease)
	}
	// received_by: il membro del token che ha inviato il rilascio (migrazione 0190).
	if existing == "" {
		existing = db.NewID()
		rc.Created = true
		err = q.InsertRelease(ctx, deploysql.InsertReleaseParams{ID: existing, ServiceID: ref.ID, EnvironmentID: core.IngestOptional(envID), Version: version,
			Commit: core.IngestOptional(core.Clip(r.Commit, 80)), Image: core.IngestOptional(core.Clip(r.Image, 500)), Digest: core.IngestOptional(core.Clip(r.Digest, 200)), ChangeID: core.IngestOptional(changeID),
			ChangeNumber: core.IngestOptional(plan.NormChange(r.ChangeNumber)), RequestedBy: core.IngestOptional(core.Clip(r.RequestedBy, 200)), ApprovedBy: core.IngestOptional(core.Clip(r.ApprovedBy, 200)),
			ApprovedAt: r.ApprovedAt, PullRequest: core.IngestOptional(vulns.CleanURL(r.PullRequest)), ReleaseUrl: core.IngestOptional(vulns.CleanURL(r.ReleaseURL)), ReleasedAt: r.At,
			CvesAtRelease: cves, Checks: rawChecks, ChecksSource: core.IngestOptional(checksSource), PayloadSha256: hash, ReceivedBy: core.IngestOptional(actor.MemberID)})
	} else {
		err = q.UpdateRelease(ctx, deploysql.UpdateReleaseParams{ID: existing, ServiceID: ref.ID, EnvironmentID: core.IngestOptional(envID), Version: version,
			Commit: core.IngestOptional(core.Clip(r.Commit, 80)), Image: core.IngestOptional(core.Clip(r.Image, 500)), Digest: core.IngestOptional(core.Clip(r.Digest, 200)), ChangeID: core.IngestOptional(changeID),
			ChangeNumber: core.IngestOptional(plan.NormChange(r.ChangeNumber)), RequestedBy: core.IngestOptional(core.Clip(r.RequestedBy, 200)), ApprovedBy: core.IngestOptional(core.Clip(r.ApprovedBy, 200)),
			ApprovedAt: r.ApprovedAt, PullRequest: core.IngestOptional(vulns.CleanURL(r.PullRequest)), ReleaseUrl: core.IngestOptional(vulns.CleanURL(r.ReleaseURL)), ReleasedAt: r.At,
			CvesAtRelease: cves, Checks: rawChecks, ChecksSource: core.IngestOptional(checksSource), PayloadSha256: hash, ReceivedBy: core.IngestOptional(actor.MemberID)})
	}
	if err != nil {
		return nil, err
	}
	var included []string
	if r.IncludedKeys != nil {
		included = *r.IncludedKeys
	}
	if err = q.SetReleaseIncludedKeys(ctx, deploysql.SetReleaseIncludedKeysParams{ID: existing, IncludedKeys: included}); err != nil {
		return nil, err
	}
	rc.ID, rc.Changed = existing, true
	if err := q.ReopenRelease(ctx, deploysql.ReopenReleaseParams{ID: existing, PlannedFor: r.PlannedFor}); err != nil {
		return nil, err
	}
	// Il rilascio pianificato con la stessa versione si aggancia (plans.go); se la pipeline non
	// dichiara il change, vale quello del piano.
	if err := s.MatchPlan(ctx, tx, actor, existing); err != nil {
		return nil, err
	}
	if changeID == "" {
		plan, err := q.ReleasePlanChange(ctx, existing)
		if err != nil {
			return nil, err
		}
		changeID, requestID = sqlval.Deref(plan.ChangeID), sqlval.Deref(plan.RequestElementID)
	}
	// Il rilascio in un ambiente è anche un deploy riuscito lì; una versione pubblicata no.
	if envID == "" {
		// niente deploy
	} else if err := q.UpsertReleaseDeployment(ctx, releaseDeployment(existing, envID, version, ref, r, changeID)); err != nil {
		return nil, err
	} else if err := markInstalled(ctx, tx, ref.ID, envID, r.At); err != nil {
		return nil, err
	}
	if err := s.RefreshFindings(ctx, tx, ref.ID); err != nil {
		return nil, err
	}
	if changeID != "" {
		// Il rilascio ora c'è: l'elemento del change può annotarne l'origine.
		if err := s.Eng.Emit(ctx, tx, plan.EventChange, changeID); err != nil {
			return nil, err
		}
	}
	if changeID != "" && envID != "" && prod {
		// Un rilascio riuscito in produzione porta il change in attuazione e in osservazione.
		if err := s.Eng.Emit(ctx, tx, plan.EventChangeInProduction, changeID); err != nil {
			return nil, err
		}
	}
	if changeID != "" {
		if cr, err := q.ChangeNumberAndRequest(ctx, changeID); err == nil {
			rc.Change, rc.Request = cr.Number, cr.Request
		}
		if requestID != "" {
			if err := engine.AddActivity(ctx, tx, requestID, actor.MemberID, "release", "devsecops",
				releaseActivityPayload{Service: ref.Name, Version: version, Environment: rc.Environment, Change: rc.Change}, nil); err != nil {
				return nil, err
			}
		}
	}
	if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.release", "release", existing, ReleaseAudit{Service: ref.ID, Environment: core.IngestOptional(envID),
		Change: changeID, Request: requestID, Created: rc.Created, Checks: len(checks)}); err != nil {
		return nil, err
	}
	// Requisiti da evidenza: i controlli in block superati senza eccezioni.
	if application && s.Req != nil && ref.AppID != "" {
		passed := evidenceKeys(checks, r.CVEsAtRelease)
		if len(passed) > 0 {
			note := fmt.Sprintf("Rilascio %s %s %s del %s: controlli in modalità block superati (%s).",
				ref.Name, version, where, r.At.Format("02/01/2006"), strings.Join(BlockPassed(checks), ", "))
			if rc.Change != "" {
				note += " Change " + rc.Change + "."
			}
			v, err := s.Req.VerifyFromEvidence(ctx, tx, actor, requirements.PipelineEvidence{ApplicationID: ref.AppID, RequestID: requestID,
				Checks: passed, Collector: "devsecops", Note: note, Links: []string{vulns.CleanURL(r.ReleaseURL), vulns.CleanURL(r.PullRequest)}, Ref: existing})
			if err != nil {
				return nil, err
			}
			rc.Verified = v
		}
	}
	// Evidenze automatiche dei controlli GRC mappati (gate_evidence.go).
	if application && ref.AppID != "" {
		if _, err := s.ReleaseEvidence(ctx, tx, actor, ref.AppID, existing, ref.Name, version, rc.Environment, prod, checks, r.At, r.ReleaseURL, rc.Change); err != nil {
			return nil, err
		}
	}
	rc.Summary = fmt.Sprintf("%s %s %s", ref.Name, version, where)
	if ref.AppID == "" {
		rc.Warnings = append(rc.Warnings, "servizio non associato a un'applicazione del catalogo: indicare service.application o associarlo da Configurazione → DevSecOps")
	}
	return rc, nil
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
