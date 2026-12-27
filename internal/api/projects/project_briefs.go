package projects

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
	"unicode"

	pgx "github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/projects"
	"regia/internal/modules/requirements"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// BriefSource identifica un estratto del documento originale a cui possono rimandare più righe della scheda.
type BriefSource struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

// BriefRow collega un requisito, un sistema o una domanda alla fonte che lo giustifica.
type BriefRow struct {
	Ref         int    `json:"ref"`
	Text        string `json:"text"`
	Test        string `json:"test,omitempty"`
	Application string `json:"application,omitempty"`
	Create      bool   `json:"create,omitempty"`
	Key         string `json:"key,omitempty"`
}

// ProjectBrief raccoglie nella stessa revisione la sintesi del progetto, le fonti e le voci ricavate dal documento.
type ProjectBrief struct {
	Verifier     string        `json:"verifier,omitempty"`
	Title        string        `json:"title"`
	Kind         string        `json:"kind"`
	Phase        string        `json:"phase"`
	Origin       string        `json:"origin"`
	Summary      string        `json:"summary"`
	Sources      []BriefSource `json:"sources"`
	Requirements []BriefRow    `json:"requirements"`
	Systems      []BriefRow    `json:"systems"`
	Questions    []BriefRow    `json:"questions"`
}

type briefImport struct {
	RequestID   string       `json:"request_id,omitempty"`
	Tenant      string       `json:"tenant"`
	Document    ProjectBrief `json:"document"`
	Fingerprint string       `json:"fingerprint"`
	Target      string       `json:"target"`
	Revision    int          `json:"revision"`
	Mode        string       `json:"mode"`
	UnitID      string       `json:"unit_id,omitempty"` // l'unità che risponde del progetto nuovo
}

type briefResult struct {
	Status    string        `json:"status"`
	Key       string        `json:"key,omitempty"`
	Title     string        `json:"title,omitempty"`
	Revision  int           `json:"revision"`
	Match     string        `json:"match,omitempty"`
	Previous  *ProjectBrief `json:"previous,omitempty"`
	CanUpdate bool          `json:"can_update"`
}

type briefIdentity struct {
	Digest, Extract string  `json:"-"`
	Signature       []int64 `json:"-"`
}

