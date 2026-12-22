package github

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
)

type repoObjects struct {
	releases    []profile.ReleaseOutput
	deployments []contract.Deployment
	checkRun    *contract.CheckRun
	commits     []contract.Commit
	commitLog   []contract.Commit     // registro di tutti i commit letti (commitlog.go)
	workflows   *contract.WorkflowSet // i workflow del repository, se cambiati (workflows.go)
	// updates: gli aggiornamenti delle dipendenze da consegnare, un elenco per ogni motore cambiato.
	updates []contract.DependencyUpdates
	// renovate: il file di Renovate riletto e le pull request aperte (nil: niente da consegnare).
	renovate *contract.RenovateConfigRead
	// branches: il ramo principale e le pull request aperte, se cambiati; pullChecks: i loro controlli.
	branches   *contract.BranchSet
	pullChecks []contract.CheckRun
}

const maxReleasesPerSync = 50

func isSHA(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// releaseFingerprint cambia quando cambiano gli allegati letti dal profilo (un finalize che
// completa il registro dopo la pubblicazione): la Release si rilegge.
func releaseFingerprint(r ghapi.Release, def *profile.Definition) string {
	var b strings.Builder
	b.WriteString(r.TagName)
	names := def.AssetNames()
	for _, a := range r.Assets {
		if slices.Contains(names, a.Name) {
			fmt.Fprintf(&b, "|%s@%d:%d", a.Name, a.UpdatedAt.Unix(), a.Size)
		}
	}
	return b.String()
}

// readRelease scarica gli allegati del profilo e traduce la Release. complete è falso se
// un allegato presente non si è potuto scaricare (la Release si riproverà).
func (s *Service) readRelease(ctx context.Context, cl *ghapi.Client, def *profile.Definition, svc contract.Service, full string, r ghapi.Release, env string) (profile.ReleaseOutput, bool, error) {
	in := profile.ReleaseInput{Service: svc, Tag: r.TagName, Name: r.Name, Author: r.Author.Login, URL: r.HTMLURL, Assets: map[string][]byte{}}
	if r.PublishedAt != nil {
		in.PublishedAt = *r.PublishedAt
	} else {
		in.PublishedAt = r.CreatedAt
	}
	if isSHA(r.TargetCommitish) {
		in.Commit = r.TargetCommitish
	}
	names := def.AssetNames()
	complete := true
	var warns []string
	for _, a := range r.Assets {
		in.Present = append(in.Present, a.Name)
		if !slices.Contains(names, a.Name) {
			continue
		}
		if a.Size > def.MaxAssetBytes() {
			warns = append(warns, fmt.Sprintf("allegato %s di %s troppo grande (%d MB): ignorato", a.Name, r.TagName, a.Size>>20))
			continue
		}
		b, err := cl.DownloadAsset(ctx, full, a.ID, def.MaxAssetBytes())
		if err != nil {
			if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
				return profile.ReleaseOutput{}, false, err
			}
			warns = append(warns, fmt.Sprintf("allegato %s di %s non scaricato: %v", a.Name, r.TagName, err))
			complete = false
			continue
		}
		in.Assets[a.Name] = b
	}
	out := def.ExtractRelease(in, env)
	out.Warnings = append(warns, out.Warnings...)
	return out, complete, nil
}

// maxBareTagsPerSync limita i tag senza Release letti a ogni giro (due chiamate ciascuno).
const maxBareTagsPerSync = 20

