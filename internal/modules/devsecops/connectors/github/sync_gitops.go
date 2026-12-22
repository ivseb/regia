package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
)

// serviceIndex associa i servizi letti dai file degli ambienti ai repository confermati.
type serviceIndex map[string]contract.Service

func newServiceIndex(repos []repoRow) serviceIndex {
	idx := serviceIndex{}
	for _, r := range repos {
		if !r.Role.Application() {
			continue
		}
		svc := r.service()
		for _, k := range []string{strings.ToLower(r.Name), strings.ToLower(r.ServiceName)} {
			if _, ok := idx[k]; !ok || k == strings.ToLower(r.ServiceName) {
				idx[k] = svc
			}
		}
	}
	return idx
}

func (idx serviceIndex) fingerprint() string {
	keys := make([]string, 0, len(idx))
	for k, v := range idx {
		keys = append(keys, k+"="+v.Name+"/"+v.Application)
	}
	slices.Sort(keys)
	h := sha256.Sum256([]byte(strings.Join(keys, ",")))
	return hex.EncodeToString(h[:8])
}

func (idx serviceIndex) match(es profile.EnvService) (contract.Service, bool) {
	for _, k := range []string{es.Name, es.Key, profile.ImageName(es.Image)} {
		if svc, ok := idx[strings.ToLower(strings.TrimSpace(k))]; ok && k != "" {
			return svc, true
		}
	}
	return contract.Service{}, false
}

// gitopsPass è lo stato condiviso dai passi con cui si legge un repository GitOps.
type gitopsPass struct {
	cl   *ghapi.Client
	spec *profile.GitOpsSpec
	repo string
	head string
	idx  serviceIndex
	full bool
	cur  gitopsCursor
	next *gitopsCursor
}

// gitopsBranch sceglie il ramo da leggere: quello del profilo, poi quello già noto, poi il principale.
func gitopsBranch(ctx context.Context, cl *ghapi.Client, spec *profile.GitOpsSpec, repo string, cur gitopsCursor) (string, error) {
	branch := spec.Branch
	if branch == "" {
		branch = cur.Branch
	}
	if branch == "" {
		rp, err := cl.Repo(ctx, repo)
		if err != nil {
			return "", err
		}
		branch = rp.DefaultBranch
	}
	return branch, nil
}

// gitopsEnvironments elenca gli ambienti: quelli del profilo o le cartelle sotto il percorso base.
func gitopsEnvironments(ctx context.Context, cl *ghapi.Client, spec *profile.GitOpsSpec, repo, head string) ([]string, error) {
	envs := spec.Environments
	if len(envs) > 0 {
		return envs, nil
	}
	base, ok := spec.EnvBase()
	if !ok {
		return nil, errors.New("il percorso degli ambienti non finisce con {environment}: elenca gli ambienti nel profilo")
	}
	entries, err := cl.Dir(ctx, repo, base, head)
	if err != nil {
		return nil, fmt.Errorf("cartella %s: %w", base, err)
	}
	for _, e := range entries {
		if e.Type == "dir" {
			envs = append(envs, e.Name)
		}
	}
	return envs, nil
}

// gitopsFileDeployments traduce un file di ambiente nei deployment dei servizi che contiene.
func (s *Service) gitopsFileDeployments(ctx context.Context, p *gitopsPass, env string, e ghapi.Content) ([]contract.Deployment, []string, error) {
	var warns []string
	raw, _, err := p.cl.File(ctx, p.repo, e.Path, p.head)
	if err != nil {
		return nil, warns, fmt.Errorf("file %s: %w", e.Path, err)
	}
	services, err := p.spec.ParseEnvFile(e.Name, raw)
	if err != nil {
		return nil, []string{err.Error()}, nil
	}
	commit, at, err := p.cl.LastCommitTime(ctx, p.repo, e.Path, p.head)
	if err != nil {
		return nil, warns, err
	}
	if at.IsZero() {
		at, commit = s.o.Now().UTC(), p.head
	}
	if len(commit) > 12 {
		commit = commit[:12]
	}
	var out []contract.Deployment
	for _, es := range services {
		svc, ok := p.idx.match(es)
		if !ok {
			warns = append(warns, fmt.Sprintf("servizio %s in %s senza repository associato", es.Key, env))
			continue
		}
		out = append(out, contract.Deployment{Service: svc, Environment: p.spec.EnvName(env), Version: es.Version, Digest: es.Digest,
			Status: "running", At: at, Source: "gitops", ExternalRef: p.repo + "@" + commit + ":" + e.Path})
	}
	return out, warns, nil
}

// gitopsEnvDeployments legge i file cambiati di una cartella ambiente e aggiorna i cursori dei file.
func (s *Service) gitopsEnvDeployments(ctx context.Context, p *gitopsPass, env string, entries []ghapi.Content) ([]contract.Deployment, []string, error) {
	var warns []string
	var out []contract.Deployment
	for _, e := range entries {
		if e.Type != "file" || !p.spec.MatchFile(e.Name) {
			continue
		}
		p.next.Files[e.Path] = e.SHA
		if !p.full && p.cur.Files[e.Path] == e.SHA {
			continue
		}
		deps, w, err := s.gitopsFileDeployments(ctx, p, env, e)
		warns = append(warns, w...)
		if err != nil {
			return nil, warns, err
		}
		out = append(out, deps...)
	}
	return out, warns, nil
}

// syncGitOps legge lo stato degli ambienti di un repository GitOps.
func (s *Service) syncGitOps(ctx context.Context, cl *ghapi.Client, spec *profile.GitOpsSpec, repo string, cur gitopsCursor, full bool, idx serviceIndex) ([]contract.Deployment, gitopsCursor, []string, error) {
	var warns []string
	branch, err := gitopsBranch(ctx, cl, spec, repo, cur)
	if err != nil {
		return nil, cur, warns, err
	}
	head, err := cl.BranchHead(ctx, repo, branch)
	if err != nil {
		return nil, cur, warns, err
	}
	if cur.Index != idx.fingerprint() {
		full = true
	}
	if !full && head == cur.Head && branch == cur.Branch {
		return nil, cur, warns, nil
	}
	envs, err := gitopsEnvironments(ctx, cl, spec, repo, head)
	if err != nil {
		return nil, cur, warns, err
	}
	next := gitopsCursor{Branch: branch, Head: head, Files: map[string]string{}, Index: idx.fingerprint()}
	p := &gitopsPass{cl: cl, spec: spec, repo: repo, head: head, idx: idx, full: full, cur: cur, next: &next}
	var out []contract.Deployment
	for _, env := range envs {
		dir := spec.EnvPath(env)
		entries, err := cl.Dir(ctx, repo, dir, head)
		if ghapi.IsNotFound(err) {
			warns = append(warns, "cartella "+dir+" assente")
			continue
		}
		if err != nil {
			return nil, cur, warns, fmt.Errorf("cartella %s: %w", dir, err)
		}
		deps, w, err := s.gitopsEnvDeployments(ctx, p, env, entries)
		warns = append(warns, w...)
		if err != nil {
			return nil, cur, warns, err
		}
		out = append(out, deps...)
	}
	return out, next, warns, nil
}
