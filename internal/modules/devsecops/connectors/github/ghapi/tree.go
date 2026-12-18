package ghapi

import (
	"context"
	"net/url"
)

// SourcePaths reads metadata only. Ignore submodules, links, generated bundles
// and very large trees. A partial response must not be reported as exhaustive.
func (c *Client) SourcePaths(ctx context.Context, repo, commit string) ([]string, bool, error) {
	p, err := repoPath(repo)
	if err != nil {
		return nil, false, err
	}
	var res SourceTree
	if err = c.Get(ctx, p+"/git/trees/"+esc(commit), url.Values{"recursive": {"1"}}, &res); err != nil {
		return nil, false, err
	}
	files, partial := res.Files()
	return files, partial, nil
}

// SourceTree is shared by authenticated integrations and public, read-only Discovery.
type SourceTree struct {
	Tree []struct {
		Path string `json:"path"`
		Type string `json:"type"`
		Mode string `json:"mode"`
		Size int    `json:"size"`
	} `json:"tree"`
	Truncated bool `json:"truncated"`
}

func (res SourceTree) Files() ([]string, bool) {
	var files []string
	for _, f := range res.Tree {
		if f.Type == "blob" && (f.Mode == "100644" || f.Mode == "100755") && f.Size > 0 && f.Size <= 256*1024 {
			files = append(files, f.Path)
			if len(files) == 25000 {
				return files, true
			}
		}
	}
	return files, res.Truncated
}
