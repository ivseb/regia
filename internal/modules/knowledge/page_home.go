package knowledge

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
)

// Recent sono le pagine aggiornate di recente negli spazi leggibili.
type Recent struct {
	Key           string    `json:"key"`
	Title         string    `json:"title"`
	SpaceKey      string    `json:"space_key"`
	SpaceName     string    `json:"space_name"`
	State         string    `json:"state"`
	StateCategory string    `json:"state_category"`
	Controlled    bool      `json:"controlled"`
	UpdatedAt     time.Time `json:"updated_at"`
	UpdatedBy     string    `json:"updated_by"`
}

// Home è la pagina «Documenti»: spazi, pagine recenti, revisioni in scadenza.
type Home struct {
	Spaces      []Space  `json:"spaces"`
	Recent      []Recent `json:"recent"`
	ReviewDue   []Recent `json:"review_due"`
	CanCreate   bool     `json:"can_create"`
	ToReviewFor []Recent `json:"to_review"` // documenti in revisione in cui sono revisore o approvatore
	// Indicatori (indicators.go): revisioni scadute, commenti in linea aperti, campagne di lettura.
	Indicators  Indicators    `json:"indicators"`
	OpenThreads []OpenThread  `json:"open_threads"`
	MyReadings  []MyReading   `json:"my_readings"`
	Campaigns   []CampaignRow `json:"campaigns"`
}

// Home raccoglie spazi e pagine recenti dell'attore.
func (s *Service) Home(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Home, error) {
	spaces, err := s.Spaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	h := &Home{Spaces: spaces, Recent: []Recent{}, ReviewDue: []Recent{}, ToReviewFor: []Recent{},
		OpenThreads: []OpenThread{}, MyReadings: []MyReading{}, Campaigns: []CampaignRow{},
		CanCreate: actor.Has("element.write") || actor.Has("tenant.admin")}
	var ids []string
	for _, sp := range spaces {
		if sp.Rights.Read {
			ids = append(ids, sp.ID)
		}
	}
	if len(ids) == 0 {
		return h, nil
	}
	if err := s.indicators(ctx, tx, actor, ids, h); err != nil {
		return nil, err
	}
	q := knowledgesql.New(tx)
	recent, err := q.HomeRecent(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range recent {
		h.Recent = append(h.Recent, Recent(r))
	}
	due, err := q.HomeReviewDue(ctx, knowledgesql.HomeReviewDueParams{SpaceIds: ids, MaxRows: homeShown})
	if err != nil {
		return nil, err
	}
	for _, r := range due {
		h.ReviewDue = append(h.ReviewDue, Recent(r))
	}
	if actor.MemberID != "" {
		toReview, err := q.HomeToReview(ctx, knowledgesql.HomeToReviewParams{SpaceIds: ids, MemberID: actor.MemberID, MaxRows: homeShown})
		if err != nil {
			return nil, err
		}
		for _, r := range toReview {
			h.ToReviewFor = append(h.ToReviewFor, Recent(r))
		}
	}
	return h, nil
}