// bareTags legge come rilasci i tag recenti che non hanno una Release (profilo: bare_tags del
// repository). Valgono gli stessi filtri dei tag delle Release; la data è quella del commit a
// cui il tag punta. Il cursore di un tag è «tag:<nome>» con lo sha: un tag spostato si rilegge.
func (s *Service) bareTags(ctx context.Context, cl *ghapi.Client, def *profile.Definition, svc contract.Service, r repoRow, env string, full bool,
	withRelease map[string]bool, cur, next map[string]string) ([]profile.ReleaseOutput, []string, error) {
	tags, err := cl.Tags(ctx, r.FullName, 50)
	if err != nil {
		return nil, nil, fmt.Errorf("Tag: %w", err)
	}
	var found []ghapi.Release
	var warns []string
	for _, t := range tags {
		key := "tag:" + t.Name
		if withRelease[t.Name] || !def.AcceptsRepoTag(r.FullName, t.Name, false) || (!full && cur[key] == t.Commit.SHA) {
			continue
		}
		if len(found) >= maxBareTagsPerSync {
			break
		}
		// La Release può esserci ed essere fuori dalle pagine lette sopra.
		if _, err := cl.ReleaseByTag(ctx, r.FullName, t.Name); err == nil {
			next[key] = t.Commit.SHA
			continue
		} else if !ghapi.IsNotFound(err) {
			if _, limited := ghapi.IsRateLimited(err); limited || ctx.Err() != nil {
				return nil, warns, err
			}
			warns = append(warns, fmt.Sprintf("tag %s non letto: %v", t.Name, err))
			continue
		}
		at, err := cl.CommitTime(ctx, r.FullName, t.Commit.SHA)
		if err != nil || at.IsZero() {
			if _, limited := ghapi.IsRateLimited(err); limited || ctx.Err() != nil {
				return nil, warns, err
			}
			warns = append(warns, fmt.Sprintf("tag %s: data del commit non letta, saltato", t.Name))
			continue
		}
		found = append(found, ghapi.Release{TagName: t.Name, Name: t.Name, TargetCommitish: t.Commit.SHA, CreatedAt: at,
			HTMLURL: strings.TrimSuffix(r.HTMLURL, "/") + "/releases/tag/" + t.Name})
		next[key] = t.Commit.SHA
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].CreatedAt.Before(found[j].CreatedAt) }) // dalla più vecchia
	out := make([]profile.ReleaseOutput, 0, len(found))
	for _, rel := range found {
		o, _, err := s.readRelease(ctx, cl, def, svc, r.FullName, rel, env)
		if err != nil {
			return nil, warns, err
		}
		warns = append(warns, o.Warnings...)
		out = append(out, o)
	}
	return out, warns, nil
}

func checkInputs(runs []ghapi.CheckRun) []profile.CheckRunInput {
	out := make([]profile.CheckRunInput, 0, len(runs))
	for _, x := range runs {
		ci := profile.CheckRunInput{ID: strconv.FormatInt(x.ID, 10), Name: x.Name, Status: x.Status, Conclusion: x.Conclusion,
			URL: x.HTMLURL, Summary: x.Output.Title}
		if x.CompletedAt != nil {
			ci.CompletedAt = x.CompletedAt.UTC()
		}
		out = append(out, ci)
	}
	return out
}

// repoPass è lo stato condiviso dai passi con cui si legge un repository: ciò che si è già
// raccolto (objs, warns) e i cursori da far avanzare (next).
type repoPass struct {
	cl   *ghapi.Client
	in   *syncInput
	r    repoRow
	sc   Scope
	svc  contract.Service
	cur  repoCursors
	next *repoCursors
	objs *repoObjects
	// warns sono gli avvisi raccolti finora, anche se un passo successivo fallisce.
	warns []string
}

// newRepoPass prepara i cursori di partenza: le copie delle mappe evitano di alterare quelli letti.
func newRepoPass(cl *ghapi.Client, in *syncInput, r repoRow, sc Scope) *repoPass {
	var cur repoCursors
	_ = json.Unmarshal(r.cursors, &cur)
	next := repoCursors{Releases: map[string]string{}, Deployments: map[string]string{}, ChecksSHA: cur.ChecksSHA, Commits: cur.Commits, Updates: cur.Updates,
		RenovateSHA: cur.RenovateSHA, Workflows: cur.Workflows, Branches: cur.Branches, PullChecks: cur.PullChecks, HeadSHA: cur.HeadSHA, HeadAt: cur.HeadAt}
	for k, v := range cur.Releases {
		next.Releases[k] = v
	}
	for k, v := range cur.Deployments {
		next.Deployments[k] = v
	}
	return &repoPass{cl: cl, in: in, r: r, sc: sc, svc: r.service(), cur: cur, next: &next, objs: &repoObjects{}}
}

