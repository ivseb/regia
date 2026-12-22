package release

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Identità rigorosa. Nessuna equivalenza fra etichette simili o prefissi di commit.
type ArtifactKey struct {
	Service string `json:"service"`
	Version string `json:"version"`
	Digest  string `json:"digest"`
	Commit  string `json:"commit"`
}

// ArtifactProofSummary conta le prove di un artefatto per esito; il CAB lo mostra accanto a ogni rilascio.
type ArtifactProofSummary struct {
	Valid    int        `json:"valid"`
	Review   int        `json:"review"`
	Missing  int        `json:"missing"`
	Blocked  int        `json:"blocked"`
	LatestID string     `json:"latest_id"`
	LatestAt *time.Time `json:"latest_at"`
}

// ArtifactProof è una prova registrata su un artefatto (test, qualità, sicurezza, SBOM, installazione).
// State (valid, review, blocked, waived, superseded, different) è calcolato dal server, non dichiarato.
type ArtifactProof struct {
	ID          string              `json:"id"`
	Kind        string              `json:"kind"`
	Source      string              `json:"source"`
	Reference   string              `json:"reference"`
	Outcome     string              `json:"outcome"`
	Digest      string              `json:"digest"`
	Commit      string              `json:"commit"`
	Phase       string              `json:"phase"`
	RuleVersion string              `json:"rule_version"`
	SpecHash    string              `json:"spec_hash"`
	Details     []string            `json:"details"`
	ObservedAt  time.Time           `json:"observed_at"`
	RecordedAt  time.Time           `json:"recorded_at"`
	Author      string              `json:"author"`
	State       string              `json:"state"`
	Exceptions  []ArtifactException `json:"exceptions,omitempty"`
}

// ArtifactException è la deroga con titolare e scadenza concessa a una prova API bloccante;
// Active vale solo finché ValidUntil non è passata.
type ArtifactException struct {
	ID         string    `json:"id"`
	Reason     string    `json:"reason"`
	Owner      string    `json:"owner"`
	DecidedBy  string    `json:"decided_by"`
	DecidedAt  time.Time `json:"decided_at"`
	ValidUntil time.Time `json:"valid_until"`
	Active     bool      `json:"active"`
}

// ArtifactView è la scheda delle prove di un artefatto con i tipi mancanti; i flag Can* dicono
// a chi legge se può valutare, aggiungere prove o dare deroghe.
type ArtifactView struct {
	Key         ArtifactKey          `json:"key"`
	Items       []ArtifactProof      `json:"items"`
	Summary     ArtifactProofSummary `json:"summary"`
	Missing     []string             `json:"missing"`
	CanEvaluate bool                 `json:"can_evaluate"`
	CanAdd      bool                 `json:"can_add"`
	CanWaive    bool                 `json:"can_waive"`
	Truncated   bool                 `json:"truncated"`
}

// ArtifactInput è una prova da registrare. Per le prove manuali la fonte deve citare esattamente
// versione, digest e commit dell'artefatto; per kind "api" Specification è valutata dal server.
type ArtifactInput struct {
	ArtifactKey
	Kind          string          `json:"kind"`
	Source        string          `json:"source"`
	Reference     string          `json:"reference"`
	Outcome       string          `json:"outcome"`
	ObservedAt    time.Time       `json:"observed_at"`
	SourceVersion string          `json:"source_version"`
	SourceDigest  string          `json:"source_digest"`
	SourceCommit  string          `json:"source_commit"`
	Phase         string          `json:"phase"`
	RuleVersion   string          `json:"rule_version"`
	Specification json.RawMessage `json:"specification"`
}

// ArtifactWaiver è la richiesta di deroga su una prova API bloccante: titolare, scadenza futura e motivazione.
type ArtifactWaiver struct {
	Proof  string    `json:"proof"`
	Owner  string    `json:"owner"`
	Reason string    `json:"reason"`
	Until  time.Time `json:"until"`
}

var proofKinds = []string{"test", "quality", "security", "sbom", "deployment"}
var proofPhases = []string{"design", "validation", "delivery"}

