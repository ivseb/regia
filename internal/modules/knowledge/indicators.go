package knowledge

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/collab"
	"regia/internal/modules/knowledge/internal/knowledgesql"
)

// Indicatori della home di Knowledge: revisioni scadute, commenti aperti, campagne di
// lettura. Si contano solo le pagine degli spazi che l'attore può leggere.

// homeShown è quante righe al massimo porta ogni elenco della home: i numeri in alto si aprono su quegli elenchi, che
// devono quindi contenere tutto ciò che i numeri contano. Il client li divide in pagine.
const homeShown = 500

// Indicators sono i numeri in alto nella home.
type Indicators struct {
	ReviewOverdue    int `json:"review_overdue"`    // revisioni periodiche scadute
	ReviewSoon       int `json:"review_soon"`       // in scadenza entro 30 giorni
	OpenThreads      int `json:"open_threads"`      // discussioni in linea aperte
	OrphanThreads    int `json:"orphan_threads"`    // di cui senza più il testo citato
	CampaignsActive  int `json:"campaigns_active"`  // campagne di lettura attive
	CampaignsOverdue int `json:"campaigns_overdue"` // di cui scadute
	ReadingsMissing  int `json:"readings_missing"`  // conferme ancora mancanti
	MyReadings       int `json:"my_readings"`       // quelle che toccano a me
}

// OpenThread è una discussione in linea aperta, per l'elenco della home.
type OpenThread struct {
	ThreadID  string    `json:"thread_id"`
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	SpaceKey  string    `json:"space_key"`
	Quote     string    `json:"quote"`
	Excerpt   string    `json:"excerpt"`
	Author    string    `json:"author"`
	Replies   int       `json:"replies"`
	Orphan    bool      `json:"orphan"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MyReading è una conferma di lettura che aspetta me.
type MyReading struct {
	Key      string  `json:"key"`
	Title    string  `json:"title"`
	SpaceKey string  `json:"space_key"`
	Name     string  `json:"name"`
	Version  int     `json:"version"`
	Due      *string `json:"due"`
	Overdue  bool    `json:"overdue"`
}

// CampaignRow è una campagna attiva con l'avanzamento.
type CampaignRow struct {
	Key       string  `json:"key"`
	Title     string  `json:"title"`
	SpaceKey  string  `json:"space_key"`
	Name      string  `json:"name"`
	Version   int     `json:"version"`
	Due       *string `json:"due"`
	Total     int     `json:"total"`
	Confirmed int     `json:"confirmed"`
	Overdue   bool    `json:"overdue"`
}

func (s *Service) indicators(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceIDs []string, h *Home) error {
	h.Indicators = Indicators{}
	h.OpenThreads = []OpenThread{}
	h.MyReadings = []MyReading{}
	h.Campaigns = []CampaignRow{}
	in := &h.Indicators
	q := knowledgesql.New(tx)
	reviews, err := q.ReviewCounts(ctx, spaceIDs)
	if err != nil {
		return err
	}
	in.ReviewOverdue, in.ReviewSoon = int(reviews.Overdue), int(reviews.Soon)
	threads, err := q.ThreadCounts(ctx, spaceIDs)
	if err != nil {
		return err
	}
	in.OpenThreads, in.OrphanThreads = int(threads.OpenThreads), int(threads.OrphanThreads)
	if h.OpenThreads, err = openThreads(ctx, q, spaceIDs); err != nil {
		return err
	}
	campaigns, err := q.CampaignCounts(ctx, spaceIDs)
	if err != nil {
		return err
	}
	in.CampaignsActive, in.CampaignsOverdue = int(campaigns.Active), int(campaigns.Overdue)
	missing, err := q.ReadingsMissing(ctx, spaceIDs)
	if err != nil {
		return err
	}
	in.ReadingsMissing = int(missing)
	readings, err := q.MyReadings(ctx, knowledgesql.MyReadingsParams{SpaceIds: spaceIDs, MemberID: actor.MemberID, MaxRows: homeShown})
	if err != nil {
		return err
	}
	for _, r := range readings {
		h.MyReadings = append(h.MyReadings, myReadingOf(r))
	}
	in.MyReadings = len(h.MyReadings)
	progress, err := q.CampaignProgress(ctx, knowledgesql.CampaignProgressParams{SpaceIds: spaceIDs, MaxRows: homeShown})
	if err != nil {
		return err
	}
	for _, r := range progress {
		h.Campaigns = append(h.Campaigns, CampaignRow{Key: r.Key, Title: r.Title, SpaceKey: r.SpaceKey, Name: r.Name, Version: int(r.Version), Due: r.Due,
			Total: int(r.Total), Confirmed: int(r.Confirmed), Overdue: r.Overdue && r.Confirmed < r.Total})
	}
	return nil
}

func myReadingOf(r knowledgesql.MyReadingsRow) MyReading {
	return MyReading{Key: r.Key, Title: r.Title, SpaceKey: r.SpaceKey, Name: r.Name, Version: int(r.Version), Due: r.Due, Overdue: r.Overdue}
}

// openThreads elenca le discussioni aperte più recenti, con citazione ed estratto accorciati.
func openThreads(ctx context.Context, q *knowledgesql.Queries, spaceIDs []string) ([]OpenThread, error) {
	rows, err := q.OpenThreads(ctx, knowledgesql.OpenThreadsParams{SpaceIds: spaceIDs, MaxRows: homeShown})
	if err != nil {
		return nil, err
	}
	out := make([]OpenThread, len(rows))
	for i, r := range rows {
		out[i] = OpenThread{ThreadID: r.ThreadID, Key: r.Key, Title: r.Title, SpaceKey: r.SpaceKey, Quote: collab.Excerpt(r.Quote, 100),
			Excerpt: collab.Excerpt(r.Body, 140), Author: r.Author, Replies: int(r.Replies), Orphan: r.Orphan, UpdatedAt: r.CreatedAt}
	}
	return out, nil
}