// syncRepo legge da GitHub ciò che è cambiato in un repository (nessuna scrittura).
func (s *Service) syncRepo(ctx context.Context, cl *ghapi.Client, in *syncInput, r repoRow, sc Scope) (repoObjects, repoCursors, []string, error) {
	p := newRepoPass(cl, in, r, sc)
	if !r.syncEnabled() {
		return repoObjects{}, p.cur, nil, nil
	}
	fail := func(err error) (repoObjects, repoCursors, []string, error) {
		return *p.objs, p.cur, p.warns, err
	}
	// Gli allegati di sicurezza di una Release tecnica restano consultabili anche senza registrare la versione.
	if sc.Releases && (r.Role.Versions() || len(in.def.AssetNames()) > 0) {
		if err := s.stepReleases(ctx, p); err != nil {
			return fail(err)
		}
	}
	if sc.Deployments && r.Role.Application() && in.def.DeploymentsEnabled() {
		if err := s.stepDeployments(ctx, p); err != nil {
			return fail(err)
		}
	}
	head := ""
	if sc.Checks {
		var err error
		if head, err = s.stepChecks(ctx, p); err != nil {
			return fail(err)
		}
	}
	if sc.Commits {
		if err := s.stepCommitsAndPulls(ctx, p, head); err != nil {
			return fail(err)
		}
	}
	if sc.Checks && r.DefaultBranch != "" {
		ws, err := s.stepWorkflows(ctx, cl, r, p.svc, p.cur, p.next, p.objs, sc.Full)
		p.warns = append(p.warns, ws...)
		if err != nil {
			return fail(err)
		}
	}
	return *p.objs, *p.next, p.warns, nil
}

// stepReleases legge le Release nuove o cambiate (e i tag senza Release) e avanza i loro cursori.
func (s *Service) stepReleases(ctx context.Context, p *repoPass) error {
	r, def, sc, cl := p.r, p.in.def, p.sc, p.cl
	var todo []ghapi.Release
	seenRun := 0
	withRelease := map[string]bool{} // tag che hanno una Release, anche in bozza
	err := cl.Releases(ctx, r.FullName, 5, func(rel ghapi.Release) (bool, error) {
		withRelease[rel.TagName] = true
		if rel.Draft || !def.AcceptsRepoTag(r.FullName, rel.TagName, rel.Prerelease) {
			return false, nil
		}
		id := strconv.FormatInt(rel.ID, 10)
		if !sc.Full && p.cur.Releases[id] == releaseFingerprint(rel, def) {
			seenRun++
			return seenRun >= 10, nil // dieci già lette di fila: il resto è storia nota
		}
		seenRun = 0
		todo = append(todo, rel)
		return len(todo) >= maxReleasesPerSync, nil
	})
	if err != nil {
		return fmt.Errorf("Release: %w", err)
	}
	for i := len(todo) - 1; i >= 0; i-- { // dalla più vecchia: l'ordine dei rilasci conta
		rel := todo[i]
		out, complete, err := s.readRelease(ctx, cl, def, p.svc, r.FullName, rel, p.in.env)
		if err != nil {
			return err
		}
		p.warns = append(p.warns, out.Warnings...)
		p.objs.releases = append(p.objs.releases, out)
		if complete {
			p.next.Releases[strconv.FormatInt(rel.ID, 10)] = releaseFingerprint(rel, def)
		}
	}
	if r.Role.Versions() && def.ReadsBareTags(r.FullName) {
		bare, w, err := s.bareTags(ctx, cl, def, p.svc, r, p.in.env, sc.Full, withRelease, p.cur.Releases, p.next.Releases)
		if err != nil {
			return err
		}
		p.warns = append(p.warns, w...)
		p.objs.releases = append(p.objs.releases, bare...)
	}
	trimReleaseCursors(p.next.Releases)
	return nil
}

// trimReleaseCursors tiene limitato il cursore delle Release: non cresce senza limite.
func trimReleaseCursors(m map[string]string) {
	if len(m) > 300 {
		for k := range m {
			if len(m) <= 200 {
				break
			}
			delete(m, k)
		}
	}
}

