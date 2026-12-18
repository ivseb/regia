package devsecops

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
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
type ArtifactProofSummary struct {
	Valid    int        `json:"valid"`
	Review   int        `json:"review"`
	Missing  int        `json:"missing"`
	Blocked  int        `json:"blocked"`
	LatestID string     `json:"latest_id"`
	LatestAt *time.Time `json:"latest_at"`
}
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
type ArtifactException struct {
	ID         string    `json:"id"`
	Reason     string    `json:"reason"`
	Owner      string    `json:"owner"`
	DecidedBy  string    `json:"decided_by"`
	DecidedAt  time.Time `json:"decided_at"`
	ValidUntil time.Time `json:"valid_until"`
	Active     bool      `json:"active"`
}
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
type ArtifactWaiver struct {
	Proof  string    `json:"proof"`
	Owner  string    `json:"owner"`
	Reason string    `json:"reason"`
	Until  time.Time `json:"until"`
}

var proofKinds = []string{"test", "quality", "security", "sbom", "deployment"}
var proofPhases = []string{"design", "validation", "delivery"}

// Risolve le impronte dalla pubblicazione solo se univoche. Due immagini con la
// stessa etichetta richiedono una scelta esplicita, anche per la consultazione.
func bindArtifact(ctx context.Context, tx pgx.Tx, key ArtifactKey) (ArtifactKey, error) {
	if key.Version == "" || key.Version != strings.TrimSpace(key.Version) || len(key.Version) > 200 || len(key.Digest) > 256 || len(key.Commit) > 160 {
		return key, engine.InvalidValue("version", "identità dell'artefatto non valida")
	}
	var id string
	if err := tx.QueryRow(ctx, `select id::text from services where id::text=$1 and archived_at is null`, key.Service).Scan(&id); err == pgx.ErrNoRows {
		return key, engine.ErrNotFound
	} else if err != nil {
		return key, err
	}
	rows, err := tx.Query(ctx, `select distinct coalesce(digest,''),coalesce(commit,'') from releases where service_id=$1 and version=$2 and withdrawn_at is null`, id, key.Version)
	if err != nil {
		return key, err
	}
	matches := 0
	x := key
	found := false
	var digest, commit string
	_, err = pgx.ForEachRow(rows, []any{&digest, &commit}, func() error {
		found = true
		if key.Digest != "" && key.Digest != digest || key.Commit != "" && key.Commit != commit {
			return nil
		}
		x.Digest, x.Commit = digest, commit
		matches++
		return nil
	})
	if err != nil {
		return key, err
	}
	if found && matches != 1 {
		return key, engine.InvalidValue("version", "versione ambigua o impronte diverse dal rilascio, indica digest e commit esatti")
	}
	return x, nil
}

func (s *Service) ArtifactSummary(ctx context.Context, tx pgx.Tx, serviceID, version, digest, commit string) (ArtifactProofSummary, error) {
	// CAB: l'identità proviene dalla riga del rilascio, mai da una versione vicina.
	view, err := s.proofsFor(ctx, tx, ArtifactKey{serviceID, version, digest, commit})
	return view.Summary, err
}

func (s *Service) ArtifactEvidence(ctx context.Context, tx pgx.Tx, a engine.Actor, key ArtifactKey) (ArtifactView, error) {
	if !a.Has(PermRead) {
		return ArtifactView{}, engine.ErrForbidden
	}
	key, err := bindArtifact(ctx, tx, key)
	if err != nil {
		return ArtifactView{}, err
	}
	v, err := s.proofsFor(ctx, tx, key)
	v.CanEvaluate = canSecure(a) || a.Has(rbac.ArchWrite)
	v.CanWaive = canSecure(a)
	v.CanAdd = canSecure(a) || a.Has(rbac.DevsecopsWrite)
	return v, err
}

