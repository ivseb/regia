package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"regia/internal/modules/devsecops/connectors/gitlab/glapi"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
)

// ---------------------------------------------------------------------
// Un progetto
// ---------------------------------------------------------------------

type projectObjects struct {
	releases     []profile.ReleaseOutput
	deployments  []contract.Deployment
	checkRun     *contract.CheckRun
	warnings     []string
	environments int
	pipelines    int
	archives     int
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

// releaseFingerprint cambia quando cambia la Release o i suoi link (un link aggiunto dopo la
// pubblicazione): la Release si rilegge.
func releaseFingerprint(r glapi.Release) string {
	var b strings.Builder
	b.WriteString(r.TagName)
	fmt.Fprintf(&b, "@%d#%s", r.At().Unix(), r.Commit.ID)
	var ls []string
	for _, l := range r.Assets.Links {
		ls = append(ls, l.Name+"="+l.Download())
	}
	slices.Sort(ls)
	for _, l := range ls {
		b.WriteString("|" + l)
	}
	return b.String()
}

// readRelease traduce una Release con i suoi allegati (link e artefatti dei job). complete è
// falso se la pipeline del tag è ancora in corso o un file presente non si è scaricato:
// la Release si riproverà.
func (s *Service) readRelease(ctx context.Context, cl *glapi.Client, def *profile.Definition, svc contract.Service, project int64,
	rel glapi.Release, env string, jobGlobs []string) (profile.ReleaseOutput, resolved, bool, error) {
	res, err := s.resolveAssets(ctx, cl, project, rel, def, jobGlobs)
	if err != nil {
		return profile.ReleaseOutput{}, res, false, err
	}
	in := profile.ReleaseInput{Service: svc, Tag: rel.TagName, Name: rel.Name, Author: rel.Author.Username, URL: rel.Links.Self,
		PublishedAt: rel.At(), Assets: res.Assets, Present: res.Present}
	if isSHA(rel.Commit.ID) {
		in.Commit = rel.Commit.ID
	}
	var warns []string
	d2 := withGitLabReports(def, in.Assets, func(f string, a ...any) { warns = append(warns, fmt.Sprintf(f, a...)) })
	out := d2.ExtractRelease(in, env)
	out.Warnings = append(append(warns, res.Warnings...), out.Warnings...)
	return out, res, !res.Incomplete, nil
}

func glDeployState(s string) string {
	switch s {
	case "success":
		return "success"
	case "failed", "canceled":
		return "failure"
	}
	return "pending" // created, running, blocked
}

func deployMark(d glapi.Deployment) string {
	return d.Status + "@" + strconv.FormatInt(d.UpdatedAt.Unix(), 10)
}

func terminalDeploy(s string) bool { return s == "success" || s == "failed" || s == "canceled" }

// jobInputs traduce i job di una pipeline nei check run del profilo.
func jobInputs(jobs []glapi.Job) []profile.CheckRunInput {
	out := make([]profile.CheckRunInput, 0, len(jobs))
	for _, j := range jobs {
		ci := profile.CheckRunInput{ID: strconv.FormatInt(j.ID, 10), Name: j.Name, URL: j.WebURL}
		if j.Stage != "" {
			ci.Summary = "stage " + j.Stage
		}
		switch j.Status {
		case "success":
			ci.Status, ci.Conclusion = "completed", "success"
		case "failed":
			ci.Status, ci.Conclusion = "completed", "failure"
			if j.AllowFailure {
				ci.Conclusion, ci.Summary = "neutral", strings.TrimSpace(ci.Summary+" · fallito, ma consentito")
			}
		case "canceled":
			ci.Status, ci.Conclusion = "completed", "cancelled"
		case "skipped", "manual":
			// Un job manuale mai avviato non blocca il verdetto: non è stato eseguito.
			ci.Status, ci.Conclusion = "completed", "skipped"
		default:
			ci.Status = "in_progress"
		}
		if j.FinishedAt != nil {
			ci.CompletedAt = j.FinishedAt.UTC()
		}
		out = append(out, ci)
	}
	return out
}

// projectRead è lo stato di lettura di un progetto: ciò che serve ai passi e ciò che accumulano.
type projectRead struct {
	s    *Service
	cl   *glapi.Client
	in   *syncInput
	r    projectRow
	sc   Scope
	svc  contract.Service
	def  *profile.Definition
	pid  int64          // identificativo del progetto nelle chiamate a GitLab
	cur  projectCursors // cursori salvati, restituiti accanto a un errore
	next projectCursors // cursori da salvare se la lettura riesce
	objs projectObjects
}

// syncProject legge da GitLab ciò che è cambiato in un progetto (nessuna scrittura).
func (s *Service) syncProject(ctx context.Context, cl *glapi.Client, in *syncInput, r projectRow, sc Scope) (projectObjects, projectCursors, error) {
	var cur projectCursors
	_ = json.Unmarshal(r.cursors, &cur)
	next := projectCursors{Releases: map[string]string{}, Deployments: map[string]string{}, ChecksMark: cur.ChecksMark}
	for k, v := range cur.Releases {
		next.Releases[k] = v
	}
	for k, v := range cur.Deployments {
		next.Deployments[k] = v
	}
	pr := &projectRead{s: s, cl: cl, in: in, r: r, sc: sc, svc: serviceOf(r.Project), def: in.def, pid: r.pid(), cur: cur, next: next}

	if sc.Releases {
		if err := pr.readReleases(ctx); err != nil {
			return pr.objs, cur, err
		}
	}
	if sc.Deployments && pr.def.DeploymentsEnabled() {
		if err := pr.readDeployments(ctx); err != nil {
			return pr.objs, cur, err
		}
	}
	if sc.Checks {
		if err := pr.readChecks(ctx); err != nil {
			return pr.objs, cur, err
		}
	}
	return pr.objs, pr.next, nil
}

// readReleases legge le release nuove o cambiate, dalla più vecchia, e tiene corti i cursori.
func (pr *projectRead) readReleases(ctx context.Context) error {
	var todo []glapi.Release
	seenRun := 0
	err := pr.cl.Releases(ctx, pr.pid, 5, func(rel glapi.Release) (bool, error) {
		if rel.UpcomingRelease || !pr.def.AcceptsTag(rel.TagName, false) {
			return false, nil
		}
		if !pr.sc.Full && pr.cur.Releases[rel.TagName] == releaseFingerprint(rel) {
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
		out, res, complete, err := pr.s.readRelease(ctx, pr.cl, pr.def, pr.svc, pr.pid, rel, pr.in.env, pr.in.jobs)
		if err != nil {
			return err
		}
		pr.objs.warnings = append(pr.objs.warnings, out.Warnings...)
		pr.objs.archives += res.Archives
		pr.objs.releases = append(pr.objs.releases, out)
		if complete {
			pr.next.Releases[rel.TagName] = releaseFingerprint(rel)
		}
	}
	if len(pr.next.Releases) > 300 { // i cursori non crescono senza limite
		for k := range pr.next.Releases {
			if len(pr.next.Releases) <= 200 {
				break
			}
			delete(pr.next.Releases, k)
		}
	}
	return nil
}

// readDeployments legge i deployment recenti e l'ultimo di ogni ambiente che non ne ha tra i recenti.
func (pr *projectRead) readDeployments(ctx context.Context) error {
	deps, err := pr.cl.Deployments(ctx, pr.pid, "", pr.def.DeploymentsMax())
	if err != nil {
		return fmt.Errorf("Deployments: %w", err)
	}
	// Gli ambienti senza deployment tra i recenti: l'ultimo di ciascuno.
	envs, err := pr.cl.Environments(ctx, pr.pid)
	if err != nil {
		pr.objs.warnings = append(pr.objs.warnings, "Environments non letti: "+err.Error())
	}
	pr.objs.environments = len(envs)
	have := map[string]bool{}
	for _, d := range deps {
		have[d.Environment.Name] = true
	}
	for _, e := range envs {
		if have[e.Name] {
			continue
		}
		last, err := pr.cl.Deployments(ctx, pr.pid, e.Name, 1)
		if err != nil {
			return fmt.Errorf("ultimo deployment di %s: %w", e.Name, err)
		}
		deps = append(deps, last...)
	}
	pr.collectDeployments(deps)
	return nil
}

// collectDeployments traduce i deployment cambiati dall'ultima volta e toglie dai cursori quelli non più elencati.
func (pr *projectRead) collectDeployments(deps []glapi.Deployment) {
	def := pr.def
	listed := map[string]bool{}
	slices.SortStableFunc(deps, func(a, b glapi.Deployment) int { return a.UpdatedAt.Compare(b.UpdatedAt) }) // dal più vecchio
	for _, d := range deps {
		id := strconv.FormatInt(d.ID, 10)
		listed[id] = true
		mark := deployMark(d)
		prev := pr.cur.Deployments[id]
		if !pr.sc.Full && prev == mark && terminalDeploy(d.Status) {
			continue
		}
		version, digest := def.DeploymentVersion(d.Raw)
		short := d.SHA
		if len(short) > 12 {
			short = short[:12]
		}
		if d.Deployable.Tag != nil && !*d.Deployable.Tag && (version == d.Ref || "v"+version == d.Ref) {
			version = short // un branch non è una versione
		}
		if version == "" {
			version = short
		}
		at := d.UpdatedAt
		if at.IsZero() {
			at = d.CreatedAt
		}
		pr.objs.deployments = append(pr.objs.deployments, contract.Deployment{
			Service: pr.svc, Environment: def.DeploymentEnv(d.Environment.Name), Version: version, Digest: digest,
			Status: profile.DeploymentStatus(glDeployState(d.Status)), At: at.UTC(), Source: "pipeline", ExternalRef: "gitlab:deployment:" + id,
		})
		pr.next.Deployments[id] = mark
	}
	for k := range pr.next.Deployments {
		if !listed[k] {
			delete(pr.next.Deployments, k)
		}
	}
}

// readChecks legge l'ultima pipeline del ramo principale e ne ricava il check run, se è cambiata.
func (pr *projectRead) readChecks(ctx context.Context) error {
	r := pr.r
	pls, err := pr.cl.PipelinesForRef(ctx, pr.pid, r.DefaultBranch, 1)
	if err != nil {
		return fmt.Errorf("pipeline di %s: %w", r.DefaultBranch, err)
	}
	if len(pls) == 0 {
		return nil
	}
	pl := pls[0]
	mark := fmt.Sprintf("%d:%s", pl.ID, pl.Status)
	if pl.Finished() && (pr.sc.Full || mark != pr.cur.ChecksMark) {
		jobs, err := pr.cl.Jobs(ctx, pr.pid, pl.ID)
		if err != nil {
			return fmt.Errorf("job della pipeline %d: %w", pl.ID, err)
		}
		pr.objs.pipelines++
		cr, ready := pr.def.BuildCheckRun(pr.svc, pl.SHA, r.DefaultBranch, jobInputs(jobs), pr.in.verdict)
		if ready {
			cr.RunID, cr.URL = strconv.FormatInt(pl.ID, 10), pl.WebURL
			if cr.At.IsZero() {
				cr.At = pl.UpdatedAt.UTC()
			}
			pr.objs.checkRun = &cr
			pr.next.ChecksMark = mark
		}
	}
	return nil
}
