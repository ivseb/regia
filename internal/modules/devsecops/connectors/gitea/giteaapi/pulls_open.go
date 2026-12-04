package giteaapi

import (
	"context"
	"encoding/json"
	"net/url"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

// OpenPulls legge le pull request aperte di un repository (GET /repos/{o}/{r}/pulls?state=open,
// stessa forma di GitHub: ghapi.OpenPull), al massimo max (0 = ghapi.MaxOpenPulls); truncated
// dice che ce n'erano altre.
func (c *Client) OpenPulls(ctx context.Context, repo string, max int) (pulls []ghapi.OpenPull, truncated bool, err error) {
	if max <= 0 {
		max = ghapi.MaxOpenPulls
	}
	q := url.Values{"state": {"open"}}
	err = c.paginate(ctx, repoPath(repo)+"/pulls", q, max/PageSize+1, func(raw json.RawMessage) (bool, error) {
		var x ghapi.OpenPull
		if err := json.Unmarshal(raw, &x); err != nil {
			return true, err
		}
		if len(pulls) == max {
			truncated = true
			return true, nil
		}
		pulls = append(pulls, x)
		return false, nil
	})
	return pulls, truncated, err
}