func (s *Service) proofsFor(ctx context.Context, tx pgx.Tx, key ArtifactKey) (ArtifactView, error) {
	v := ArtifactView{Key: key, Items: []ArtifactProof{}, Missing: []string{}}
	// Le scansioni e la distinta dimostrano l'arrivo di un documento. Il loro
	// contenuto si valuta separatamente. Una scansione non attesta via libera.
	rows, err := tx.Query(ctx, `
 with all_proofs as (
 select p.id::text,p.kind,p.source,p.reference,p.outcome,p.digest,p.commit_ref,p.phase,p.rule_version,p.spec_hash,p.details,p.observed_at,p.recorded_at,coalesce(m.display_name,'') as author
 from artifact_proofs p left join members m on m.tenant_id=p.tenant_id and m.id=p.author_id where p.service_id=$1 and p.version=$2
 union all select id::text,'security',scanner,id::text,'received',digest,coalesce(commit,''),'','','','{}'::text[],scanned_at,received_at,'' from vuln_reports where service_id=$1 and version=$2
 union all select id::text,'sbom',format,document_sha256,'received',digest,'','','','','{}'::text[],received_at,received_at,'' from sboms where service_id=$1 and version=$2
 union all select d.id::text,'deployment',e.name,d.id::text,case d.status when 'succeeded' then 'passed' when 'failed' then 'failed' else 'warning' end,coalesce(d.digest,''),'','','','','{}'::text[],d.started_at,d.started_at,''
 from deployments_live d join environments e on d.tenant_id=e.tenant_id and d.environment_id=e.id where d.service_id=$1 and d.version=$2 and not e.ignored and not e.temporary)
 select * from all_proofs order by observed_at desc,recorded_at desc,id desc limit 501`, key.Service, key.Version)
	if err != nil {
		return v, err
	}
	var p ArtifactProof
	var ids []string
	_, err = pgx.ForEachRow(rows, []any{&p.ID, &p.Kind, &p.Source, &p.Reference, &p.Outcome, &p.Digest, &p.Commit, &p.Phase, &p.RuleVersion, &p.SpecHash, &p.Details, &p.ObservedAt, &p.RecordedAt, &p.Author}, func() error {
		if len(v.Items) == 500 {
			v.Truncated = true
			return nil
		}
		v.Items = append(v.Items, p)
		if p.Kind == "api" {
			ids = append(ids, p.ID)
		}
		return nil
	})
	if err != nil {
		return v, err
	}
	now := s.now()
	if len(ids) > 0 {
		rows, err = tx.Query(ctx, `select x.proof_id::text,x.id::text,x.reason,coalesce(m.display_name,''),coalesce(a.display_name,''),x.decided_at,x.valid_until,coalesce(m.status='active',false)
  from artifact_api_exceptions x left join members m on x.tenant_id=m.tenant_id and x.owner_id=m.id
  left join members a on x.tenant_id=a.tenant_id and x.decided_by=a.id where x.proof_id=any($1::uuid[]) order by x.decided_at desc`, ids)
		if err != nil {
			return v, err
		}
		var pid string
		var e ArtifactException
		by := map[string][]ArtifactException{}
		_, err = pgx.ForEachRow(rows, []any{&pid, &e.ID, &e.Reason, &e.Owner, &e.DecidedBy, &e.DecidedAt, &e.ValidUntil, &e.Active}, func() error {
			e.Active = e.Active && now.Before(e.ValidUntil)
			by[pid] = append(by[pid], e)
			return nil
		})
		if err != nil {
			return v, err
		}
		for i := range v.Items {
			v.Items[i].Exceptions = by[v.Items[i].ID]
		}
	}
	summarizeArtifact(&v)
	return v, nil
}