func briefWords(text string) []string {
	return strings.FieldsFunc(norm.NFKD.String(strings.ToLower(text)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// Compare the evidence, never the name chosen by a PM or a generated summary.
// Deterministic bottom-k word shingles keep the index bounded even for long BRs.
func FingerprintBrief(lines []BriefSource, full string) briefIdentity {
	texts := make([]string, 0, len(lines))
	for _, l := range lines {
		texts = append(texts, strings.Join(strings.Fields(l.Text), " "))
	}
	plain := strings.Join(texts, " ")
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(plain)))
	id := briefIdentity{Digest: digest, Extract: digest}
	if full != "" {
		id.Digest = full
	}
	words := briefWords(plain)
	width := min(4, len(words))
	for i := 0; width > 0 && i+width <= len(words); i++ {
		v := sha256.Sum256([]byte(strings.Join(words[i:i+width], " ")))
		id.Signature = append(id.Signature, int64(binary.BigEndian.Uint64(v[:8])))
	}
	slices.Sort(id.Signature)
	id.Signature = slices.Compact(id.Signature)
	id.Signature = id.Signature[:min(256, len(id.Signature))]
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

// briefWithinLimits controlla i limiti di lunghezza, i valori ammessi e le quantità del documento importato.
func briefWithinLimits(in *briefImport, d *ProjectBrief) bool {
	if len(in.RequestID) > 80 || (in.RequestID != "" && d.Origin != "") || d.Title == "" || len(d.Verifier) > 160 || len(d.Title) > 500 || len(d.Phase) > 180 || len(d.Origin) > 300 || len(d.Summary) > 10000 || len(in.Target) > 80 || in.Revision < 0 ||
		!slices.Contains([]string{"br", "analysis", "test", "minutes", "other"}, d.Kind) ||
		!slices.Contains([]string{"check", "save", "simulate"}, in.Mode) ||
		len(d.Sources) < 1 || len(d.Sources) > 68 || len(d.Requirements) > 15 || len(d.Systems) > 20 || len(d.Questions) > 10 {
		return false
	}
	return true
}

// validBriefSources controlla le fonti (numerate, non vuote, entro il totale ammesso) e che ogni riga di requisiti, sistemi e domande rimandi a una fonte.
func validBriefSources(d *ProjectBrief) bool {
	ids := map[int]bool{}
	total := 0
	for _, l := range d.Sources {
		total += len(l.Text)
		if l.ID < 1 || ids[l.ID] || len(l.Text) > 2000 || strings.TrimSpace(l.Text) == "" || total > 68000 {
			return false
		}
		ids[l.ID] = true
	}
	for group, rows := range [][]BriefRow{d.Requirements, d.Systems, d.Questions} {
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

func validProjectBrief(in *briefImport) bool {
	d := &in.Document
	d.Title = strings.TrimSpace(d.Title)
	d.Origin = strings.TrimSpace(d.Origin)
	if d.Systems == nil {
		d.Systems = []BriefRow{}
	}
	if d.Questions == nil {
		d.Questions = []BriefRow{}
	}
	if d.Requirements == nil {
		d.Requirements = []BriefRow{}
	}
	if !briefWithinLimits(in, d) {
		return false
	}
	if in.Fingerprint != "" {
		if _, err := hex.DecodeString(in.Fingerprint); len(in.Fingerprint) != 64 || err != nil {
			return false
		}
		in.Fingerprint = strings.ToLower(in.Fingerprint)
	}
	return validBriefSources(d)
}

// importBriefTx esegue l'importazione nella transazione di chi chiama: controlla permessi e documento, risolve la
// richiesta di origine (solo come riferimento, nessun legame né passaggio) e, in simulazione, annulla ogni scrittura.
func (s *Server) importBriefTx(ctx context.Context, tx pgx.Tx, actor engine.Actor, tenantID string, in *briefImport) (*briefResult, error) {
	if in.Tenant != tenantID || !actor.Has("element.read") || (!actor.Has("element.write") && !actor.Has(projects.PermPlan)) {
		return nil, engine.ErrForbidden
	}
	if !validProjectBrief(in) {
		return nil, engine.InvalidValue("document", "Verifica il documento e le fonti della proposta.")
	}
	// Resolve the visible Demand again in the caller's transaction. Store its
	// stable key as provenance only. No link, transition or approval is implied.
	if in.RequestID != "" {
		el, err := s.Engine.Get(ctx, tx, actor, in.RequestID)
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
		out, err := s.processBrief(ctx, probe, actor, *in)
		if re := probe.Rollback(ctx); re != nil {
			return nil, re
		}
		if err == nil && out.Status == "saved" {
			out.Status = "simulated"
			out.Key = ""
		}
		return out, err
	}
	return s.processBrief(ctx, tx, actor, *in)
}

// importProjectBrief importa il documento di una proposta di progetto (brief): crea il progetto o ne aggiorna il brief. Con mode check non scrive niente, con simulate esegue gli stessi controlli e annulla ogni scrittura; serve poter leggere e scrivere elementi o pianificare i progetti.
func (s *Server) importProjectBrief(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in briefImport
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	off, err := s.ModulesOff(ctx, p.TenantID)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if off["projects"] || (off["demand"] && in.RequestID != "") || (off["architecture"] && len(in.Document.Systems) != 0) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	shared.TenantJSON(s.State, w, r, p, in.Mode == "check", http.StatusOK, func(tx pgx.Tx) (*briefResult, error) {
		return s.importBriefTx(ctx, tx, shared.ActorOf(r, p), p.TenantID, &in)
	})
}

type candidateBrief struct {
	id   string
	rank int
}

// consider tiene il candidato con il rango più alto; a parità di rango con progetti diversi il candidato diventa ambiguo (id vuoto).
func (b *candidateBrief) consider(project string, rank int) {
	if rank > b.rank {
		*b = candidateBrief{project, rank}
	} else if rank == b.rank && b.id != project {
		b.id = ""
	}
}

// considerOriginAndTitle cerca candidati tra i progetti che hanno già il riferimento della richiesta di origine e, se
// non ce n'è, tra quelli con lo stesso titolo normalizzato (anche precedenti a questo importatore).
func considerOriginAndTitle(ctx context.Context, tx pgx.Tx, in briefImport, best *candidateBrief) error {
	consider := best.consider
	// A stable Demand reference may already have a project outside this importer.
	if referencePattern.MatchString(in.Document.Origin) {
		pids, err := projects.ProjectsOfOrigin(ctx, tx, in.Document.Origin)
		if err != nil {
			return err
		}
		for _, pid := range pids {
			consider(pid, 5)
		}
		if best.rank > 0 {
			return nil
		}
	}
	// Also surface projects that predate this importer.
	name := briefTitle(in.Document.Title)
	if name == "" {
		return nil
	}
	titles, err := projects.LiveProjectTitles(ctx, tx)
	if err != nil {
		return err
	}
	for _, p := range titles {
		if briefTitle(p.Title) == name {
			consider(p.ID, 1)
		}
	}
	return nil
}

// Do not silently link similar documents. An exact match is idempotent and a
// possible revision must be confirmed against the current project version.
func findBrief(ctx context.Context, tx pgx.Tx, in briefImport, id briefIdentity) (candidateBrief, error) {
	matches, err := projects.BriefsMatching(ctx, tx, id.Digest, id.Extract, id.Signature)
	if err != nil {
		return candidateBrief{}, err
	}
	best := candidateBrief{}
	consider := (&best).consider
	for _, m := range matches {
		pid, hash, ext, sig := m.ProjectID, m.Digest, m.Extract, m.Signature
		switch {
		case hash == id.Digest:
			consider(pid, 4)
		case ext == id.Extract && (in.Fingerprint == "" || hash == ext):
			consider(pid, 3)
		case ext == id.Extract || overlapBrief(id.Signature, sig):
			consider(pid, 2)
		}
	}
	if best.rank > 0 {
		return best, nil
	}
	if err := considerOriginAndTitle(ctx, tx, in, &best); err != nil {
		return best, err
	}
	return best, nil
}

// CurrentBrief legge l’ultima revisione della scheda di progetto e restituisce una revisione zero senza documento se manca una versione salvata.
func CurrentBrief(ctx context.Context, tx pgx.Tx, pid string) (int, *ProjectBrief, error) {
	ver, raw, found, err := projects.LatestBrief(ctx, tx, pid)
	if err != nil || !found {
		return 0, nil, err
	}
	var prev ProjectBrief
	if err := json.Unmarshal(raw, &prev); err != nil {
		return ver, &prev, err
	}
	return ver, &prev, nil
}

// loadBriefTarget legge il progetto a cui il documento si riferisce e decide se si può aggiornare: se serve fermarsi
// restituisce subito il risultato da dare a chi chiama («restricted», «duplicate» o «review»), altrimenti il progetto da aggiornare.
func (s *Server) loadBriefTarget(ctx context.Context, tx pgx.Tx, actor engine.Actor, in briefImport, match candidateBrief, target string, out *briefResult) (*engine.Element, *briefResult, error) {
	if match.id != "" {
		ok, err := s.Engine.CanRead(ctx, tx, actor, target)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, &briefResult{Status: "restricted"}, nil
		}
	}
	project, err := s.Engine.Get(ctx, tx, actor, target)
	if err != nil {
		return nil, nil, err
	}
	if project.TypeKey != projects.TypeProject {
		return nil, nil, engine.ErrNotFound
	}
	out.Title, out.Key = project.Title, project.Key
	out.Revision, out.Previous, err = CurrentBrief(ctx, tx, project.ID)
	if err != nil {
		return nil, nil, err
	}
	if match.rank == 3 || match.rank == 4 {
		out.Status = "duplicate"
		return nil, out, nil
	}
	out.Status = "review"
	out.CanUpdate, err = s.Projects.CanSetManager(ctx, tx, actor, project)
	if err != nil {
		return nil, nil, err
	}
	out.CanUpdate = out.CanUpdate && project.StateCategory != "done" && project.StateCategory != "cancelled"
	if in.Mode == "check" || !out.CanUpdate || in.Revision != out.Revision || (in.Target != project.Key && in.Target != project.ID) {
		return nil, out, nil
	}
	return project, nil, nil
}

// createBriefProject crea il progetto nuovo dal documento, con riassunto, fase dichiarata e riferimento di origine nel testo.
func (s *Server) createBriefProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *ProjectBrief, unitID string) (*engine.Element, error) {
	body := d.Summary
	if d.Phase != "" {
		body += "\n\nFase dichiarata all’importazione · " + d.Phase
	}
	if d.Origin != "" {
		body += "\nRiferimento di origine · " + d.Origin
	}
	return s.Projects.CreateProject(ctx, tx, actor, projects.ProjectInput{Title: d.Title, BodyText: strings.TrimSpace(body), UnitID: unitID})
}

func (s *Server) processBrief(ctx context.Context, tx pgx.Tx, actor engine.Actor, in briefImport) (*briefResult, error) {
	d := &in.Document
	id := FingerprintBrief(d.Sources, in.Fingerprint)
	if in.Mode != "check" {
		// Lock only the final decision, including fuzzy matches, across all API instances.
		if err := projects.LockBriefImport(ctx, tx); err != nil {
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
		var early *briefResult
		project, early, err = s.loadBriefTarget(ctx, tx, actor, in, match, target, out)
		if early != nil || err != nil {
			return early, err
		}
	} else {
		if in.Mode == "check" {
			return out, nil
		}
		if in.Revision != 0 {
			return nil, engine.ErrConflict
		}
		project, err = s.createBriefProject(ctx, tx, actor, d, in.UnitID)
		if err != nil {
			return nil, err
		}
	}
	if err := s.ApplyBriefRows(ctx, tx, actor, project, d); err != nil {
		return nil, err
	}
	data, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	out.Revision++
	err = projects.SaveBrief(ctx, tx, project.ID, out.Revision, id.Digest, id.Extract, id.Signature, data, actor.MemberID)
	if err != nil {
		return nil, err
	}
	err = audit.AppendPayload(ctx, tx, audit.Event{ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Action: "project.import_document", EntityType: projects.TypeProject, EntityID: project.ID}, briefEvent{Revision: out.Revision, Kind: d.Kind})
	out.Status, out.Title, out.Key, out.Previous = "saved", project.Title, project.Key, nil
	return out, err
}

// Reuse the normal project services, including role constraints and plan rules.
// A revision never edits or removes accepted work.
func (s *Server) ApplyBriefRows(ctx context.Context, tx pgx.Tx, a engine.Actor, p *engine.Element, d *ProjectBrief) error {
	for i, r := range d.Requirements {
		if !r.Create {
			continue
		}
		if s.Requirements == nil {
			return engine.ErrForbidden
		}
		exists, err := projects.ProjectHasRequirementText(ctx, tx, p.ID, r.Text)
		if err != nil {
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
		v, err := s.Requirements.Create(ctx, tx, a, p.ID, verifier)
		if err != nil {
			return err
		}
		d.Requirements[i].Key = v.Element.Key
	}
	for i, r := range d.Systems {
		app, err := s.Engine.Get(ctx, tx, a, r.Application)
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
		exists, err := projects.ProjectHasWorkPackageFor(ctx, tx, p.ID, app.ID)
		if err != nil {
			return err
		}
		if exists {
			d.Systems[i].Create = false
			continue
		}
		v, err := s.Projects.CreateItem(ctx, tx, a, p.ID, projects.ItemInput{Kind: projects.TypeWorkPackage, Title: app.Title, ApplicationID: &app.ID, BodyText: r.Text})
		if err != nil {
			return err
		}
		d.Systems[i].Key = v.Key
	}
	return nil
}

// projectBriefHistory elenca le revisioni del brief di un progetto, con chi le ha scritte e quando. Se il riferimento non è un progetto risponde come per un elemento inesistente; edit dice se chi chiama può ancora modificarlo.
func (s *Server) projectBriefHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		el, err := s.Engine.Get(ctx, tx, a, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if el.TypeKey != projects.TypeProject {
			return nil, engine.ErrNotFound
		}
		can, err := s.Projects.CanSetManager(ctx, tx, a, el)
		if err != nil {
			return nil, err
		}
		revs, err := projects.BriefHistory(ctx, tx, el.ID)
		if err != nil {
			return nil, err
		}
		var items []briefEntry
		for _, r := range revs {
			var content ProjectBrief
			if err := json.Unmarshal(r.Content, &content); err != nil {
				return nil, err
			}
			items = append(items, briefEntry{Revision: r.Revision, When: r.When, Who: r.Who, Document: content})
		}
		return briefHistoryOut{Items: items, Edit: can && el.StateCategory != "done" && el.StateCategory != "cancelled"}, nil
	})
}
