package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
	"regia/internal/platform/sqlval"
)

// Option è un'alternativa fra cui scegliere. Who dice quali aree la chiedono; Cites sono le fonti da cui viene.
type Option struct {
	Text  string   `json:"text"`
	Who   string   `json:"who"`
	Cites []string `json:"cites"`
}

// Decision è una scelta da fare su una cosa da capire. Chosen è la posizione dell'alternativa scelta, nil finché è aperta.
type Decision struct {
	ID        string     `json:"id"`
	TopicID   string     `json:"topic_id"`
	Question  string     `json:"question"`
	Options   []Option   `json:"options"`
	Chosen    *int       `json:"chosen"`
	DecidedBy string     `json:"decided_by"`
	DecidedAt *time.Time `json:"decided_at"`
	Rev       int        `json:"rev"`
	Name      string     `json:"name"`
	At        time.Time  `json:"at"`
}

// Need è una cosa che serve, scritta nel documento sotto ciò che si è capito. Da qui nascono le richieste.
type Need struct {
	ID      string    `json:"id"`
	TopicID string    `json:"topic_id"`
	Text    string    `json:"text"`
	Note    string    `json:"note"`
	Rev     int       `json:"rev"`
	Name    string    `json:"name"`
	At      time.Time `json:"at"`
}

// TopicVersion è il testo di una cosa da capire prima di una modifica.
type TopicVersion struct {
	Version int       `json:"version"`
	Title   string    `json:"title"`
	Known   string    `json:"known"`
	Name    string    `json:"name"`
	At      time.Time `json:"at"`
}

const maxCites = 80