// invalidKeyField dice quale parte dell'identità dell'artefatto non è valida; vuoto se lo è tutta.
func invalidKeyField(key ArtifactKey) string {
	switch {
	case key.Version == "" || key.Version != strings.TrimSpace(key.Version) || len(key.Version) > 200:
		return "version"
	case len(key.Digest) > 256:
		return "digest"
	case len(key.Commit) > 160:
		return "commit"
	}
	return ""
}

// sourceMismatchField riceve, nell'ordine versione, digest, commit, quali identificativi della
// fonte non coincidono: con uno solo sbagliato indica il suo campo, con più d'uno resta la
// versione (il problema è l'insieme); nessuno sbagliato: stringa vuota.
func sourceMismatchField(mismatch []bool) string {
	fields := []string{"source_version", "source_digest", "source_commit"}
	field, n := "", 0
	for i, bad := range mismatch {
		if bad {
			field, n = fields[i], n+1
		}
	}
	if n > 1 {
		return "version"
	}
	return field
}

// Risolve le impronte dalla pubblicazione solo se univoche. Due immagini con la
// stessa etichetta richiedono una scelta esplicita, anche per la consultazione.
func bindArtifact(ctx context.Context, tx pgx.Tx, key ArtifactKey) (ArtifactKey, error) {
	if field := invalidKeyField(key); field != "" {
		return key, engine.InvalidValue(field, "identità dell'artefatto non valida")
	}
	q := releasesql.New(tx)
	id, err := q.ActiveServiceID(ctx, key.Service)
	if err == pgx.ErrNoRows {
		return key, engine.ErrNotFound
	} else if err != nil {
		return key, err
	}
	prints, err := q.ReleaseFingerprints(ctx, releasesql.ReleaseFingerprintsParams{ServiceID: id, Version: key.Version})
	if err != nil {
		return key, err
	}
	matches := 0
	x := key
	found := len(prints) > 0
	for _, f := range prints {
		if key.Digest != "" && key.Digest != f.Digest || key.Commit != "" && key.Commit != f.Commit {
			continue
		}
		x.Digest, x.Commit = f.Digest, f.Commit
		matches++
	}
	if found && matches != 1 {
		return key, engine.InvalidValue("version", "versione ambigua o impronte diverse dal rilascio, indica digest e commit esatti")
	}
	return x, nil
}

// artifactReadable risponde engine.ErrNotFound se il servizio è di un'applicazione riservata nascosta a chi
// legge. Un servizio che non esiste passa: lo dirà chi chiama.
func artifactReadable(ctx context.Context, tx pgx.Tx, service string) error {
	id, err := releasesql.New(tx).ActiveServiceID(ctx, service)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return core.ServiceReadable(ctx, tx, id)
}

// ArtifactSummary dà il riepilogo delle prove per l'identità esatta presa dalla riga del rilascio.
// Non controlla permessi: chi chiama ha già tolto i rilasci delle applicazioni che chi legge non vede.
func (s *Service) ArtifactSummary(ctx context.Context, tx pgx.Tx, serviceID, version, digest, commit string) (ArtifactProofSummary, error) {
	// CAB: l'identità proviene dalla riga del rilascio, mai da una versione vicina.
	view, err := s.proofsFor(ctx, tx, ArtifactKey{serviceID, version, digest, commit})
	return view.Summary, err
}

// ArtifactEvidence restituisce le prove di un artefatto a chi può leggere. Se versione, digest e commit
// non individuano un solo rilascio, risponde con errore invece di scegliere.
func (s *Service) ArtifactEvidence(ctx context.Context, tx pgx.Tx, a engine.Actor, key ArtifactKey) (ArtifactView, error) {
	if !a.Has(core.PermRead) {
		return ArtifactView{}, engine.ErrForbidden
	}
	if err := artifactReadable(ctx, tx, key.Service); err != nil {
		return ArtifactView{}, err
	}
	key, err := bindArtifact(ctx, tx, key)
	if err != nil {
		return ArtifactView{}, err
	}
	v, err := s.proofsFor(ctx, tx, key)
	v.CanEvaluate = vulns.CanSecure(a) || a.Has(rbac.ArchWrite)
	v.CanWaive = vulns.CanSecure(a)
	v.CanAdd = vulns.CanSecure(a) || a.Has(rbac.DevsecopsWrite)
	return v, err
}

