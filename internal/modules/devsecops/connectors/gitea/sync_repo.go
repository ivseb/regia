package gitea

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"regia/internal/modules/devsecops/connectors/commitsync"
	"regia/internal/modules/devsecops/connectors/gitea/giteaapi"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/clip"
)

// ---------------------------------------------------------------------
// Un repository
// ---------------------------------------------------------------------

type repoObjects struct {
	releases  []profile.ReleaseOutput
	checkRun  *contract.CheckRun
	commits   []contract.Commit
	commitLog []contract.Commit // registro di tutti i commit letti
	// updates: gli aggiornamenti delle dipendenze da consegnare, un elenco per ogni motore cambiato.
	updates []contract.DependencyUpdates
	// renovate: il file di Renovate riletto e le pull request aperte (nil: niente da consegnare).
	renovate *contract.RenovateConfigRead
	// branches: il ramo principale e le pull request aperte, se cambiati; pullChecks: i loro controlli.
	branches    *contract.BranchSet
	pullChecks  []contract.CheckRun
	warnings    []string
	attachments int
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

// releaseFingerprint cambia quando cambia la release o i suoi allegati (un allegato aggiunto
// dopo la pubblicazione): la release si rilegge.
func releaseFingerprint(r giteaapi.Release) string {
	var b strings.Builder
	b.WriteString(r.TagName)
	fmt.Fprintf(&b, "@%d#%d", r.At().Unix(), r.ID)
	var ls []string
	for _, l := range r.Assets {
		ls = append(ls, fmt.Sprintf("%s=%d", l.Name, l.Size))
	}
	slices.Sort(ls)
	for _, l := range ls {
		b.WriteString("|" + l)
	}
	return b.String()
}

// readRelease traduce una release con i suoi allegati. complete è falso se un allegato
// presente non si è scaricato: la release si riproverà.
func (s *Service) readRelease(ctx context.Context, cl *giteaapi.Client, def *profile.Definition, svc contract.Service, repo string,
	rel giteaapi.Release, env string) (profile.ReleaseOutput, resolved, bool, error) {
	res, err := s.resolveAssets(ctx, cl, rel, def)
	if err != nil {
		return profile.ReleaseOutput{}, res, false, err
	}
	in := profile.ReleaseInput{Service: svc, Tag: rel.TagName, Name: rel.Name, Author: rel.Author.Login, URL: rel.HTMLURL,
		PublishedAt: rel.At(), Assets: res.Assets, Present: res.Present}
	if sha, err := cl.TagCommit(ctx, repo, rel.TagName); err == nil && isSHA(sha) {
		in.Commit = sha
	} else if err != nil {
		if _, ok := giteaapi.IsRateLimited(err); ok || ctx.Err() != nil {
			return profile.ReleaseOutput{}, res, false, err
		}
	}
	out := def.ExtractRelease(in, env)
	out.Warnings = append(append([]string{}, res.Warnings...), out.Warnings...)
	return out, res, !res.Incomplete, nil
}

// statusInputs traduce gli stati di un commit nei check run del profilo.
func statusInputs(sts []giteaapi.Status) []profile.CheckRunInput {
	out := make([]profile.CheckRunInput, 0, len(sts))
	for _, st := range sts {
		ci := profile.CheckRunInput{ID: strconv.FormatInt(st.ID, 10), Name: st.Context, URL: st.TargetURL, Summary: clip.Runes(st.Description, 300)}
		switch st.State {
		case "success":
			ci.Status, ci.Conclusion = "completed", "success"
		case "failure", "error":
			ci.Status, ci.Conclusion = "completed", "failure"
		case "warning":
			ci.Status, ci.Conclusion = "completed", "neutral"
		default: // pending
			ci.Status = "in_progress"
		}
		if ci.Status == "completed" {
			ci.CompletedAt = st.UpdatedAt.UTC()
			if ci.CompletedAt.IsZero() {
				ci.CompletedAt = st.CreatedAt.UTC()
			}
		}
		out = append(out, ci)
	}
	return out
}

// repoRead è lo stato di lettura di un repository: ciò che serve ai passi e ciò che accumulano.
type repoRead struct {
	s    *Service
	cl   *giteaapi.Client
	in   *syncInput
	r    repoRow
	sc   Scope
	svc  contract.Service
	def  *profile.Definition
	cur  repoCursors // cursori salvati, restituiti accanto a un errore
	next repoCursors // cursori da salvare se la lettura riesce
	objs repoObjects
	head string // commit di testa del ramo principale, se già letto
}

// stopsSync dice se l'errore (limite di richieste, contesto chiuso) ferma tutta la lettura.
func stopsSync(ctx context.Context, err error) bool {
	_, ok := giteaapi.IsRateLimited(err)
	return ok || ctx.Err() != nil
}

// syncRepo legge da Gitea ciò che è cambiato in un repository (nessuna scrittura).
func (s *Service) syncRepo(ctx context.Context, cl *giteaapi.Client, in *syncInput, r repoRow, sc Scope) (repoObjects, repoCursors, error) {
	var cur repoCursors
	_ = json.Unmarshal(r.cursors, &cur)
	next := repoCursors{Releases: map[string]string{}, ChecksMark: cur.ChecksMark, Commits: cur.Commits, Updates: cur.Updates,
		RenovateSHA: cur.RenovateSHA, Branches: cur.Branches, PullChecks: cur.PullChecks, HeadSHA: cur.HeadSHA, HeadAt: cur.HeadAt}
	for k, v := range cur.Releases {
		next.Releases[k] = v
	}
	rd := &repoRead{s: s, cl: cl, in: in, r: r, sc: sc, svc: serviceOf(r.Repo), def: in.def, cur: cur, next: next}

	if sc.Releases {
		if err := rd.readReleases(ctx); err != nil {
			return rd.objs, cur, err
		}
	}
	if sc.Checks && r.DefaultBranch != "" {
		if err := rd.readChecks(ctx); err != nil {
			return rd.objs, cur, err
		}
	}
	if sc.Commits && r.DefaultBranch != "" {
		if err := rd.readCommits(ctx); err != nil {
			return rd.objs, cur, err
		}
	}
	if sc.Commits {
		if err := rd.readPullsAndRenovate(ctx); err != nil {
			return rd.objs, cur, err
		}
	}
	return rd.objs, rd.next, nil
}

// readReleases legge le release nuove o cambiate, dalla più vecchia, e tiene corti i cursori.
func (rd *repoRead) readReleases(ctx context.Context) error {
	r, sc, cur, def := rd.r, rd.sc, rd.cur, rd.def
	var todo []giteaapi.Release
	seenRun := 0
	err := rd.cl.Releases(ctx, r.FullName, 5, func(rel giteaapi.Release) (bool, error) {
		if rel.Draft || !def.AcceptsRepoTag(r.FullName, rel.TagName, rel.Prerelease) {
			return false, nil
		}
		if !sc.Full && cur.Releases[rel.TagName] == releaseFingerprint(rel) {
			seenRun++
			return seenRun >= 10, nil // dieci già lette di fila: il resto è storia nota
		}
		seenRun = 0
		todo = append(todo, rel)
		return len(todo) >= maxReleasesPerSync, nil
	})
	if err != nil {
		return fmt.Errorf("release: %w", err)
	}
	for i := len(todo) - 1; i >= 0; i-- { // dalla più vecchia: l'ordine dei rilasci conta
		rel := todo[i]
		out, res, complete, err := rd.s.readRelease(ctx, rd.cl, def, rd.svc, r.FullName, rel, rd.in.env)
		if err != nil {
			return err
		}
		rd.objs.warnings = append(rd.objs.warnings, out.Warnings...)
		rd.objs.attachments += res.Downloaded
		rd.objs.releases = append(rd.objs.releases, out)
		if complete {
			rd.next.Releases[rel.TagName] = releaseFingerprint(rel)
		}
	}
	if len(rd.next.Releases) > 300 { // i cursori non crescono senza limite
		for k := range rd.next.Releases {
			if len(rd.next.Releases) <= 200 {
				break
			}
			delete(rd.next.Releases, k)
		}
	}
	return nil
}

// readChecks legge gli stati del ramo principale e ne ricava il check run, se è cambiato.
func (rd *repoRead) readChecks(ctx context.Context) error {
	r := rd.r
	cs, err := rd.cl.CombinedStatus(ctx, r.FullName, r.DefaultBranch)
	if err != nil {
		return fmt.Errorf("stati del branch %s: %w", r.DefaultBranch, err)
	}
	rd.head = cs.SHA
	if cs.SHA != "" && len(cs.Statuses) > 0 {
		runs := statusInputs(cs.Statuses)
		cr, ready := rd.def.BuildCheckRun(rd.svc, cs.SHA, r.DefaultBranch, runs, rd.in.verdict)
		mark := cs.SHA + ":" + cs.State
		if ready && (rd.sc.Full || mark != rd.cur.ChecksMark) {
			if cr.RunID == "" {
				cr.RunID = cs.SHA[:min(len(cs.SHA), 12)]
			}
			if cr.At.IsZero() {
				cr.At = rd.s.o.Now().UTC()
			}
			rd.objs.checkRun = &cr
			rd.next.ChecksMark = mark
		}
	}
	return nil
}

// readCommits legge i commit del ramo principale; un errore che non è un limite è un avviso.
func (rd *repoRead) readCommits(ctx context.Context) error {
	r := rd.r
	res, err := commitsync.Read(ctx, commitSource{cl: rd.cl, repo: r.FullName, branch: r.DefaultBranch}, rd.svc, rd.cur.Commits, rd.sc.Full, rd.s.o.Now())
	if err != nil {
		// I commit sono un di più: un errore (repository vuoto, Gitea vecchio senza `since`) non ferma
		// release e controlli; il cursore dei commit non avanza e la volta dopo si riprova.
		if stopsSync(ctx, err) {
			return err
		}
		rd.objs.warnings = append(rd.objs.warnings, err.Error())
		return nil
	}
	rd.objs.commits = res.Commits
	rd.objs.commitLog = res.Log
	rd.next.Commits = res.Next
	rd.objs.warnings = append(rd.objs.warnings, res.Warnings...)
	return nil
}

// readPullsAndRenovate legge le pull request aperte dei robot delle dipendenze, il file di
// Renovate e, se serve, rami e controlli delle pull request.
func (rd *repoRead) readPullsAndRenovate(ctx context.Context) error {
	r := rd.r
	// Le pull request aperte dei robot delle dipendenze (renovate[bot], dependabot[bot] e gli
	// autori in più, di solito l'utente del Renovate self-hosted). Un errore è un avviso e
	// l'impronta non avanza.
	pulls, truncated, err := rd.cl.OpenPulls(ctx, r.FullName, 0)
	if err := rd.dependencyUpdates(ctx, pulls, truncated, err); err != nil {
		return err
	}
	rn := &contract.RenovateConfigRead{Service: rd.svc, At: rd.s.o.Now().UTC()}
	if err == nil && !truncated {
		rn.OpenPulls = make([]int, 0, len(pulls))
		for _, p := range pulls {
			rn.OpenPulls = append(rn.OpenPulls, p.Number)
		}
	}
	if err := rd.readRenovateFile(ctx, rn); err != nil {
		return err
	}
	if rn.File != nil || rn.OpenPulls != nil {
		rd.objs.renovate = rn
	}
	if rn.OpenPulls != nil {
		return rd.readBranchesAndPullChecks(ctx, pulls)
	}
	return nil
}

// dependencyUpdates ricava gli aggiornamenti delle dipendenze dalle pull request aperte; openErr è
// l'esito della lettura delle pull request.
func (rd *repoRead) dependencyUpdates(ctx context.Context, pulls []ghapi.OpenPull, truncated bool, openErr error) error {
	switch {
	case openErr != nil:
		if stopsSync(ctx, openErr) {
			return openErr
		}
		rd.objs.warnings = append(rd.objs.warnings, "pull request aperte: "+openErr.Error())
	// Con l'elenco troncato non si consegna: l'elenco di un motore è completo e chiuderebbe
	// per errore gli aggiornamenti oltre la soglia.
	case truncated:
		rd.objs.warnings = append(rd.objs.warnings, fmt.Sprintf("più di %d pull request aperte: gli aggiornamenti delle dipendenze non si leggono, perché l'elenco non sarebbe completo", ghapi.MaxOpenPulls))
	default:
		batches, fp := ghconn.BuildDependencyUpdates(rd.svc, pulls, rd.in.it.Config.UpdateAuthors)
		for _, b := range batches {
			if rd.sc.Full || fp[b.Engine] != rd.cur.Updates[b.Engine] {
				rd.objs.updates = append(rd.objs.updates, b)
			}
		}
		rd.next.Updates = fp
	}
	return nil
}

// readRenovateFile rilegge il file di Renovate quando cambia il ramo principale (una pull request
// unita, la proposta di Regia compresa); un errore è un avviso e la volta dopo si riprova.
func (rd *repoRead) readRenovateFile(ctx context.Context, rn *contract.RenovateConfigRead) error {
	r := rd.r
	if rd.head == "" && r.DefaultBranch != "" {
		cs, err := rd.cl.CombinedStatus(ctx, r.FullName, r.DefaultBranch)
		switch {
		case err != nil:
			if stopsSync(ctx, err) {
				return err
			}
			rd.objs.warnings = append(rd.objs.warnings, "file di Renovate non riletto: "+err.Error())
		default:
			rd.head = cs.SHA
		}
	}
	if rd.head != "" && (rd.sc.Full || rd.head != rd.cur.RenovateSHA) {
		f, err := readRenovateFile(ctx, rd.cl, r.FullName, r.DefaultBranch)
		switch {
		case err != nil:
			if stopsSync(ctx, err) {
				return err
			}
			rd.objs.warnings = append(rd.objs.warnings, "file di Renovate non riletto: "+err.Error())
		default:
			rn.File = f
			rd.next.RenovateSHA = rd.head
		}
	}
	return nil
}

// readBranchesAndPullChecks ricava il ramo principale con le sue pull request e i controlli di queste.
func (rd *repoRead) readBranchesAndPullChecks(ctx context.Context, pulls []ghapi.OpenPull) error {
	r, head := rd.r, rd.head
	var err error
	if head != "" && head != rd.cur.HeadSHA {
		if rd.next.HeadAt, err = rd.cl.CommitTime(ctx, r.FullName, head); err != nil || rd.next.HeadAt.IsZero() {
			if stopsSync(ctx, err) {
				return err
			}
			rd.next.HeadAt = rd.s.o.Now().UTC()
		}
		rd.next.HeadSHA = head
	}
	set, fp := ghconn.BuildBranches(rd.svc, r.DefaultBranch, rd.next.HeadSHA, rd.next.HeadAt, pulls, rd.in.it.Config.UpdateAuthors)
	if rd.sc.Full || fp != rd.cur.Branches {
		rd.objs.branches, rd.next.Branches = &set, fp
	}
	done := rd.cur.PullChecks
	if rd.sc.Full {
		done = nil
	}
	rd.objs.pullChecks, rd.next.PullChecks, err = ghconn.PullChecks(ctx, rd.svc, rd.def, rd.in.verdict, pulls, done, rd.s.o.Now().UTC(), func(ctx context.Context, sha string) ([]profile.CheckRunInput, error) {
		cs, err := rd.cl.CombinedStatus(ctx, r.FullName, sha)
		if err != nil {
			return nil, err
		}
		return statusInputs(cs.Statuses), nil
	})
	if err != nil {
		if stopsSync(ctx, err) {
			return err
		}
		rd.objs.warnings = append(rd.objs.warnings, "controlli delle pull request: "+err.Error())
	}
	return nil
}