var citeRef = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}:[0-9]{1,6}$`)

func validCites(refs []string) bool {
	return len(refs) <= maxCites && !slices.ContainsFunc(refs, func(r string) bool { return !citeRef.MatchString(r) })
}

// Valid controlla una scelta: da due a sei alternative, e quella scelta deve essere fra loro. Una decisione presa
// parlando può averne una sola.
func (d Decision) Valid() bool {
	if !Valid(d.Question, 240) || len(d.Options) < 2 && d.Rev == 0 || len(d.Options) == 0 || len(d.Options) > 6 || d.Chosen != nil && (*d.Chosen < 0 || *d.Chosen >= len(d.Options)) {
		return false
	}
	return !slices.ContainsFunc(d.Options, func(o Option) bool { return !Valid(o.Text, 600) || !within(o.Who, 240) || !validCites(o.Cites) })
}

// Valid controlla i limiti di una cosa che serve: 500 caratteri, come un requisito della richiesta.
func (n Need) Valid() bool { return Valid(n.Text, 500) && within(n.Note, 1000) }

// SharedCites tiene dei riferimenti solo quelli a fonti comuni di questa Discovery: una fonte può essere stata
// eliminata o tornata personale dopo che il testo l'ha citata.
func SharedCites(ctx context.Context, tx pgx.Tx, id string, refs []string) ([]string, error) {
	out := []string{}
	for _, ref := range refs {
		ok, err := PublicSourceExists(ctx, tx, id, ref)
		if err != nil {
			return nil, err
		}
		if ok && !slices.Contains(out, ref) {
			out = append(out, ref)
		}
	}
	return out, nil
}

func loadDecisions(ctx context.Context, q *discoverysql.Queries, id string) ([]Decision, error) {
	rows, err := q.Decisions(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Decision, len(rows))
	for i, r := range rows {
		out[i] = Decision{ID: r.ID, TopicID: r.TopicID, Question: r.Question, DecidedBy: r.DecidedBy, DecidedAt: instant(r.DecidedAt), Rev: int(r.Rev), Name: r.Name, At: r.At.Time}
		if r.Chosen != nil {
			chosen := int(*r.Chosen)
			out[i].Chosen = &chosen
		}
		if err := json.Unmarshal(r.Options, &out[i].Options); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func loadNeeds(ctx context.Context, q *discoverysql.Queries, id string) ([]Need, error) {
	rows, err := q.Needs(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Need, len(rows))
	for i, r := range rows {
		out[i] = Need{ID: r.ID, TopicID: r.TopicID, Text: r.Text, Note: r.Note, Rev: int(r.Rev), Name: r.Name, At: r.At.Time}
	}
	return out, nil
}

// SaveDecision crea (rev 0) o modifica una scelta e allinea lo stato dell'argomento: da decidere finché ne resta una
// aperta, chiaro quando è presa l'ultima. false se nel frattempo è cambiata o non c'è più.
func SaveDecision(ctx context.Context, tx pgx.Tx, id string, d Decision) (bool, error) {
	options, err := json.Marshal(d.Options)
	if err != nil {
		return false, err
	}
	q := discoverysql.New(tx)
	if d.Rev == 0 {
		err = q.InsertDecision(ctx, discoverysql.InsertDecisionParams{DiscoveryID: id, ID: d.ID, TopicID: d.TopicID, Question: d.Question, Options: options})
	} else {
		var rev int32
		if rev, err = sqlval.Int32(d.Rev); err != nil {
			return false, err
		}
		var chosen *int32
		if d.Chosen != nil {
			v, err := sqlval.Int32(*d.Chosen)
			if err != nil {
				return false, err
			}
			chosen = &v
		}
		var n int64
		n, err = q.UpdateDecision(ctx, discoverysql.UpdateDecisionParams{DiscoveryID: id, ID: d.ID, TopicID: d.TopicID, Question: d.Question, Options: options, Chosen: chosen, Rev: rev})
		if err == nil && n != 1 {
			return false, nil
		}
	}
	if err != nil {
		return false, err
	}
	return true, q.SyncTopicState(ctx, discoverysql.SyncTopicStateParams{DiscoveryID: id, TopicID: d.TopicID, Settled: d.Chosen != nil})
}

// DeleteDecision elimina una scelta; se era l'ultima aperta l'argomento torna fra quelli di cui si sa poco.
func DeleteDecision(ctx context.Context, tx pgx.Tx, id, decision string, rev int) (bool, error) {
	v, err := sqlval.Int32(rev)
	if err != nil {
		return false, err
	}
	q := discoverysql.New(tx)
	topic, err := q.DeleteDecision(ctx, discoverysql.DeleteDecisionParams{DiscoveryID: id, ID: decision, Rev: v})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, q.SyncTopicState(ctx, discoverysql.SyncTopicStateParams{DiscoveryID: id, TopicID: topic})
}

// SaveNeed crea (rev 0) o modifica una cosa che serve; false se nel frattempo è cambiata o non c'è più.
func SaveNeed(ctx context.Context, tx pgx.Tx, id string, n Need) (bool, error) {
	q := discoverysql.New(tx)
	if n.Rev == 0 {
		return true, q.InsertNeed(ctx, discoverysql.InsertNeedParams{DiscoveryID: id, ID: n.ID, TopicID: n.TopicID, Text: n.Text, Note: n.Note})
	}
	rev, err := sqlval.Int32(n.Rev)
	if err != nil {
		return false, err
	}
	rows, err := q.UpdateNeed(ctx, discoverysql.UpdateNeedParams{DiscoveryID: id, ID: n.ID, TopicID: n.TopicID, Text: n.Text, Note: n.Note, Rev: rev})
	return rows == 1, err
}

// DeleteNeed elimina una cosa che serve; le richieste già nate da lei restano.
func DeleteNeed(ctx context.Context, tx pgx.Tx, id, need string, rev int) (bool, error) {
	v, err := sqlval.Int32(rev)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).DeleteNeed(ctx, discoverysql.DeleteNeedParams{DiscoveryID: id, ID: need, Rev: v})
	return n == 1, err
}

// TopicVersions legge i testi precedenti di una cosa da capire, dal più recente.
func TopicVersions(ctx context.Context, tx pgx.Tx, id, topic string) ([]TopicVersion, error) {
	rows, err := discoverysql.New(tx).TopicVersions(ctx, discoverysql.TopicVersionsParams{DiscoveryID: id, TopicID: topic})
	if err != nil {
		return nil, err
	}
	out := make([]TopicVersion, len(rows))
	for i, r := range rows {
		out[i] = TopicVersion{Version: int(r.Version), Title: r.Title, Known: r.Known, Name: r.Name, At: r.At.Time}
	}
	return out, nil
}
