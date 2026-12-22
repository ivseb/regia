package ghapi

import (
	"context"
	"net/url"
)

// SourcePaths reads metadata only. Ignore submodules, links, generated bundles
// and very large trees. A partial response must not be reported as exhaustive.
func (c *Client) SourcePaths(ctx context.Context, repo, commit string) ([]string, bool, error) {
	res, err := c.SourceIndex(ctx, repo, commit)
	if err != nil {
		return nil, false, err
	}
	files, partial := res.Files()
	return files, partial, nil
}

// SourceIndex legge in una sola chiamata ricorsiva l'albero git del commit; se è troppo grande GitHub lo tronca (Truncated).
func (c *Client) SourceIndex(ctx context.Context, repo, commit string) (SourceTree, error) {
	p, err := repoPath(repo)
	if err != nil {
		return SourceTree{}, err
	}
	var res SourceTree
	if err = c.Get(ctx, p+"/git/trees/"+esc(commit), url.Values{"recursive": {"1"}}, &res); err != nil {
		return SourceTree{}, err
	}
	return res, nil
}

// SourceTree is shared by authenticated integrations and public, read-only Discovery.
type SourceTree struct {
	Tree []struct {
		SHA  string `json:"sha"`
		Path string `json:"path"`
		Type string `json:"type"`
		Mode string `json:"mode"`
		Size int    `json:"size"`
	} `json:"tree"`
	Truncated bool `json:"truncated"`
}

// Files elenca i file normali (non link né sottomoduli) da 1 byte a 256 KB, al più 25000; il secondo valore è true se l'elenco è incompleto.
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

// I file invariati conservano lo stesso identificativo anche quando cambia il ramo.
func (res SourceTree) Blobs() map[string]string {
	out := map[string]string{}
	for _, f := range res.Tree {
		if len(out) == 25000 {
			break
		}
		if f.Type == "blob" && f.SHA != "" {
			out[f.Path] = f.SHA
		}
	}
	return out
}
