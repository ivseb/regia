package ghapi

import (
	"context"
	"encoding/json"
	"net/url"
	"time"
)

// Workflow è una pipeline di GitHub Actions (GET /repos/{r}/actions/workflows).
type Workflow struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	State     string    `json:"state"` // active | disabled_manually | disabled_inactivity | ...
	HTMLURL   string    `json:"html_url"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Workflows elenca i workflow di un repository. Serve il permesso «Actions» in lettura: senza,
// GitHub risponde 403 (IsForbidden) e chi chiama lo dice senza fermare la sincronizzazione.
func (c *Client) Workflows(ctx context.Context, full string) ([]Workflow, error) {
	p, err := repoPath(full)
	if err != nil {
		return nil, err
	}
	var out []Workflow
	err = c.paginate(ctx, p+"/actions/workflows", url.Values{"per_page": {"100"}}, "workflows", 2, func(raw json.RawMessage) (bool, error) {
		var w Workflow
		if err := json.Unmarshal(raw, &w); err != nil {
			return true, err
		}
		out = append(out, w)
		return false, nil
	})
	return out, err
}
