package ghapi

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"time"
)

// OpenPull è una pull request aperta (GET /repos/{r}/pulls?state=open), con il corpo: serve a
// riconoscere quelle dei robot delle dipendenze (Renovate, Dependabot). Gitea ha la stessa forma.
type OpenPull struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	HTMLURL   string    `json:"html_url"`
	Draft     bool      `json:"draft"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Head PullSide `json:"head"`
	Base PullSide `json:"base"`
}

// PullSide è uno dei due rami di una pull request. Repo manca se il fork è stato cancellato.
type PullSide struct {
	Ref  string `json:"ref"`
	SHA  string `json:"sha"`
	Repo *struct {
		FullName string `json:"full_name"`
	} `json:"repo"`
}

// MaxOpenPulls è il tetto di pull request aperte lette per repository a ogni sincronizzazione.
const MaxOpenPulls = 200

// OpenPulls legge le pull request aperte di un repository, dalla più recente, al massimo max
// (0 = MaxOpenPulls); truncated dice che ce n'erano altre.
func (c *Client) OpenPulls(ctx context.Context, full string, max int) (pulls []OpenPull, truncated bool, err error) {
	p, err := repoPath(full)
	if err != nil {
		return nil, false, err
	}
	if max <= 0 {
		max = MaxOpenPulls
	}
	per := min(max+1, 100)
	q := url.Values{"state": {"open"}, "sort": {"created"}, "direction": {"desc"}, "per_page": {strconv.Itoa(per)}}
	err = c.paginate(ctx, p+"/pulls", q, "", max/per+1, func(raw json.RawMessage) (bool, error) {
		var x OpenPull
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
