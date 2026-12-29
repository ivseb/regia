package discovery

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
	"regia/internal/platform/sqlval"
)

// Head è la riga di un'area di lavoro così come la vede la persona che la apre.
type Head struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Goal     string    `json:"goal"`
	Access   string    `json:"access"`
	Rev      int       `json:"rev"`
	Archived bool      `json:"archived"`
	Changed  time.Time `json:"changed"`
	Unread   bool      `json:"unread"`
	// TitleBy e GoalBy dicono chi ha scritto il testo: «person», «ai» se l'ha proposto Regia, «text» se il nome sono le prime parole.
	TitleBy string `json:"title_by"`
	GoalBy  string `json:"goal_by"`
	// Naming è vero finché si aspetta la proposta di Regia.
	Naming bool `json:"naming"`
	// Outside è vero se chi guarda non partecipa e la vede solo perché amministra; Owner è il nome del titolare.
	Outside bool   `json:"outside"`
	Owner   string `json:"owner"`
	// Opened dice se chi guarda l'ha già aperta.
	Opened bool `json:"-"`
}

// Purpose dice all'AI che cosa vuole ottenere la Discovery, anche quando nessuno lo ha ancora scritto.
func (h Head) Purpose() string {
	if h.Goal == "" {
		return "non ancora scritto: si ricava dal materiale"
	}
	return h.Title + ". " + h.Goal
}

// Person è chi ha accesso a un'area di lavoro: il proprietario, un titolare di incarico (persona, gruppo o unità)
// oppure un creatore. Per un incarico ID è quello dell'incarico, che serve a revocarlo.
type Person struct {
	ID       string     `json:"id"`
	HolderID string     `json:"holder_id"`
	Kind     string     `json:"kind"`
	Name     string     `json:"name"`
	Access   string     `json:"access"`
	Reason   string     `json:"reason"`
	Until    *time.Time `json:"until"`
}

// Creator è una persona, un gruppo o un'unità scelti per creare aree di lavoro; Kind è member, group o unit.
type Creator struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Chi può creare: chi può aprire una richiesta oppure solo chi è stato scelto.
const (
	CreatorsRequests = "requests"
	CreatorsChosen   = "chosen"
)

// Settings sono le impostazioni di Discovery dell'organizzazione.
type Settings struct {
	CreatorMode  string    `json:"creator_mode"`
	Creators     []Creator `json:"creators"`
	Repositories []string  `json:"repositories"`
}

// L'accesso effettivo dipende dal proprietario, dall'invito e dal ruolo di chi amministra: lo calcola il database (query
// LoadHead e ListHeads) perché la visibilità si decide con le stesse regole di sicurezza della riga.

// LoadHead legge un'area di lavoro visibile; con lock la blocca per la modifica.
func LoadHead(ctx context.Context, tx pgx.Tx, id string, lock bool) (Head, error) {
	q := discoverysql.New(tx)
	if lock {
		r, err := q.LoadHeadForUpdate(ctx, id)
		return headOf(discoverysql.LoadHeadRow(r)), err
	}
	r, err := q.LoadHead(ctx, id)
	return headOf(r), err
}

func headOf(r discoverysql.LoadHeadRow) Head {
	return Head{ID: r.ID, Title: r.Title, Goal: r.Goal, Access: r.Access, Rev: int(r.Rev), Archived: r.Archived, Changed: r.Changed,
		// Le novità si segnalano a chi partecipa, non a chi amministra e vede tutto.
		Unread: r.Unread && !r.Outside, TitleBy: r.TitleBy, GoalBy: r.GoalBy, Naming: r.Naming, Outside: r.Outside, Owner: r.Owner, Opened: r.Opened}
}

// CreateAndRepositories dice se la persona può creare aree di lavoro e quali archivi sono configurati; requests dice
// se può aprire una richiesta.
func CreateAndRepositories(ctx context.Context, tx pgx.Tx, requests bool) (create bool, repos []string, err error) {
	r, err := discoverysql.New(tx).CreateAndRepositories(ctx, requests)
	return r.CanCreate, r.Repositories, err
}

// ListHeads elenca le aree visibili il cui titolo contiene il testo cercato.
func ListHeads(ctx context.Context, tx pgx.Tx, q string, offset int) ([]Head, error) {
	rows, err := discoverysql.New(tx).ListHeads(ctx, discoverysql.ListHeadsParams{Query: q, RowOffset: int64(offset)})
	if err != nil {
		return nil, err
	}
	out := make([]Head, 0, len(rows))
	for _, r := range rows {
		out = append(out, headOf(discoverysql.LoadHeadRow(r)))
	}
	return out, nil
}

// LoadSettings legge le impostazioni di Discovery dell'organizzazione.
func LoadSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	out := Settings{Creators: []Creator{}}
	q := discoverysql.New(tx)
	var err error
	if out.CreatorMode, err = q.CreatorMode(ctx); err != nil {
		return out, err
	}
	if _, out.Repositories, err = CreateAndRepositories(ctx, tx, false); err != nil {
		return out, err
	}
	rows, err := q.ListCreators(ctx)
	for _, r := range rows {
		out.Creators = append(out.Creators, Creator{Kind: sqlval.Deref(r.Kind), ID: sqlval.Deref(r.ID), Name: sqlval.Deref(r.Name)})
	}
	return out, err
}