func summarizeArtifact(v *ArtifactView) {
	seen := map[string]bool{}
	matched := map[string]bool{}
	spec := ""
	priorCycle := false
	for i := range v.Items {
		p := &v.Items[i]
		if p.Digest != v.Key.Digest || (p.Commit != "" && p.Commit != v.Key.Commit) || (p.Digest == "" && v.Key.Commit != "" && p.Commit == "") {
			p.State = "different"
			v.Summary.Review++
			continue
		}
		slot := p.Kind
		stream := p.Kind + "|" + p.Source
		if p.Kind == "api" {
			identity := p.SpecHash + "|" + p.RuleVersion
			if spec == "" {
				spec = identity
			}
			if priorCycle || spec != identity {
				priorCycle = true
				p.State = "superseded"
				continue
			}
			slot = p.Phase
			stream = slot
		}
		if seen[stream] {
			p.State = "superseded"
			continue
		}
		seen[stream] = true
		matched[slot] = true
		if v.Summary.LatestID == "" {
			v.Summary.LatestID = p.ID
			t := p.ObservedAt
			v.Summary.LatestAt = &t
		}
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
	required := slices.Clone(proofKinds)
	if spec != "" {
		required = append(required, proofPhases...)
	}
	for _, kind := range required {
		if !matched[kind] {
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
	failures := []string{}
	add := func(code string) {
		if !slices.Contains(failures, code) {
			failures = append(failures, code)
		}
	}
	openapi, _ := spec["openapi"].(string)
	if !strings.HasPrefix(openapi, "3.") {
		add("format")
	}
	paths, _ := spec["paths"].(map[string]any)
	ids := map[string]bool{}
	n := 0
	for path, entry := range paths {
		if !strings.HasPrefix(path, "/") {
			add("path")
		}
		methods, _ := entry.(map[string]any)
		for method, operation := range methods {
			if !slices.Contains([]string{"get", "post", "put", "patch", "delete", "options", "head", "trace"}, method) {
				continue
			}
			n++
			op, _ := operation.(map[string]any)
			id, _ := op["operationId"].(string)
			if strings.TrimSpace(id) == "" || ids[id] {
				add("operation")
			}
			ids[id] = true
			if phase != "design" {
				responses, _ := op["responses"].(map[string]any)
				if len(responses) == 0 {
					add("responses")
				}
			}
			if rule == "2" && phase == "delivery" {
				summary, _ := op["summary"].(string)
				if strings.TrimSpace(summary) == "" {
					add("summary")
				}
			}
		}
	}
	if n == 0 {
		add("paths")
	}
	slices.Sort(failures)
	result := "passed"
	if len(failures) > 0 {
		result = "warning"
		if rule == "2" {
			result = "failed"
		}
	}
	return hash, result, failures, nil
}

func (s *Service) AddArtifactProof(ctx context.Context, tx pgx.Tx, a engine.Actor, in ArtifactInput) (string, error) {
	api := in.Kind == "api"
	if api && !canSecure(a) && !a.Has(rbac.ArchWrite) || !api && !a.Has(rbac.DevsecopsWrite) && !canSecure(a) {
		return "", engine.ErrForbidden
	}
	key, err := bindArtifact(ctx, tx, in.ArtifactKey)
	if err != nil {
		return "", err
	}
	in.Reference = strings.TrimSpace(in.Reference)
	in.Source = strings.TrimSpace(in.Source)
	if len(in.Reference) < 3 || len(in.Reference) > 500 {
		return "", engine.InvalidValue("reference", "indica il riferimento alla prova originale")
	}
	if !validExternalRef(in.Reference) {
		return "", engine.InvalidValue("reference", "indica un collegamento HTTPS senza credenziali, parametri o frammenti")
	}
	if (in.SourceVersion != "" && in.SourceVersion != key.Version) || (in.SourceCommit != "" && in.SourceCommit != key.Commit) || (in.SourceDigest != "" && in.SourceDigest != key.Digest) {
		return "", engine.InvalidValue("version", "gli identificativi della fonte sono diversi da quelli selezionati")
	}
	hash := ""
	details := []string{}
	if api {
		if err := lock(ctx, tx, "api-proof/"+key.Service+"/"+key.Version); err != nil {
			return "", err
		}
		in.Source = "OpenAPI"
		in.ObservedAt = s.now()
		hash, in.Outcome, details, err = evaluateSpec(in.Specification, key.Version, in.Phase, in.RuleVersion)
		if err != nil {
			return "", err
		}
	} else {
		if !slices.Contains(proofKinds, in.Kind) || !slices.Contains([]string{"passed", "warning", "failed"}, in.Outcome) || len(in.Source) < 1 || len(in.Source) > 120 || in.ObservedAt.IsZero() || in.ObservedAt.After(s.now().Add(time.Minute)) {
			return "", engine.InvalidValue("source", "indica tipo, fonte, esito e data della prova")
		}
		if in.SourceVersion != key.Version || in.SourceDigest != key.Digest || in.SourceCommit != key.Commit {
			return "", engine.InvalidValue("version", "la fonte deve indicare esattamente versione, digest e commit dell'artefatto")
		}
		in.Phase, in.RuleVersion = "", ""
	}
	var id string
	err = tx.QueryRow(ctx, `insert into artifact_proofs(tenant_id,service_id,version,digest,commit_ref,kind,source,reference,outcome,phase,rule_version,spec_hash,details,author_id,observed_at)
 values(app_tenant(),$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) returning id::text`, key.Service, key.Version, key.Digest, key.Commit, in.Kind, in.Source, in.Reference, in.Outcome, in.Phase, in.RuleVersion, hash, details, sqlval.NullableTrim(a.MemberID), in.ObservedAt).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, auditEvent(ctx, tx, a, "devsecops.artifact_proof", "artifact_proof", id, map[string]any{"service": key.Service, "version": key.Version, "kind": in.Kind, "rule": in.RuleVersion, "spec": hash, "outcome": in.Outcome})
}

func (s *Service) WaiveArtifact(ctx context.Context, tx pgx.Tx, a engine.Actor, in ArtifactWaiver) (string, error) {
	if !canSecure(a) {
		return "", engine.ErrForbidden
	}
	in.Reason = strings.TrimSpace(in.Reason)
	now := s.now()
	if len(in.Reason) < 5 || len(in.Reason) > 1000 || !in.Until.After(now) || in.Owner == "" {
		return "", engine.InvalidValue("reason", "indica titolare, scadenza futura e motivazione")
	}
	id := db.NewID()
	var current ArtifactKey
	err := tx.QueryRow(ctx, `select service_id::text,version,digest,commit_ref from artifact_proofs where id::text=$1 and kind='api'`, in.Proof).Scan(&current.Service, &current.Version, &current.Digest, &current.Commit)
	if err == pgx.ErrNoRows {
		return "", engine.InvalidValue("proof", "prova non disponibile")
	}
	if err != nil {
		return "", err
	}
	if err := lock(ctx, tx, "api-proof/"+current.Service+"/"+current.Version); err != nil {
		return "", err
	}
	resolved, err := bindArtifact(ctx, tx, current)
	if err != nil {
		return "", err
	}
	if resolved != current {
		return "", engine.InvalidValue("proof", "l'artefatto è cambiato, ripeti la verifica")
	}
	tag, err := tx.Exec(ctx, `insert into artifact_api_exceptions (tenant_id,id,proof_id,reason,owner_id,valid_until,decided_by,decided_at)
 select app_tenant(),$1,p.id,$2,m.id,$3,$4,$5 from artifact_proofs p join members m on m.tenant_id=p.tenant_id and m.id::text=$6 and m.status='active'
 where p.id::text=$7 and p.kind='api' and p.outcome='failed'
 and not exists(select 1 from artifact_api_exceptions x join members u on u.tenant_id=x.tenant_id and u.id=x.owner_id and u.status='active' where x.proof_id=p.id and x.valid_until>$5)
 and not exists(select 1 from artifact_proofs y where y.service_id=p.service_id and y.version=p.version and y.digest=p.digest and y.commit_ref=p.commit_ref and y.kind='api' and (y.observed_at,y.recorded_at,y.id)>(p.observed_at,p.recorded_at,p.id) and (y.phase=p.phase or y.spec_hash<>p.spec_hash or y.rule_version<>p.rule_version))`, id, in.Reason, in.Until, sqlval.NullableTrim(a.MemberID), now, in.Owner, in.Proof)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", engine.InvalidValue("proof", "serve una prova API bloccante corrente, senza deroga attiva, e un titolare attivo")
	}
	authority := rbac.DevsecopsVuln
	if a.Has(rbac.TenantAdmin) {
		authority = rbac.TenantAdmin
	}
	return id, auditEvent(ctx, tx, a, "devsecops.api_exception", "artifact_proof", in.Proof, map[string]any{"exception": id, "owner": in.Owner, "until": in.Until, "authority": authority})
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

func (s *Service) ServiceExposures(ctx context.Context, tx pgx.Tx, a engine.Actor, service string) ([]ServiceExposure, error) {
	if !a.Has(PermRead) || !a.Has(rbac.VulnRead) {
		return nil, engine.ErrForbidden
	}
	now := s.now()
	rows, err := tx.Query(ctx, `with installed as (
 select distinct on (d.environment_id) d.service_id,e.name,e.ordinal,d.version,coalesce(d.digest,'') as digest
 from deployments_live d join environments e on e.tenant_id=d.tenant_id and e.id=d.environment_id
 where d.service_id::text=$1 and d.status='succeeded' and not e.ignored and not e.temporary
 order by d.environment_id,d.started_at desc,d.id desc)
 select i.name,i.version,i.digest,count(distinct v.id),
 count(distinct v.id) filter(where v.scanned_at between $2 and $3),
 coalesce((array_agg(distinct f.cve order by f.cve) filter(where f.cve is not null))[1:25],'{}'),count(distinct f.cve)
 from installed i left join lateral (
  select distinct on(v.scanner) v.id,v.scanned_at from vuln_reports v
  where v.service_id=i.service_id and v.version=i.version and coalesce(v.digest,'')=i.digest
  order by v.scanner,v.scanned_at desc,v.received_at desc,v.id desc
 ) v on true
 left join vuln_report_findings l on l.report_id=v.id
 left join findings f on f.id=l.finding_id and f.category='vulnerability' and f.stage in ('open','taken','in_progress','exception')
 group by i.name,i.ordinal,i.version,i.digest order by i.ordinal,i.name`, service, now.Add(-scanFreshDays*24*time.Hour), now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ServiceExposure])
}
