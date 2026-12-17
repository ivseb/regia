package github

import (
	"context"
	"errors"
	"path"
	"strings"
	"unicode/utf8"
)

// DiscoveryFile uses a read at a pinned commit. The caller verifies the dedicated
// repository allowlist and the actor's access before and after the network round trip.
func (s *Service) DiscoveryFile(ctx context.Context, tenant, repo, file string) (string, string, error) {
	invalid := errors.New("file non disponibile per Discovery")
	if file == "" || len(file) > 260 || path.IsAbs(file) || path.Clean(file) != file || strings.HasPrefix(file, ".") || strings.Contains(file, "/.") || strings.ContainsAny(file, "\\%?#:") {
		return "", "", invalid
	}
	switch strings.ToLower(path.Ext(file)) {
	case ".md", ".go", ".ts", ".tsx", ".java", ".cs", ".kt", ".py", ".rs", ".js", ".rb", ".php", ".sql", ".txt":
	default:
		return "", "", invalid
	}
	r, it, sec, err := s.renovateRepo(ctx, tenant, repo)
	if err != nil {
		return "", "", invalid
	}
	cl, err := s.client(r.integrationID, it.Config, sec)
	if err != nil {
		return "", "", invalid
	}
	commit, err := cl.BranchHead(ctx, r.fullName, r.branch)
	if err != nil {
		return "", "", invalid
	}
	b, _, err := cl.File(ctx, r.fullName, file, commit)
	if err != nil || len(b) > 256*1024 || !utf8.Valid(b) {
		return "", "", invalid
	}
	return string(b), commit, nil
}