// SaveSettings sostituisce le impostazioni; false se una delle scelte non esiste più o non può creare Discovery.
func SaveSettings(ctx context.Context, tx pgx.Tx, in Settings) (bool, error) {
	q := discoverysql.New(tx)
	if err := q.SaveConfig(ctx, discoverysql.SaveConfigParams{CreatorMode: in.CreatorMode, Repositories: in.Repositories}); err != nil {
		return false, err
	}
	if err := q.ClearCreators(ctx); err != nil {
		return false, err
	}
	ids := map[string][]string{"member": {}, "group": {}, "unit": {}}
	for _, c := range in.Creators {
		if !slices.Contains(ids[c.Kind], c.ID) {
			ids[c.Kind] = append(ids[c.Kind], c.ID)
		}
	}
	n, err := q.AddCreators(ctx, discoverysql.AddCreatorsParams{Members: ids["member"], Groups: ids["group"], Units: ids["unit"]})
	return int(n) == len(ids["member"])+len(ids["group"])+len(ids["unit"]), err
}

// IsActiveStandardMember controlla che la persona indicata sia attiva e di tipo standard.
func IsActiveStandardMember(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	return discoverysql.New(tx).IsActiveStandardMember(ctx, id)
}

// CurrentMemberStillActive ricontrolla, a lavoro del fornitore finito, che chi chiede abbia ancora l'accesso.
func CurrentMemberStillActive(ctx context.Context, tx pgx.Tx) (bool, error) {
	return discoverysql.New(tx).CurrentMemberStillActive(ctx)
}

// CreateSpace crea un'area di lavoro se la persona può farlo; senza diritto non restituisce righe. requests dice se può
// aprire una richiesta.
// Senza titolo prende un nome provvisorio e aspetta la proposta di Regia.
func CreateSpace(ctx context.Context, tx pgx.Tx, title, goal string, admin, requests bool) (string, error) {
	by := "person"
	if title == "" {
		title, by = firstWords(ctx, goal), "text"
	}
	return discoverysql.New(tx).CreateSpace(ctx, discoverysql.CreateSpaceParams{Title: title, Goal: goal, TitleBy: by, Admin: admin, Requests: requests})
}

// SaveOverride registra perché chi amministra modifica una Discovery a cui non partecipa: vale per la sua sessione, al
// massimo dodici ore.
func SaveOverride(ctx context.Context, tx pgx.Tx, id, session, reason string) error {
	return discoverysql.New(tx).UpsertOverride(ctx, discoverysql.UpsertOverrideParams{ID: id, Session: session, Reason: reason})
}

// HasOverride dice se il motivo è già stato scritto in questa sessione.
func HasOverride(ctx context.Context, tx pgx.Tx, id, session string) (bool, error) {
	return discoverysql.New(tx).HasOverride(ctx, discoverysql.HasOverrideParams{ID: id, Session: session})
}

// sourceOf porta una riga delle fonti nella forma della risposta.
func sourceOf(r discoverysql.SourceVersionsRow) Source {
	return Source{ID: r.ID, Version: int(r.Version), Name: r.Name, Title: r.Title, Kind: r.Kind, Private: r.Private, At: r.At, Mine: r.Mine, Body: r.Body}
}

// recordOf porta una riga delle note nella forma della risposta; il contenuto è un documento JSON.
func recordOf(r discoverysql.RecordVersionsRow) (Record, error) {
	out := Record{ID: r.ID, Kind: r.Kind, Version: int(r.Version), Name: r.Name, At: r.At}
	return out, json.Unmarshal(r.Content, &out.Content)
}

// SourceVersions elenca le versioni di una fonte, dalla più recente.
func SourceVersions(ctx context.Context, tx pgx.Tx, id, entry string) ([]Source, error) {
	rows, err := discoverysql.New(tx).SourceVersions(ctx, discoverysql.SourceVersionsParams{DiscoveryID: id, ID: entry})
	if err != nil {
		return nil, err
	}
	out := make([]Source, 0, len(rows))
	for _, r := range rows {
		out = append(out, sourceOf(r))
	}
	return out, nil
}

// RecordVersions elenca le versioni di una nota, dalla più recente.
func RecordVersions(ctx context.Context, tx pgx.Tx, id, entry string) ([]Record, error) {
	rows, err := discoverysql.New(tx).RecordVersions(ctx, discoverysql.RecordVersionsParams{DiscoveryID: id, ID: entry})
	if err != nil {
		return nil, err
	}
	out := make([]Record, 0, len(rows))
	for _, r := range rows {
		rec, err := recordOf(r)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

// ListPeople elenca il proprietario e i titolari di un incarico valido sull'area.
func ListPeople(ctx context.Context, tx pgx.Tx, id string) ([]Person, error) {
	rows, err := discoverysql.New(tx).ListPeople(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Person, 0, len(rows))
	for _, r := range rows {
		p := Person{ID: r.ID, HolderID: r.HolderID, Kind: r.Kind, Name: r.Name, Access: r.Access, Reason: r.Reason}
		if r.Until.Valid {
			p.Until = &r.Until.Time
		}
		out = append(out, p)
	}
	return out, nil
}

// LatestSources elenca l'ultima versione di ogni fonte, con l'inizio del testo al posto del testo intero.
func LatestSources(ctx context.Context, tx pgx.Tx, id string) ([]Source, error) {
	rows, err := discoverysql.New(tx).LatestSources(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Source, 0, len(rows))
	for _, r := range rows {
		s := sourceOf(discoverysql.SourceVersionsRow(r))
		s.Excerpt, s.Body = s.Body, ""
		out = append(out, s)
	}
	return out, nil
}

// LatestRecords elenca l'ultima versione di ogni nota.
func LatestRecords(ctx context.Context, tx pgx.Tx, id string) ([]Record, error) {
	rows, err := discoverysql.New(tx).LatestRecords(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Record, 0, len(rows))
	for _, r := range rows {
		rec, err := recordOf(discoverysql.RecordVersionsRow(r))
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}
