package api

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/projects"
	"regia/internal/modules/requirements"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

type briefSource struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

type briefRow struct {
	Ref         int    `json:"ref"`
	Text        string `json:"text"`
	Test        string `json:"test,omitempty"`
	Application string `json:"application,omitempty"`
	Create      bool   `json:"create,omitempty"`
	Key         string `json:"key,omitempty"`
}

type projectBrief struct {
	Verifier     string        `json:"verifier,omitempty"`
	Title        string        `json:"title"`
	Kind         string        `json:"kind"`
	Phase        string        `json:"phase"`
	Origin       string        `json:"origin"`
	Summary      string        `json:"summary"`
	Sources      []briefSource `json:"sources"`
	Requirements []briefRow    `json:"requirements"`
	Systems      []briefRow    `json:"systems"`
	Questions    []briefRow    `json:"questions"`
}

type briefImport struct {
	RequestID   string       `json:"request_id,omitempty"`
	Tenant      string       `json:"tenant"`
	Document    projectBrief `json:"document"`
	Fingerprint string       `json:"fingerprint"`
	Target      string       `json:"target"`
	Revision    int          `json:"revision"`
	Mode        string       `json:"mode"`
}

type briefResult struct {
	Status    string        `json:"status"`
	Key       string        `json:"key,omitempty"`
	Title     string        `json:"title,omitempty"`
	Revision  int           `json:"revision"`
	Match     string        `json:"match,omitempty"`
	Previous  *projectBrief `json:"previous,omitempty"`
	CanUpdate bool          `json:"can_update"`
}

type briefIdentity struct {
	digest, extract string
	signature       []int64
}

func briefWords(text string) []string {
	return strings.FieldsFunc(norm.NFKD.String(strings.ToLower(text)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// Compare the evidence, never the name chosen by a PM or a generated summary.
// Deterministic bottom-k word shingles keep the index bounded even for long BRs.
func fingerprintBrief(lines []briefSource, full string) briefIdentity {
	texts := make([]string, 0, len(lines))
	for _, l := range lines {
		texts = append(texts, strings.Join(strings.Fields(l.Text), " "))
	}
	plain := strings.Join(texts, " ")
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(plain)))
	id := briefIdentity{digest: digest, extract: digest}
	if full != "" {
		id.digest = full
	}
	words := briefWords(plain)
	width := min(4, len(words))
	for i := 0; width > 0 && i+width <= len(words); i++ {
		v := sha256.Sum256([]byte(strings.Join(words[i:i+width], " ")))
		id.signature = append(id.signature, int64(binary.BigEndian.Uint64(v[:8])))
	}
	slices.Sort(id.signature)
	id.signature = slices.Compact(id.signature)
	id.signature = id.signature[:min(256, len(id.signature))]
	return id
}

func overlapBrief(a, b []int64) bool {
	if min(len(a), len(b)) < 4 {
		return false
	}
	common := 0
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i] < b[j]:
			i++
		case a[i] > b[j]:
			j++
		default:
			common++
			i++
			j++
		}
	}
	return common*100 >= min(len(a), len(b))*48 && common*100 >= max(len(a), len(b))*28
}

var referencePattern = regexp.MustCompile(`(?i)^[a-z][a-z0-9_]{1,39}-[0-9]{1,16}$`)
var versionSuffix = regexp.MustCompile(`(?i)(?:[\s._-]+(?:v|ver|versione|rev|revisione|version|revision)[\s._-]*[0-9]+(?:[._-][0-9]+)*)+$`)

func briefTitle(title string) string {
	return strings.Join(briefWords(versionSuffix.ReplaceAllString(strings.TrimSpace(title), "")), " ")
}