// stepDeployments legge i deployment cambiati e toglie dal cursore quelli non più elencati.
func (s *Service) stepDeployments(ctx context.Context, p *repoPass) error {
	r, def, sc, cl := p.r, p.in.def, p.sc, p.cl
	deps, err := cl.Deployments(ctx, r.FullName, def.DeploymentsMax())
	if err != nil {
		return fmt.Errorf("Deployments: %w", err)
	}
	listed := map[string]bool{}
	for i := len(deps) - 1; i >= 0; i-- {
		d := deps[i]
		id := strconv.FormatInt(d.ID, 10)
		listed[id] = true
		if pagesDeployment(def, d.Environment) {
			continue
		}
		prev := p.cur.Deployments[id]
		if !sc.Full && terminalMark(prev) {
			continue
		}
		stt, err := cl.LatestDeploymentStatus(ctx, r.FullName, d.ID)
		if err != nil {
			return fmt.Errorf("stato del deployment %d: %w", d.ID, err)
		}
		state, at, mark := "pending", d.CreatedAt, "0:pending"
		if stt != nil {
			state, at, mark = stt.State, stt.CreatedAt, strconv.FormatInt(stt.ID, 10)+":"+stt.State
		}
		if !sc.Full && prev == mark {
			continue
		}
		version, digest := def.DeploymentVersion(d.Raw)
		if version == "" && len(d.SHA) >= 12 {
			version = d.SHA[:12]
		}
		p.objs.deployments = append(p.objs.deployments, contract.Deployment{
			Service: p.svc, Environment: def.DeploymentEnv(d.Environment), Version: version, Digest: digest,
			Status: profile.DeploymentStatus(state), At: at.UTC(), Source: "pipeline", ExternalRef: "github:deployment:" + id,
		})
		p.next.Deployments[id] = mark
	}
	for k := range p.next.Deployments {
		if !listed[k] {
			delete(p.next.Deployments, k)
		}
	}
	return nil
}

// stepChecks legge i check run della testa del ramo principale e ne restituisce lo sha.
func (s *Service) stepChecks(ctx context.Context, p *repoPass) (string, error) {
	r, cl := p.r, p.cl
	sha, err := cl.BranchHead(ctx, r.FullName, r.DefaultBranch)
	if err != nil {
		return "", fmt.Errorf("branch %s: %w", r.DefaultBranch, err)
	}
	if !p.sc.Full && sha == p.cur.ChecksSHA {
		return sha, nil
	}
	runs, via, err := cl.ChecksWithFallback(ctx, r.FullName, sha)
	if err != nil {
		return sha, fmt.Errorf("check run: %w", err)
	}
	if via != "checks" {
		// Token fine-grained: niente permesso «Checks», si leggono Actions o stati del commit.
		p.warns = append(p.warns, fmt.Sprintf("check run non leggibili con questo token (403): controlli letti da %s", map[string]string{"actions": "GitHub Actions", "statuses": "stati del commit"}[via]))
	}
	cr, ready := p.in.def.BuildCheckRun(p.svc, sha, r.DefaultBranch, checkInputs(runs), p.in.verdict)
	if ready {
		if cr.At.IsZero() {
			cr.At = s.o.Now().UTC()
		}
		p.objs.checkRun = &cr
		p.next.ChecksSHA = sha
	}
	return sha, nil
}

// stepCommitsAndPulls legge commit e pull request aperte: sono un di più, quindi un errore
// diverso da limite di velocità o interruzione diventa un avviso.
func (s *Service) stepCommitsAndPulls(ctx context.Context, p *repoPass, head string) error {
	res, err := s.readCommits(ctx, p.cl, p.r, p.svc, p.cur.Commits, p.sc.Full)
	if err != nil {
		// I commit sono un di più: un errore (repository vuoto, ecc.) non ferma release e controlli;
		// il cursore dei commit non avanza e la volta dopo si riprova.
		if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
			return err
		}
		p.warns = append(p.warns, err.Error())
	} else {
		p.objs.commits = res.Commits
		p.objs.commitLog = res.Log
		p.next.Commits = res.Next
		p.warns = append(p.warns, res.Warnings...)
	}
	pulls, pullsOK, err := s.stepOpenPulls(ctx, p)
	if err != nil {
		return err
	}
	head, err = s.stepRenovate(ctx, p, head, pulls, pullsOK)
	if err != nil {
		return err
	}
	if pullsOK {
		return s.stepBranches(ctx, p, head, pulls)
	}
	return nil
}