func (s *Service) proofsFor(ctx context.Context, tx pgx.Tx, key ArtifactKey) (ArtifactView, error) {
	v := ArtifactView{Key: key, Items: []ArtifactProof{}, Missing: []string{}}
	// Le scansioni e la distinta dimostrano l'arrivo di un documento. Il loro
	// contenuto si valuta separatamente. Una scansione non attesta via libera.
	proofs, err := releasesql.New(tx).ArtifactProofs(ctx, releasesql.ArtifactProofsParams{ServiceID: key.Service, Version: key.Version})
	if err != nil {
		return v, err
	}
	var ids []string
	for _, r := range proofs {
		if len(v.Items) == 500 {
			v.Truncated = true
			break
		}
		v.Items = append(v.Items, ArtifactProof{ID: r.ID, Kind: r.Kind, Source: r.Source, Reference: r.Reference, Outcome: r.Outcome, Digest: r.Digest, Commit: r.CommitRef,
			Phase: r.Phase, RuleVersion: r.RuleVersion, SpecHash: r.SpecHash, Details: r.Details, ObservedAt: r.ObservedAt, RecordedAt: r.RecordedAt, Author: r.Author})
		if r.Kind == "api" {
			ids = append(ids, r.ID)
		}
	}
	now := s.NowUTC()
	if len(ids) > 0 {
		exceptions, err := releasesql.New(tx).ArtifactExceptions(ctx, ids)
		if err != nil {
			return v, err
		}
		by := map[string][]ArtifactException{}
		for _, e := range exceptions {
			by[e.ProofID] = append(by[e.ProofID], ArtifactException{ID: e.ID, Reason: e.Reason, Owner: e.Owner, DecidedBy: e.DecidedBy, DecidedAt: e.DecidedAt,
				ValidUntil: e.ValidUntil, Active: e.Active && now.Before(e.ValidUntil)})
		}
		for i := range v.Items {
			v.Items[i].Exceptions = by[v.Items[i].ID]
		}
	}
	summarizeArtifact(&v)
	return v, nil
}

// artifactSummarizer tiene lo stato del riepilogo mentre si scorrono le prove.
type artifactSummarizer struct {
	v          *ArtifactView
	seen       map[string]bool
	matched    map[string]bool
	spec       string
	priorCycle bool
}

func summarizeArtifact(v *ArtifactView) {
	z := &artifactSummarizer{v: v, seen: map[string]bool{}, matched: map[string]bool{}}
	for i := range v.Items {
		z.addProof(&v.Items[i])
	}
	z.finish()
}

func (z *artifactSummarizer) addProof(p *ArtifactProof) {
	v := z.v
	if p.Digest != v.Key.Digest || (p.Commit != "" && p.Commit != v.Key.Commit) || (p.Digest == "" && v.Key.Commit != "" && p.Commit == "") {
		p.State = "different"
		v.Summary.Review++
		return
	}
	slot, stream, ok := z.slotOf(p)
	if !ok {
		return
	}
	if z.seen[stream] {
		p.State = "superseded"
		return
	}
	z.seen[stream] = true
	z.matched[slot] = true
	if v.Summary.LatestID == "" {
		v.Summary.LatestID = p.ID
		t := p.ObservedAt
		v.Summary.LatestAt = &t
	}
	z.classify(p)
}

// slotOf dice in quale casella e flusso cade la prova; false se è già stata
// sostituita da un ciclo più recente della specifica.
func (z *artifactSummarizer) slotOf(p *ArtifactProof) (string, string, bool) {
	slot := p.Kind
	stream := p.Kind + "|" + p.Source
	if p.Kind == "api" {
		identity := p.SpecHash + "|" + p.RuleVersion
		if z.spec == "" {
			z.spec = identity
		}
		if z.priorCycle || z.spec != identity {
			z.priorCycle = true
			p.State = "superseded"
			return "", "", false
		}
		slot = p.Phase
		stream = slot
	}
	return slot, stream, true
}

