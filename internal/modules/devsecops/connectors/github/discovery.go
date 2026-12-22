package github

import (
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/contract"
)

// DiscoveryFile uses a read at a pinned commit. The caller verifies the dedicated
// repository allowlist and the actor's access before and after the network round trip.
func (s *Service) DiscoveryFile(ctx context.Context, tenant string, target SourceTarget, file string) (string, string, error) {
	invalid := errors.New("file non disponibile per Discovery")
	if !safeDiscoveryPath(file) {
		return "", "", invalid
	}
	source, err := s.discoverySource(ctx, tenant, target)
	if err != nil || !slices.Contains(source.paths, file) {
		return "", "", invalid
	}
	b, err := source.read(file)
	if err != nil || !safeContent(b) {
		return "", "", invalid
	}
	return string(b), source.sha, nil
}

var sensitiveContent = regexp.MustCompile(`(?i)-----BEGIN [^\n]*PRIVATE KEY|(?:password|client_secret|api[_-]?key|access[_-]?token)\s*["']?\s*[:=]+\s*["'][^"'\n]{6,}|gh[pousr]_[a-z0-9]{20,}|AKIA[A-Z0-9]{16}|AIza[\w-]{30,}`)

func safeContent(b []byte) bool {
	return len(b) > 0 && len(b) <= 256*1024 && utf8.Valid(b) && !sensitiveContent.Match(b)
}
func safeDiscoveryPath(file string) bool {
	if file == "" || len(file) > 260 || path.IsAbs(file) || path.Clean(file) != file || (strings.HasPrefix(file, ".") && !workflowPath.MatchString(file)) || strings.Contains(file, "/.") || strings.ContainsAny(file, "\\%?#:\n\r") {
		return false
	}
	lower := "/" + strings.ToLower(file)
	for _, skip := range []string{"/vendor/", "/generated/", "/fixtures/", "/testdata/", "/coverage/", "/keys/", "/secrets/", "/auth-token/", "/dist/", "/node_modules/", "/build/", "/test-results/", "secret", "credential", "password", "private_key", ".min."} {
		if strings.Contains(lower, skip) {
			return false
		}
	}
	if workflowPath.MatchString(file) {
		return true
	}
	switch path.Ext(lower) {
	case ".md", ".go", ".ts", ".tsx", ".java", ".cs", ".kt", ".py", ".rs", ".js", ".rb", ".php", ".sql", ".txt", ".swift", ".cpp", ".scala", ".vue", ".cbl", ".cob", ".jsx", ".cshtml", ".c", ".h", ".dart", ".html":
		return true
	}
	return false
}

// Evidence è un passaggio di codice trovato in un repository (percorso, commit e riga) che la Discovery cita come prova.
type Evidence struct {
	Ref    string `json:"ref,omitempty"`
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Commit string `json:"commit"`
	Text   string `json:"text"`
	Line   int    `json:"line"`
	Via    string `json:"via,omitempty"`
}

func rankPaths(paths, terms []string) []string {
	type scored struct {
		name  string
		score int
	}
	var ranked []scored
	for _, p := range paths {
		if !safeDiscoveryPath(p) {
			continue
		}
		score := pathScore(p, terms)
		if score > 0 {
			ranked = append(ranked, scored{p, score})
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score == ranked[j].score {
			return ranked[i].name < ranked[j].name
		}
		return ranked[i].score > ranked[j].score
	})
	var out []string
	for _, p := range ranked[:min(5, len(ranked))] {
		out = append(out, p.name)
	}
	return out
}

// Only the selected, allowlisted repository is read. No clone, no checkout,
// no execution and no indexing of unrelated source files.
func (s *Service) DiscoverEvidence(ctx context.Context, tenant string, target SourceTarget, terms []string, deep bool) ([]Evidence, bool, error) {
	src, err := s.discoverySource(ctx, tenant, target)
	if err != nil {
		return nil, false, err
	}
	if target.Role == contract.Pipeline {
		terms = append(slices.Clone(terms), "workflows")
	}
	s.prepareIndex(src, tenant, target, terms)
	files, partial, err := walkEvidence(ctx, target.Name, src.sha, src.paths, terms, src.partial, src.read)
	if err == nil {
		files, partial, err = expandEvidence(ctx, src, target.Name, files, terms, partial, deep)
	}
	for i := range files {
		files[i].Ref = target.Reference()
		if workflowPath.MatchString(files[i].Path) {
			files[i].Line = workflowLine(files[i].Text)
		}
	}
	return files, partial, err
}

type discoverySource struct {
	blobs   map[string]string
	hints   []string
	visited map[string][]byte
	sha     string
	paths   []string
	partial bool
	read    func(string) ([]byte, error)
}

func (s *Service) discoverySource(ctx context.Context, tenant string, target SourceTarget) (*discoverySource, error) {
	repo := target.Name
	if !ValidSourceBranch(target.Branch) || target.Commit != "" && !commitHash.MatchString(target.Commit) {
		return nil, ErrRepoNotFound
	}
	if name, ok := PublicDiscoveryRepo(repo); ok {
		hc, err := s.httpClient(ghapi.Public, "")
		if err != nil {
			return nil, err
		}
		return s.readPublic(ctx, hc, tenant, name, target.Reference())
	}
	it, sec, err := s.sourceClient(ctx, tenant, target)
	if err != nil {
		return nil, err
	}
	cl, err := s.client(it.ID, it.Config, sec)
	if err != nil {
		return nil, err
	}
	sha := target.Commit
	if sha == "" {
		sha, err = cl.BranchHead(ctx, repo, target.Branch)
		if err != nil {
			return nil, err
		}
	}
	if !commitHash.MatchString(sha) {
		return nil, ErrRepoNotFound
	}
	tree, err := cl.SourceIndex(ctx, repo, sha)
	if err != nil {
		return nil, err
	}
	files, partial := tree.Files()
	if target.Ref == "" || (target.Role != contract.Pipeline && target.Role != contract.ApplicationCode) {
		files = slices.DeleteFunc(files, workflowPath.MatchString)
	}
	return &discoverySource{sha: sha, paths: files, blobs: tree.Blobs(), partial: partial, read: func(file string) ([]byte, error) {
		b, _, err := cl.File(ctx, repo, file, sha)
		if workflowPath.MatchString(file) {
			b = workflowOutline(b)
		}
		return b, err
	}}, nil
}