func validProjectBrief(in *briefImport) bool {
	d := &in.Document
	d.Title = strings.TrimSpace(d.Title)
	d.Origin = strings.TrimSpace(d.Origin)
	if d.Systems == nil {
		d.Systems = []briefRow{}
	}
	if d.Questions == nil {
		d.Questions = []briefRow{}
	}
	if d.Requirements == nil {
		d.Requirements = []briefRow{}
	}
	if len(in.RequestID) > 80 || (in.RequestID != "" && d.Origin != "") || d.Title == "" || len(d.Verifier) > 160 || len(d.Title) > 500 || len(d.Phase) > 180 || len(d.Origin) > 300 || len(d.Summary) > 10000 || len(in.Target) > 80 || in.Revision < 0 ||
		!slices.Contains([]string{"br", "analysis", "test", "minutes", "other"}, d.Kind) ||
		!slices.Contains([]string{"check", "save", "simulate"}, in.Mode) ||
		len(d.Sources) < 1 || len(d.Sources) > 68 || len(d.Requirements) > 15 || len(d.Systems) > 20 || len(d.Questions) > 10 {
		return false
	}
	if in.Fingerprint != "" {
		if _, err := hex.DecodeString(in.Fingerprint); len(in.Fingerprint) != 64 || err != nil {
			return false
		}
		in.Fingerprint = strings.ToLower(in.Fingerprint)
	}
	ids := map[int]bool{}
	total := 0
	for _, l := range d.Sources {
		total += len(l.Text)
		if l.ID < 1 || ids[l.ID] || len(l.Text) > 2000 || strings.TrimSpace(l.Text) == "" || total > 68000 {
			return false
		}
		ids[l.ID] = true
	}
	for group, rows := range [][]briefRow{d.Requirements, d.Systems, d.Questions} {
		for i, r := range rows {
			rows[i].Key = ""
			if !ids[r.Ref] || strings.TrimSpace(r.Text) == "" || len(r.Text) > 2400 || len(r.Test) > 2400 || len(r.Application) > 80 ||
				(r.Application != "") != (group == 1) || group == 2 && r.Create {
				return false
			}
		}
	}
	return true
}

func (s *Server) importProjectBrief(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in briefImport
	if !decodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	off, err := s.modulesOff(ctx, p.TenantID)
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	if off["projects"] || (off["demand"] && in.RequestID != "") || (off["architecture"] && len(in.Document.Systems) != 0) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	tenantJSON(s, w, r, p, in.Mode == "check", http.StatusOK, func(tx pgx.Tx) (*briefResult, error) {
		actor := actorOf(r, p)
		if in.Tenant != p.TenantID || !actor.Has("element.read") || (!actor.Has("element.write") && !actor.Has(projects.PermPlan)) {
			return nil, engine.ErrForbidden
		}
		if !validProjectBrief(&in) {
			return nil, engine.InvalidValue("document", "Verifica il documento e le fonti della proposta.")
		}
		// Resolve the visible Demand again in the caller's transaction. Store its
		// stable key as provenance only. No link, transition or approval is implied.
		if in.RequestID != "" {
			el, err := s.eng.Get(ctx, tx, actor, in.RequestID)
			if err != nil {
				return nil, err
			}
			if el.TypeKey != demand.TypeKey {
				return nil, engine.ErrNotFound
			}
			in.Document.Origin = el.Key
		}
		if in.Mode == "simulate" {
			// Same writes and permission checks, no durable change or notification.
			probe, err := tx.Begin(ctx)
			if err != nil {
				return nil, err
			}
			out, err := s.processBrief(ctx, probe, actor, in)
			if re := probe.Rollback(ctx); re != nil {
				return nil, re
			}
			if err == nil && out.Status == "saved" {
				out.Status = "simulated"
				out.Key = ""
			}
			return out, err
		}
		return s.processBrief(ctx, tx, actor, in)
	})
}

type candidateBrief struct {
	id   string
	rank int
}