func (z *artifactSummarizer) classify(p *ArtifactProof) {
	v := z.v
	switch {
	case p.Outcome == "failed" && len(p.Exceptions) > 0 && p.Exceptions[0].Active:
		p.State = "waived"
		v.Summary.Review++
	case p.Outcome == "failed":
		p.State = "blocked"
		v.Summary.Blocked++
	case p.Outcome == "warning":
		p.State = "review"
		v.Summary.Review++
	default:
		p.State = "valid"
		v.Summary.Valid++
	}
}

func (z *artifactSummarizer) finish() {
	v := z.v
	required := slices.Clone(proofKinds)
	if z.spec != "" {
		required = append(required, proofPhases...)
	}
	for _, kind := range required {
		if !z.matched[kind] {
			v.Missing = append(v.Missing, kind)
		}
	}
	v.Summary.Missing = len(v.Missing)
	if v.Truncated {
		v.Summary.Review++
	}
}

// La specifica non lascia Regia. Si conserva l'impronta del JSON canonico e
// l'esito riproducibile, mai il documento né i parametri delle operazioni.
func evaluateSpec(raw json.RawMessage, version, phase, rule string) (string, string, []string, error) {
	if !slices.Contains(proofPhases, phase) || !slices.Contains([]string{"1", "2"}, rule) || len(raw) == 0 || len(raw) > 256*1024 {
		return "", "", nil, engine.InvalidValue("specification", "indica fase, regola e specifica OpenAPI JSON entro 256 KiB")
	}
	var spec map[string]any
	if err := json.Unmarshal(raw, &spec); err != nil || spec == nil {
		return "", "", nil, engine.InvalidValue("specification", "serve una specifica JSON")
	}
	info, _ := spec["info"].(map[string]any)
	if info["version"] != version {
		return "", "", nil, engine.InvalidValue("version", "info.version è diversa dalla versione selezionata")
	}
	canonical, _ := json.Marshal(spec)
	hash := fmt.Sprintf("%x", sha256.Sum256(canonical))
	c := &specChecker{phase: phase, rule: rule, failures: []string{}}
	openapi, _ := spec["openapi"].(string)
	if !strings.HasPrefix(openapi, "3.") {
		c.add("format")
	}
	paths, _ := spec["paths"].(map[string]any)
	c.checkPaths(paths)
	slices.Sort(c.failures)
	result := "passed"
	if len(c.failures) > 0 {
		result = "warning"
		if rule == "2" {
			result = "failed"
		}
	}
	return hash, result, c.failures, nil
}

// specChecker raccoglie i codici di difetto trovati nella specifica.
type specChecker struct {
	phase, rule string
	failures    []string
}

func (c *specChecker) add(code string) {
	if !slices.Contains(c.failures, code) {
		c.failures = append(c.failures, code)
	}
}

func (c *specChecker) checkPaths(paths map[string]any) {
	ids := map[string]bool{}
	n := 0
	for path, entry := range paths {
		if !strings.HasPrefix(path, "/") {
			c.add("path")
		}
		methods, _ := entry.(map[string]any)
		for method, operation := range methods {
			if !slices.Contains([]string{"get", "post", "put", "patch", "delete", "options", "head", "trace"}, method) {
				continue
			}
			n++
			c.checkOperation(operation, ids)
		}
	}
	if n == 0 {
		c.add("paths")
	}
}

func (c *specChecker) checkOperation(operation any, ids map[string]bool) {
	op, _ := operation.(map[string]any)
	id, _ := op["operationId"].(string)
	if strings.TrimSpace(id) == "" || ids[id] {
		c.add("operation")
	}
	ids[id] = true
	if c.phase != "design" {
		responses, _ := op["responses"].(map[string]any)
		if len(responses) == 0 {
			c.add("responses")
		}
	}
	if c.rule == "2" && c.phase == "delivery" {
		summary, _ := op["summary"].(string)
		if strings.TrimSpace(summary) == "" {
			c.add("summary")
		}
	}
}

