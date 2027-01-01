package discovery

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/modules/discovery/internal/discoverysql"
	"regia/internal/platform/sqlval"
)

// Topic è una cosa da capire: ciò che se ne sa finora, con le fonti da cui viene, e se è chiara, aperta o da decidere.
type Topic struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Known    string    `json:"known"`
	State    string    `json:"state"`
	Cites    []string  `json:"cites"`
	Position int       `json:"position"`
	Rev      int       `json:"rev"`
	Name     string    `json:"name"`
	At       time.Time `json:"at"`
}

// Lead è una pista per capire un argomento. SuggestedBy è testo libero: chi indica una strada
// spesso non ha un account.
type Lead struct {
	ID           string     `json:"id"`
	TopicID      string     `json:"topic_id"`
	ParentID     string     `json:"parent_id"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	Note         string     `json:"note"`
	SuggestedBy  string     `json:"suggested_by"`
	State        string     `json:"state"`
	WaitingSince *time.Time `json:"waiting_since"`
	Rev          int        `json:"rev"`
	Name         string     `json:"name"`
	At           time.Time  `json:"at"`
}

// Question è una domanda preparata per un incontro.
type Question struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Material sono i dati che accompagnano una fonte: argomento, quando, con chi, di quale area, domande e file originale.
type Material struct {
	SourceID  string     `json:"source_id"`
	TopicID   string     `json:"topic_id"`
	MeetingID string     `json:"meeting_id"`
	HeldAt    *time.Time `json:"held_at"`
	People    string     `json:"people"`
	Area      string     `json:"area"`
	Questions []Question `json:"questions"`
	FileName  string     `json:"file_name"`
	FileSize  int64      `json:"file_size"`
	Rev       int        `json:"rev"`
}

// MaterialFile individua il file originale di una fonte nell'archivio degli allegati.
type MaterialFile struct {
	Name   string
	Mime   string
	Size   int64
	SHA256 string
}

// SourceHit è una fonte che contiene il testo cercato, con il passaggio trovato.
type SourceHit struct {
	ID      string `json:"id"`
	Passage string `json:"passage"`
}

// Notebook è il quaderno di una Discovery così come lo vede chi lo apre.
type Notebook struct {
	Topics    []Topic
	Leads     []Lead
	Materials []Material
	Decisions []Decision
	Needs     []Need
}

func within(s string, max int) bool { return s == "" || Valid(s, max) }

// Valid controlla titolo, testo e stato di una cosa da capire.
func (t Topic) Valid() bool {
	return Valid(t.Title, 160) && within(t.Known, 32000) && validCites(t.Cites) && slices.Contains([]string{"open", "undecided", "clear"}, t.State)
}

// Valid controlla tipo, stato e limiti di una pista. Solo un'ipotesi può essere da confermare.
func (l Lead) Valid() bool {
	if !slices.Contains([]string{"person", "office", "supplier", "former", "document", "idea"}, l.Kind) ||
		!slices.Contains([]string{"todo", "waiting", "done", "dead", "unconfirmed"}, l.State) {
		return false
	}
	return (l.State != "unconfirmed" || l.Kind == "idea") && Valid(l.Title, 240) && within(l.Note, 4000) && within(l.SuggestedBy, 160)
}

// Valid controlla i dati di una fonte: al più 40 domande di 400 caratteri.
func (m Material) Valid() bool {
	if !within(m.People, 400) || !within(m.Area, 160) || len(m.Questions) > 40 {
		return false
	}
	return !slices.ContainsFunc(m.Questions, func(q Question) bool { return !Valid(q.Text, 400) || utf8.RuneCountInString(q.Text) > 400 })
}

func instant(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func timestamp(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// LoadNotebook legge cose da capire, piste e dati delle fonti visibili alla persona.
func LoadNotebook(ctx context.Context, tx pgx.Tx, id string) (Notebook, error) {
	q := discoverysql.New(tx)
	out := Notebook{Topics: []Topic{}, Leads: []Lead{}, Materials: []Material{}}
	topics, err := q.Topics(ctx, id)
	if err != nil {
		return out, err
	}
	for _, r := range topics {
		out.Topics = append(out.Topics, Topic{ID: r.ID, Title: r.Title, Known: r.Known, State: r.State, Cites: r.Cites, Position: int(r.Position), Rev: int(r.Rev), Name: r.Name, At: r.At.Time})
	}
	leads, err := q.Leads(ctx, id)
	if err != nil {
		return out, err
	}
	for _, r := range leads {
		out.Leads = append(out.Leads, Lead{ID: r.ID, TopicID: r.TopicID, ParentID: r.ParentID, Kind: r.Kind, Title: r.Title, Note: r.Note,
			SuggestedBy: r.SuggestedBy, State: r.State, WaitingSince: instant(r.WaitingSince), Rev: int(r.Rev), Name: r.Name, At: r.At.Time})
	}
	materials, err := q.Materials(ctx, id)
	if err != nil {
		return out, err
	}
	for _, r := range materials {
		m := Material{SourceID: r.SourceID, TopicID: r.TopicID, MeetingID: r.MeetingID, HeldAt: instant(r.HeldAt), People: r.People, Area: r.Area, FileName: r.FileName, FileSize: r.FileSize, Rev: int(r.Rev)}
		if err := json.Unmarshal(r.Questions, &m.Questions); err != nil {
			return out, err
		}
		out.Materials = append(out.Materials, m)
	}
	if out.Decisions, err = loadDecisions(ctx, q, id); err != nil {
		return out, err
	}
	out.Needs, err = loadNeeds(ctx, q, id)
	return out, err
}

// SaveTopic crea (rev 0) o modifica una cosa da capire, tenendo il testo precedente fra le versioni; false se nel frattempo è cambiata o non c'è più.
func SaveTopic(ctx context.Context, tx pgx.Tx, id string, t Topic) (bool, error) {
	q := discoverysql.New(tx)
	if t.Rev == 0 {
		return true, q.InsertTopic(ctx, discoverysql.InsertTopicParams{DiscoveryID: id, ID: t.ID, Title: t.Title, Known: t.Known, State: t.State, Cites: t.Cites})
	}
	rev, err := sqlval.Int32(t.Rev)
	if err != nil {
		return false, err
	}
	if err := q.KeepTopicVersion(ctx, discoverysql.KeepTopicVersionParams{DiscoveryID: id, ID: t.ID, Rev: rev, Title: t.Title, Known: t.Known}); err != nil {
		return false, err
	}
	n, err := q.UpdateTopic(ctx, discoverysql.UpdateTopicParams{DiscoveryID: id, ID: t.ID, Title: t.Title, Known: t.Known, State: t.State, Cites: t.Cites, Rev: rev})
	return n == 1, err
}

// DeleteTopic elimina una cosa da capire con le sue piste; le fonti collegate restano.
func DeleteTopic(ctx context.Context, tx pgx.Tx, id, topic string, rev int) (bool, error) {
	v, err := sqlval.Int32(rev)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).DeleteTopic(ctx, discoverysql.DeleteTopicParams{DiscoveryID: id, ID: topic, Rev: v})
	return n == 1, err
}

// OrderTopics dà alle cose da capire l'ordine dell'elenco; false se una non è di questa Discovery.
func OrderTopics(ctx context.Context, tx pgx.Tx, id string, topics []string) (bool, error) {
	q := discoverysql.New(tx)
	for i, topic := range topics {
		position, err := sqlval.Int32(i + 1)
		if err != nil {
			return false, err
		}
		n, err := q.OrderTopic(ctx, discoverysql.OrderTopicParams{DiscoveryID: id, ID: topic, Position: position})
		if err != nil || n != 1 {
			return false, err
		}
	}
	return true, nil
}

// TopicExists dice se l'argomento appartiene alla Discovery.
func TopicExists(ctx context.Context, tx pgx.Tx, id, topic string) (bool, error) {
	return discoverysql.New(tx).TopicExists(ctx, discoverysql.TopicExistsParams{DiscoveryID: id, ID: topic})
}

// LeadTopic restituisce l'argomento di una pista della Discovery.
func LeadTopic(ctx context.Context, tx pgx.Tx, id, lead string) (string, error) {
	return discoverysql.New(tx).LeadTopic(ctx, discoverysql.LeadTopicParams{DiscoveryID: id, ID: lead})
}

// SaveLead crea (rev 0) o modifica una pista; false se nel frattempo è cambiata o non c'è più.
func SaveLead(ctx context.Context, tx pgx.Tx, id string, l Lead) (bool, error) {
	q := discoverysql.New(tx)
	if l.Rev == 0 {
		return true, q.InsertLead(ctx, discoverysql.InsertLeadParams{DiscoveryID: id, ID: l.ID, TopicID: l.TopicID, ParentID: l.ParentID, Kind: l.Kind,
			Title: l.Title, Note: l.Note, SuggestedBy: l.SuggestedBy, State: l.State})
	}
	rev, err := sqlval.Int32(l.Rev)
	if err != nil {
		return false, err
	}
	n, err := q.UpdateLead(ctx, discoverysql.UpdateLeadParams{DiscoveryID: id, ID: l.ID, TopicID: l.TopicID, Kind: l.Kind, Title: l.Title, Note: l.Note,
		SuggestedBy: l.SuggestedBy, State: l.State, Rev: rev})
	return n == 1, err
}

// DeleteLead elimina una pista; quelle nate da lei restano, senza madre.
func DeleteLead(ctx context.Context, tx pgx.Tx, id, lead string, rev int) (bool, error) {
	v, err := sqlval.Int32(rev)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).DeleteLead(ctx, discoverysql.DeleteLeadParams{DiscoveryID: id, ID: lead, Rev: v})
	return n == 1, err
}

// SaveMaterial salva i dati di una fonte; false se nel frattempo sono cambiati.
func SaveMaterial(ctx context.Context, tx pgx.Tx, id string, m Material) (bool, error) {
	rev, err := sqlval.Int32(m.Rev)
	if err != nil {
		return false, err
	}
	if m.Questions == nil {
		m.Questions = []Question{}
	}
	questions, err := json.Marshal(m.Questions)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).SaveMaterial(ctx, discoverysql.SaveMaterialParams{DiscoveryID: id, SourceID: m.SourceID, TopicID: m.TopicID,
		HeldAt: timestamp(m.HeldAt), People: m.People, Area: m.Area, Questions: questions, Rev: rev})
	return n == 1, err
}

// SaveMaterialFile collega alla fonte il file originale già salvato nell'archivio e, se c'è, l'incontro da cui viene.
// Fuori da un incontro propone come data quella scritta nel nome del file.
func SaveMaterialFile(ctx context.Context, tx pgx.Tx, id, source, meeting string, f MaterialFile) error {
	sum, err := hex.DecodeString(f.SHA256)
	if err != nil {
		return err
	}
	q := discoverysql.New(tx)
	if meeting != "" {
		if err := q.EnsureMaterial(ctx, discoverysql.EnsureMaterialParams{DiscoveryID: id, SourceID: meeting}); err != nil {
			return err
		}
	}
	var held *time.Time
	if meeting == "" {
		held = dateInName(f.Name, time.Now())
	}
	return q.SaveMaterialFile(ctx, discoverysql.SaveMaterialFileParams{DiscoveryID: id, SourceID: source, MeetingID: meeting, HeldAt: timestamp(held), FileName: f.Name,
		FileMime: f.Mime, FileSize: f.Size, FileSha256: sum})
}

// LoadMaterialFile trova il file originale di una fonte leggibile dalla persona.
func LoadMaterialFile(ctx context.Context, tx pgx.Tx, id, source string) (MaterialFile, error) {
	r, err := discoverysql.New(tx).MaterialFile(ctx, discoverysql.MaterialFileParams{DiscoveryID: id, SourceID: source})
	return MaterialFile{Name: r.FileName, Mime: r.FileMime, SHA256: hex.EncodeToString(r.FileSha256)}, err
}

// SourceWritable permette al gruppo di modificare gli incontri comuni. Eliminazione e visibilità sono riservate all'autore.
func SourceWritable(ctx context.Context, tx pgx.Tx, id, source string, authorOnly bool) (bool, error) {
	return discoverysql.New(tx).SourceWritable(ctx, discoverysql.SourceWritableParams{DiscoveryID: id, ID: source, AuthorOnly: authorOnly})
}

// DeleteSource elimina una fonte con tutte le sue versioni, i dati che l'accompagnano e ciò che l'assistente ne ha ricavato. false se la versione non
// è quella corrente o se la persona non ne è l'autore (admin: chi amministra può sempre).
func DeleteSource(ctx context.Context, tx pgx.Tx, id, source string, version int, admin bool) (bool, error) {
	v, err := sqlval.Int32(version)
	if err != nil {
		return false, err
	}
	q := discoverysql.New(tx)
	n, err := q.DeleteSource(ctx, discoverysql.DeleteSourceParams{DiscoveryID: id, ID: source, Version: v, Admin: admin})
	if err != nil || n == 0 {
		return false, err
	}
	if err := q.DropReadings(ctx, discoverysql.DropReadingsParams{DiscoveryID: id, SourceID: source}); err != nil {
		return false, err
	}
	if err := q.DropSourceLookups(ctx, discoverysql.DropSourceLookupsParams{DiscoveryID: id, SourceID: source}); err != nil {
		return false, err
	}
	return true, q.DeleteMaterial(ctx, discoverysql.DeleteMaterialParams{DiscoveryID: id, SourceID: source})
}

// SetSourcePrivate cambia chi vede una fonte, in tutte le sue versioni. Vale lo stesso controllo di DeleteSource.
func SetSourcePrivate(ctx context.Context, tx pgx.Tx, id, source string, version int, private, admin bool) (bool, error) {
	v, err := sqlval.Int32(version)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).SetSourcePrivate(ctx, discoverysql.SetSourcePrivateParams{DiscoveryID: id, ID: source, Version: v, Private: private, Admin: admin})
	return n > 0, err
}

// SearchSources cerca un testo in titoli, persone e contenuto delle fonti leggibili, nella loro ultima versione.
func SearchSources(ctx context.Context, tx pgx.Tx, id, query string) ([]SourceHit, error) {
	rows, err := discoverysql.New(tx).SearchSources(ctx, discoverysql.SearchSourcesParams{DiscoveryID: id, Query: query})
	if err != nil {
		return nil, err
	}
	out := make([]SourceHit, len(rows))
	for i, r := range rows {
		out[i] = SourceHit{ID: r.ID, Passage: r.Passage}
	}
	return out, nil
}