// Do not silently link similar documents. An exact match is idempotent and a
// possible revision must be confirmed against the current project version.
func findBrief(ctx context.Context, tx pgx.Tx, in briefImport, id briefIdentity) (candidateBrief, error) {
	rows, err := tx.Query(ctx, `select project_id::text,digest,extract_digest,signature from project_briefs
 where digest=$1 or extract_digest=$2 or signature && $3::bigint[]`, id.digest, id.extract, id.signature)
	if err != nil {
		return candidateBrief{}, err
	}
	best := candidateBrief{}
	consider := func(project string, rank int) {
		if rank > best.rank {
			best = candidateBrief{project, rank}
		} else if rank == best.rank && best.id != project {
			best.id = ""
		}
	}
	for rows.Next() {
		var pid, hash, ext string
		var sig []int64
		if err := rows.Scan(&pid, &hash, &ext, &sig); err != nil {
			rows.Close()
			return best, err
		}
		switch {
		case hash == id.digest:
			consider(pid, 4)
		case ext == id.extract && (in.Fingerprint == "" || hash == ext):
			consider(pid, 3)
		case ext == id.extract || overlapBrief(id.signature, sig):
			consider(pid, 2)
		}
	}
	if err := rows.Err(); err != nil {
		return best, err
	}
	if best.rank > 0 {
		return best, nil
	}
	// A stable Demand reference may already have a project outside this importer.
	if referencePattern.MatchString(in.Document.Origin) {
		rows, err = tx.Query(ctx, `select project_id::text from project_briefs where upper(content->>'origin')=upper($1)
   union select pr.project_id::text from project_requests pr join elements e on e.id=pr.request_id and e.tenant_id=pr.tenant_id where e.ref=upper($1) and e.deleted_at is null`, in.Document.Origin)
		if err != nil {
			return best, err
		}
		for rows.Next() {
			var pid string
			if err := rows.Scan(&pid); err != nil {
				rows.Close()
				return best, err
			}
			consider(pid, 5)
		}
		if err := rows.Err(); err != nil {
			return best, err
		}
		if best.rank > 0 {
			return best, nil
		}
	}
	// Also surface projects that predate this importer.
	name := briefTitle(in.Document.Title)
	if name == "" {
		return best, nil
	}
	rows, err = tx.Query(ctx, `select e.id::text,e.title from ext_project p
 join elements e on e.id=p.element_id and e.tenant_id=p.tenant_id
 where e.deleted_at is null and not e.is_draft`)
	if err != nil {
		return best, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid, title string
		if err := rows.Scan(&pid, &title); err != nil {
			return best, err
		}
		if briefTitle(title) == name {
			consider(pid, 1)
		}
	}
	return best, rows.Err()
}

func currentBrief(ctx context.Context, tx pgx.Tx, pid string) (int, *projectBrief, error) {
	var ver int
	var prev projectBrief
	err := tx.QueryRow(ctx, `select revision,content from project_briefs where project_id=$1 order by revision desc limit 1`, pid).Scan(&ver, &prev)
	if err == pgx.ErrNoRows {
		return 0, nil, nil
	}
	return ver, &prev, err
}