// AddArtifactProof registra una prova e la scrive nel registro di audit. Le prove API le inserisce solo
// chi cura la sicurezza o l'architettura; le altre anche chi scrive in DevSecOps.
func (s *Service) AddArtifactProof(ctx context.Context, tx pgx.Tx, a engine.Actor, in ArtifactInput) (string, error) {
	api := in.Kind == "api"
	if api && !vulns.CanSecure(a) && !a.Has(rbac.ArchWrite) || !api && !a.Has(rbac.DevsecopsWrite) && !vulns.CanSecure(a) {
		return "", engine.ErrForbidden
	}
	key, err := bindArtifact(ctx, tx, in.ArtifactKey)
	if err != nil {
		return "", err
	}
	if err := checkProofSource(&in, key); err != nil {
		return "", err
	}
	hash := ""
	details := []string{}
	if api {
		hash, details, err = s.evaluateAPIProof(ctx, tx, &in, key)
		if err != nil {
			return "", err
		}
	} else if err := s.checkManualProof(&in, key); err != nil {
		return "", err
	}
	id, err := releasesql.New(tx).InsertArtifactProof(ctx, releasesql.InsertArtifactProofParams{ServiceID: key.Service, Version: key.Version, Digest: key.Digest, CommitRef: key.Commit,
		Kind: in.Kind, Source: in.Source, Reference: in.Reference, Outcome: in.Outcome, Phase: in.Phase, RuleVersion: in.RuleVersion, SpecHash: hash, Details: details,
		AuthorID: sqlval.OptionalString(a.MemberID), ObservedAt: in.ObservedAt})
	if err != nil {
		return "", err
	}
	return id, releaseAuditPayload(ctx, tx, a, "devsecops.artifact_proof", "artifact_proof", id, artifactProofAudit{Service: key.Service, Version: key.Version, Kind: in.Kind, Rule: in.RuleVersion, Spec: hash, Outcome: in.Outcome})
}

// checkProofSource normalizza e controlla riferimento e identificativi della
// fonte, comuni a ogni tipo di prova.
func checkProofSource(in *ArtifactInput, key ArtifactKey) error {
	in.Reference = strings.TrimSpace(in.Reference)
	in.Source = strings.TrimSpace(in.Source)
	if len(in.Reference) < 3 || len(in.Reference) > 500 {
		return engine.InvalidValue("reference", "indica il riferimento alla prova originale")
	}
	if !vulns.ValidExternalRef(in.Reference) {
		return engine.InvalidValue("reference", "indica un collegamento HTTPS senza credenziali, parametri o frammenti")
	}
	mismatch := []bool{in.SourceVersion != "" && in.SourceVersion != key.Version,
		in.SourceDigest != "" && in.SourceDigest != key.Digest, in.SourceCommit != "" && in.SourceCommit != key.Commit}
	if field := sourceMismatchField(mismatch); field != "" {
		return engine.InvalidValue(field, "gli identificativi della fonte sono diversi da quelli selezionati")
	}
	return nil
}

func (s *Service) evaluateAPIProof(ctx context.Context, tx pgx.Tx, in *ArtifactInput, key ArtifactKey) (string, []string, error) {
	if err := core.Lock(ctx, tx, "api-proof/"+key.Service+"/"+key.Version); err != nil {
		return "", []string{}, err
	}
	in.Source = "OpenAPI"
	in.ObservedAt = s.NowUTC()
	hash, outcome, details, err := evaluateSpec(in.Specification, key.Version, in.Phase, in.RuleVersion)
	in.Outcome = outcome
	return hash, details, err
}

func (s *Service) checkManualProof(in *ArtifactInput, key ArtifactKey) error {
	if !slices.Contains(proofKinds, in.Kind) || !slices.Contains([]string{"passed", "warning", "failed"}, in.Outcome) || len(in.Source) < 1 || len(in.Source) > 120 || in.ObservedAt.IsZero() || in.ObservedAt.After(s.NowUTC().Add(time.Minute)) {
		return engine.InvalidValue("source", "indica tipo, fonte, esito e data della prova")
	}
	mismatch := []bool{in.SourceVersion != key.Version, in.SourceDigest != key.Digest, in.SourceCommit != key.Commit}
	if field := sourceMismatchField(mismatch); field != "" {
		return engine.InvalidValue(field, "la fonte deve indicare esattamente versione, digest e commit dell'artefatto")
	}
	in.Phase, in.RuleVersion = "", ""
	return nil
}

