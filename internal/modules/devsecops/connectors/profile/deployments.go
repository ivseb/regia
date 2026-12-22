package profile

import (
	"path"
	"strings"
	"time"

	"regia/internal/modules/devsecops/contract"
)

// DeploymentVersion legge la versione di un deployment (documento JSON di GitHub).
func (d *Definition) DeploymentVersion(dep any) (version, digest string) {
	vp, dp := Path{"payload.version", "ref"}, Path{"payload.digest"}
	if d != nil && d.Deployments != nil {
		if len(d.Deployments.Version) > 0 {
			vp = d.Deployments.Version
		}
		if len(d.Deployments.Digest) > 0 {
			dp = d.Deployments.Digest
		}
	}
	version = vp.Text(dep)
	if strings.HasPrefix(version, "v") && len(version) > 1 && version[1] >= '0' && version[1] <= '9' {
		version = version[1:]
	}
	return version, dp.Text(dep)
}

// DeploymentEnv traduce il nome di un ambiente della Deployments API.
func (d *Definition) DeploymentEnv(env string) string {
	if d != nil && d.Deployments != nil {
		if n, ok := d.Deployments.Environments[env]; ok && n != "" {
			return n
		}
	}
	return env
}

// DeploymentsEnabled dice se leggere la Deployments API.
func (d *Definition) DeploymentsEnabled() bool {
	return d == nil || d.Deployments == nil || !d.Deployments.Disabled
}

// DeploymentsMax è il numero di deployment recenti letti per repository.
func (d *Definition) DeploymentsMax() int {
	if d != nil && d.Deployments != nil && d.Deployments.Max > 0 {
		return d.Deployments.Max
	}
	return 30
}

// DeploymentStatus traduce lo stato di GitHub in quello del contratto.
func DeploymentStatus(state string) string {
	switch state {
	case "success", "inactive":
		return "succeeded" // inactive: sostituito da un deploy più recente, era andato a buon fine
	case "failure", "error":
		return "failed"
	}
	return "running" // queued, pending, in_progress
}

// CheckRunInput è un check run di GitHub già letto.
type CheckRunInput struct {
	ID          string
	Name        string
	Status      string // queued | in_progress | completed
	Conclusion  string
	URL         string
	Summary     string
	CompletedAt time.Time
}

// MatchesVerdict dice se il nome di un check run è il verdetto configurato.
func MatchesVerdict(name, verdict string) bool {
	if verdict == "" {
		return false
	}
	name, verdict = strings.ToLower(strings.TrimSpace(name)), strings.ToLower(strings.TrimSpace(verdict))
	return name == verdict || strings.HasSuffix(name, " / "+verdict)
}

// BuildCheckRun compone l'esito complessivo dei controlli di un commit. ready è falso se
// i controlli non sono ancora conclusi (il verdetto, o tutti se il verdetto non c'è).
func (d *Definition) BuildCheckRun(svc contract.Service, sha, ref string, runs []CheckRunInput, verdict string) (contract.CheckRun, bool) {
	var spec ChecksSpec
	if d != nil && d.Checks != nil {
		spec = *d.Checks
	}
	if verdict == "" {
		verdict = spec.Verdict
	}
	cr := contract.CheckRun{Service: svc, Commit: sha, Ref: ref, Checks: []contract.CheckResult{}}
	var verdictRun *CheckRunInput
	allDone := true
	anyFailed := false
	seen := map[string]bool{}
	for i := range runs {
		r := runs[i]
		if ignored(spec.Ignore, r.Name) {
			continue
		}
		if MatchesVerdict(r.Name, verdict) {
			verdictRun = &runs[i]
			continue
		}
		name := r.Name
		if n, ok := spec.Names[r.Name]; ok && n != "" {
			name = n
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		outcome := "not_run"
		if r.Status == "completed" {
			outcome = Outcome(r.Conclusion, nil)
		} else {
			allDone = false
		}
		if outcome == "failed" {
			anyFailed = true
		}
		cr.Checks = append(cr.Checks, contract.CheckResult{Name: name, Outcome: outcome, URL: r.URL, Summary: r.Summary})
		if r.CompletedAt.After(cr.At) {
			cr.At = r.CompletedAt
		}
	}
	if verdictRun != nil {
		cr.RunID, cr.URL = verdictRun.ID, verdictRun.URL
		if verdictRun.Status != "completed" {
			return cr, false
		}
		cr.Verdict = "failed"
		if Outcome(verdictRun.Conclusion, nil) == "passed" {
			cr.Verdict = "passed"
		}
		if verdictRun.CompletedAt.After(cr.At) {
			cr.At = verdictRun.CompletedAt
		}
		return cr, true
	}
	if !allDone || len(cr.Checks) == 0 {
		return cr, false
	}
	cr.Verdict = "passed"
	if anyFailed {
		cr.Verdict = "failed"
	}
	return cr, true
}

func ignored(globs []string, name string) bool {
	for _, g := range globs {
		if ok, _ := path.Match(g, name); ok {
			return true
		}
	}
	return false
}