func (s *Server) processBrief(ctx context.Context, tx pgx.Tx, actor engine.Actor, in briefImport) (*briefResult, error) {
	d := &in.Document
	id := fingerprintBrief(d.Sources, in.Fingerprint)
	if in.Mode != "check" {
		// Lock only the final decision, including fuzzy matches, across all API instances.
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('project-brief:'||app_tenant()::text,0))`); err != nil {
			return nil, err
		}
	}
	match, err := findBrief(ctx, tx, in, id)
	if err != nil {
		return nil, err
	}
	out := &briefResult{Status: "new", Match: []string{"", "title", "similar", "extract", "exact", "origin"}[match.rank]}
	if match.rank != 0 && match.id == "" {
		return &briefResult{Status: "ambiguous"}, nil
	}
	target := in.Target
	if match.id != "" {
		target = match.id
	}
	var project *engine.Element
	if target != "" {
		if match.id != "" {
			ok, err := s.eng.CanRead(ctx, tx, actor, target)
			if err != nil {
				return nil, err
			}
			if !ok {
				return &briefResult{Status: "restricted"}, nil
			}
		}
		project, err = s.eng.Get(ctx, tx, actor, target)
		if err != nil {
			return nil, err
		}
		if project.TypeKey != projects.TypeProject {
			return nil, engine.ErrNotFound
		}
		out.Title, out.Key = project.Title, project.Key
		out.Revision, out.Previous, err = currentBrief(ctx, tx, project.ID)
		if err != nil {
			return nil, err
		}
		if match.rank == 3 || match.rank == 4 {
			out.Status = "duplicate"
			return out, nil
		}
		out.Status = "review"
		out.CanUpdate, err = s.proj.CanSetManager(ctx, tx, actor, project)
		if err != nil {
			return nil, err
		}
		out.CanUpdate = out.CanUpdate && project.StateCategory != "done" && project.StateCategory != "cancelled"
		if in.Mode == "check" || !out.CanUpdate || in.Revision != out.Revision || (in.Target != project.Key && in.Target != project.ID) {
			return out, nil
		}
	} else {
		if in.Mode == "check" {
			return out, nil
		}
		if in.Revision != 0 {
			return nil, engine.ErrConflict
		}
		body := d.Summary
		if d.Phase != "" {
			body += "\n\nFase dichiarata all’importazione · " + d.Phase
		}
		if d.Origin != "" {
			body += "\nRiferimento di origine · " + d.Origin
		}
		project, err = s.proj.CreateProject(ctx, tx, actor, projects.ProjectInput{Title: d.Title, BodyText: strings.TrimSpace(body)})
		if err != nil {
			return nil, err
		}
	}
	if err := s.applyBriefRows(ctx, tx, actor, project, d); err != nil {
		return nil, err
	}
	data, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	out.Revision++
	_, err = tx.Exec(ctx, `insert into project_briefs(tenant_id,project_id,revision,digest,extract_digest,signature,content,created_by)
 values(app_tenant(),$1,$2,$3,$4,$5,$6,$7)`, project.ID, out.Revision, id.digest, id.extract, id.signature, data, actor.MemberID)
	if err != nil {
		return nil, err
	}
	err = audit.Append(ctx, tx, audit.Event{ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Action: "project.import_document", EntityType: projects.TypeProject, EntityID: project.ID, Payload: map[string]any{"revision": out.Revision, "kind": d.Kind}})
	out.Status, out.Title, out.Key, out.Previous = "saved", project.Title, project.Key, nil
	return out, err
}

// Reuse the normal project services, including role constraints and plan rules.
// A revision never edits or removes accepted work.
func (s *Server) applyBriefRows(ctx context.Context, tx pgx.Tx, a engine.Actor, p *engine.Element, d *projectBrief) error {
	for i, r := range d.Requirements {
		if !r.Create {
			continue
		}
		if s.req == nil {
			return engine.ErrForbidden
		}
		var exists bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from ext_requirement x join elements e on e.id=x.element_id and e.tenant_id=x.tenant_id where x.project_id=$1 and e.deleted_at is null and lower(trim(e.body_text))=lower(trim($2)))`, p.ID, r.Text).Scan(&exists); err != nil {
			return err
		}
		if exists {
			d.Requirements[i].Create = false
			continue
		}
		verifier := requirements.CreateInput{Scope: "project", Text: r.Text, Criterion: r.Test}
		if team, ok := strings.CutPrefix(d.Verifier, "team:"); ok {
			verifier.VerifierTeam = team
		} else if role, ok := strings.CutPrefix(d.Verifier, "role:"); ok {
			verifier.VerifierRole = role
		}
		v, err := s.req.Create(ctx, tx, a, p.ID, verifier)
		if err != nil {
			return err
		}
		d.Requirements[i].Key = v.Element.Key
	}
	for i, r := range d.Systems {
		app, err := s.eng.Get(ctx, tx, a, r.Application)
		if err != nil {
			return err
		}
		if app.TypeKey != "application" {
			return engine.ErrNotFound
		}
		d.Systems[i].Application = app.Key
		if !r.Create {
			continue
		}
		var exists bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from ext_work_package w join elements e on e.id=w.element_id and e.tenant_id=w.tenant_id where w.project_id=$1 and w.application_id=$2 and e.deleted_at is null)`, p.ID, app.ID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			d.Systems[i].Create = false
			continue
		}
		v, err := s.proj.CreateItem(ctx, tx, a, p.ID, projects.ItemInput{Kind: projects.TypeWorkPackage, Title: app.Title, ApplicationID: &app.ID, BodyText: r.Text})
		if err != nil {
			return err
		}
		d.Systems[i].Key = v.Key
	}
	return nil
}

func (s *Server) projectBriefHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := actorOf(r, p)
		el, err := s.eng.Get(ctx, tx, a, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if el.TypeKey != projects.TypeProject {
			return nil, engine.ErrNotFound
		}
		can, err := s.proj.CanSetManager(ctx, tx, a, el)
		if err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `select b.revision,b.created_at,coalesce(m.display_name,''),b.content
   from project_briefs b left join members m on m.tenant_id=b.tenant_id and m.id=b.created_by
   where project_id=$1 order by revision desc limit 25`, el.ID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var items []map[string]any
		for rows.Next() {
			var rev int
			var when time.Time
			var who string
			var content projectBrief
			if err := rows.Scan(&rev, &when, &who, &content); err != nil {
				return nil, err
			}
			items = append(items, map[string]any{"revision": rev, "when": when, "who": who, "document": content})
		}
		return map[string]any{"items": items, "edit": can && el.StateCategory != "done" && el.StateCategory != "cancelled"}, rows.Err()
	})
}