// WaiveArtifact concede una deroga a una prova API bloccante e la scrive nel registro di audit. La può
// dare solo chi cura la sicurezza; se l'artefatto nel frattempo è cambiato, va ripetuta la verifica.
func (s *Service) WaiveArtifact(ctx context.Context, tx pgx.Tx, a engine.Actor, in ArtifactWaiver) (string, error) {
	if !vulns.CanSecure(a) {
		return "", engine.ErrForbidden
	}
	in.Reason = strings.TrimSpace(in.Reason)
	now := s.NowUTC()
	if len(in.Reason) < 5 || len(in.Reason) > 1000 || !in.Until.After(now) || in.Owner == "" {
		return "", engine.InvalidValue("reason", "indica titolare, scadenza futura e motivazione")
	}
	id := db.NewID()
	row, err := releasesql.New(tx).ApiProofKey(ctx, in.Proof)
	if err == pgx.ErrNoRows {
		return "", engine.InvalidValue("proof", "prova non disponibile")
	}
	if err != nil {
		return "", err
	}
	current := ArtifactKey{Service: row.Service, Version: row.Version, Digest: row.Digest, Commit: row.CommitRef}
	if err := core.Lock(ctx, tx, "api-proof/"+current.Service+"/"+current.Version); err != nil {
		return "", err
	}
	resolved, err := bindArtifact(ctx, tx, current)
	if err != nil {
		return "", err
	}
	if resolved != current {
		return "", engine.InvalidValue("proof", "l'artefatto è cambiato, ripeti la verifica")
	}
	created, err := releasesql.New(tx).InsertApiException(ctx, releasesql.InsertApiExceptionParams{ID: id, Reason: in.Reason, ValidUntil: in.Until,
		DecidedBy: sqlval.OptionalString(a.MemberID), Now: now, Owner: in.Owner, Proof: in.Proof})
	if err != nil {
		return "", err
	}
	if created != 1 {
		return "", engine.InvalidValue("proof", "serve una prova API bloccante corrente, senza deroga attiva, e un titolare attivo")
	}
	authority := rbac.DevsecopsVuln
	if a.Has(rbac.TenantAdmin) {
		authority = rbac.TenantAdmin
	}
	return id, releaseAuditPayload(ctx, tx, a, "devsecops.api_exception", "artifact_proof", in.Proof, artifactExceptionAudit{Exception: id, Owner: in.Owner, Until: in.Until, Authority: authority})
}

// ServiceExposure mostra l'ultima installazione riuscita per ambiente, compresa
// la versione che ha eventualmente sostituito quella selezionata. Un rapporto
// di un'immagine con digest diverso non può attestare l'installazione.
type ServiceExposure struct {
	Environment string   `json:"environment"`
	Version     string   `json:"version"`
	Digest      string   `json:"digest"`
	Reports     int      `json:"reports"`
	Fresh       int      `json:"fresh"`
	CVEs        []string `json:"cves"`
	Total       int      `json:"total"`
}

// ServiceExposures elenca per ambiente l'ultima installazione riuscita dell'applicazione con le CVE
// dei rapporti recenti. Serve il permesso di lettura delle vulnerabilità.
func (s *Service) ServiceExposures(ctx context.Context, tx pgx.Tx, a engine.Actor, service string) ([]ServiceExposure, error) {
	if !a.Has(core.PermRead) || !a.Has(rbac.VulnRead) {
		return nil, engine.ErrForbidden
	}
	if err := artifactReadable(ctx, tx, service); err != nil {
		return nil, err
	}
	now := s.NowUTC()
	rows, err := releasesql.New(tx).ServiceExposures(ctx, releasesql.ServiceExposuresParams{Service: service, FreshFrom: now.Add(-metrics.ScanFreshDays * 24 * time.Hour), FreshTo: now})
	if err != nil {
		return nil, err
	}
	out := make([]ServiceExposure, len(rows))
	for i, r := range rows {
		out[i] = ServiceExposure{Environment: r.Name, Version: r.Version, Digest: r.Digest, Reports: int(r.Reports), Fresh: int(r.Fresh), CVEs: r.Cves, Total: int(r.Total)}
	}
	return out, nil
}