// stepOpenPulls legge le pull request aperte e consegna gli aggiornamenti dei robot delle dipendenze.
// pullsOK è falso se l'elenco manca o è troncato (un errore diverso da limite o interruzione è un avviso).
func (s *Service) stepOpenPulls(ctx context.Context, p *repoPass) ([]ghapi.OpenPull, bool, error) {
	pulls, truncated, err := p.cl.OpenPulls(ctx, p.r.FullName, 0)
	switch {
	case err != nil:
		if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
			return nil, false, err
		}
		p.warns = append(p.warns, "pull request aperte: "+err.Error())
	// Con l'elenco troncato non si consegna: l'elenco di un motore è completo e chiuderebbe
	// per errore gli aggiornamenti oltre la soglia.
	case truncated:
		p.warns = append(p.warns, fmt.Sprintf("più di %d pull request aperte: gli aggiornamenti delle dipendenze non si leggono, perché l'elenco non sarebbe completo", ghapi.MaxOpenPulls))
	default:
		batches, fp := BuildDependencyUpdates(p.svc, pulls, p.in.it.Config.UpdateAuthors)
		for _, b := range batches {
			if p.sc.Full || fp[b.Engine] != p.cur.Updates[b.Engine] {
				p.objs.updates = append(p.objs.updates, b)
			}
		}
		p.next.Updates = fp
	}
	return pulls, err == nil && !truncated, nil
}

// stepRenovate rilegge il file di Renovate quando cambia il ramo principale e restituisce la testa del ramo.
func (s *Service) stepRenovate(ctx context.Context, p *repoPass, head string, pulls []ghapi.OpenPull, pullsOK bool) (string, error) {
	r := p.r
	rn := &contract.RenovateConfigRead{Service: p.svc, At: s.o.Now().UTC()}
	if pullsOK {
		rn.OpenPulls = make([]int, 0, len(pulls))
		for _, pl := range pulls {
			rn.OpenPulls = append(rn.OpenPulls, pl.Number)
		}
	}
	// Il file di Renovate si rilegge quando cambia il ramo principale (una pull request unita,
	// la proposta di Regia compresa); un errore è un avviso e la volta dopo si riprova.
	if head == "" {
		var err error
		if head, err = p.cl.BranchHead(ctx, r.FullName, r.DefaultBranch); err != nil {
			if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
				return head, err
			}
			p.warns = append(p.warns, "file di Renovate non riletto: "+err.Error())
			head = ""
		}
	}
	if head != "" && (p.sc.Full || head != p.cur.RenovateSHA) {
		f, err := readRenovateFile(ctx, p.cl, r.FullName, r.DefaultBranch)
		switch {
		case err != nil:
			if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
				return head, err
			}
			p.warns = append(p.warns, "file di Renovate non riletto: "+err.Error())
		default:
			rn.File = f
			p.next.RenovateSHA = head
		}
	}
	if rn.File != nil || rn.OpenPulls != nil {
		p.objs.renovate = rn
	}
	return head, nil
}

// stepBranches costruisce l'insieme dei rami e i controlli delle pull request aperte.
func (s *Service) stepBranches(ctx context.Context, p *repoPass, head string, pulls []ghapi.OpenPull) error {
	r, cl, next := p.r, p.cl, p.next
	var err error
	if head != "" && head != p.cur.HeadSHA {
		if next.HeadAt, err = cl.CommitTime(ctx, r.FullName, head); err != nil || next.HeadAt.IsZero() {
			if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
				return err
			}
			next.HeadAt = s.o.Now().UTC()
		}
		next.HeadSHA = head
	}
	set, fp := BuildBranches(p.svc, r.DefaultBranch, next.HeadSHA, next.HeadAt, pulls, p.in.it.Config.UpdateAuthors)
	if p.sc.Full || fp != p.cur.Branches {
		p.objs.branches, next.Branches = &set, fp
	}
	done := p.cur.PullChecks
	if p.sc.Full {
		done = nil
	}
	p.objs.pullChecks, next.PullChecks, err = PullChecks(ctx, p.svc, p.in.def, p.in.verdict, pulls, done, s.o.Now().UTC(), func(ctx context.Context, sha string) ([]profile.CheckRunInput, error) {
		runs, _, err := cl.ChecksWithFallback(ctx, r.FullName, sha)
		return checkInputs(runs), err
	})
	if err != nil {
		if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
			return err
		}
		p.warns = append(p.warns, "controlli delle pull request: "+err.Error())
	}
	return nil
}

// pagesDeployment: i deployment di GitHub Pages pubblicano il sito del repository e non sono un
// ambiente dell'applicazione; si leggono solo se il profilo mappa l'ambiente esplicitamente.
func pagesDeployment(def *profile.Definition, env string) bool {
	return strings.EqualFold(env, "github-pages") && def.DeploymentEnv(env) == env
}

func terminalMark(m string) bool {
	_, state, ok := strings.Cut(m, ":")
	return ok && (state == "success" || state == "failure" || state == "error" || state == "inactive")
}
