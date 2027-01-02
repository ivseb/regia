package knowledge

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
)

// Ricerca full-text dentro uno spazio, con estratti evidenziati. Le corrispondenze arrivano
// dall'indice GIN tramite fts_match e fts_match_prefix (sotto RLS non si usa @@ direttamente,
// migrazione 0006): parole intere con la radice italiana e prefissi mentre si scrive. Gli
// estratti li calcola ts_headline sulle sole pagine trovate.

// Segment è un pezzo di estratto; Hit = parola cercata.
type Segment struct {
	Text string `json:"t"`
	Hit  bool   `json:"hit,omitempty"`
}

// SearchHit è una pagina trovata.
type SearchHit struct {
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	Excerpt   []Segment `json:"excerpt"`
	UpdatedAt time.Time `json:"updated_at"`
}

const (
	hlStart = "\x02"
	hlStop  = "\x03"
)

// prefixQuery costruisce "parola:* & altra:*" (lettere e cifre, al massimo 8 parole).
func prefixQuery(q string) string {
	var parts []string
	for _, w := range strings.FieldsFunc(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(parts) == 8 {
			break
		}
		parts = append(parts, w+":*")
	}
	return strings.Join(parts, " & ")
}

// searchShown è quante pagine mostra una ricerca, dalla più pertinente.
const searchShown = 50

// Search cerca nelle pagine dello spazio (titolo e testo). more dice che ce ne sono altre oltre quelle restituite.
func (s *Service) Search(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey, query string) (hits []SearchHit, more bool, err error) {
	sp, err := s.readableSpace(ctx, tx, actor, spaceKey)
	if err != nil {
		return nil, false, err
	}
	out := []SearchHit{}
	query = strings.TrimSpace(query)
	prefix := prefixQuery(query)
	if len([]rune(query)) < 2 || prefix == "" {
		return out, false, nil
	}
	q := knowledgesql.New(tx)
	typeID, err := q.PageTypeID(ctx, TypePage)
	if err != nil {
		return nil, false, err
	}
	ids, err := q.MatchPageIDs(ctx, knowledgesql.MatchPageIDsParams{Query: query, Prefix: prefix, TypeID: typeID, SpaceID: sp.ID})
	if err != nil || len(ids) == 0 {
		return out, false, err
	}
	opts := "StartSel=" + hlStart + ", StopSel=" + hlStop + ", MaxWords=28, MinWords=10, MaxFragments=2, FragmentDelimiter=" + " … "
	rows, err := q.SearchPages(ctx, knowledgesql.SearchPagesParams{Ids: ids, Prefix: prefix, Options: opts, Query: query, MaxRows: searchShown + 1})
	if err != nil {
		return nil, false, err
	}
	if more = len(rows) > searchShown; more {
		rows = rows[:searchShown]
	}
	for _, r := range rows {
		out = append(out, SearchHit{Key: r.Key, Title: r.Title, State: r.State, Excerpt: segments(r.Excerpt), UpdatedAt: r.UpdatedAt})
	}
	return out, more, nil
}

// segments divide l'estratto di ts_headline nei pezzi evidenziati e no.
func segments(hl string) []Segment {
	var out []Segment
	for hl != "" {
		i := strings.Index(hl, hlStart)
		if i < 0 {
			out = append(out, Segment{Text: hl})
			break
		}
		if i > 0 {
			out = append(out, Segment{Text: hl[:i]})
		}
		hl = hl[i+len(hlStart):]
		j := strings.Index(hl, hlStop)
		if j < 0 {
			out = append(out, Segment{Text: hl, Hit: true})
			break
		}
		out = append(out, Segment{Text: hl[:j], Hit: true})
		hl = hl[j+len(hlStop):]
	}
	if out == nil {
		out = []Segment{}
	}
	return out
}
