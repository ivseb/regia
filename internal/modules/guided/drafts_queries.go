package guided

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/guided/internal/guidedsql"
)

// Edit è una modifica registrata nella storia di una bozza.
type Edit struct {
	Revision int       `json:"revision"`
	Author   string    `json:"author"`
	Field    string    `json:"field"`
	Text     string    `json:"text"`
	At       time.Time `json:"at"`
}

// Person è chi partecipa alla bozza (il proprietario e i collaboratori).
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Summary è la riga dell'elenco delle bozze di chi guarda.
type Summary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Stage     string    `json:"stage"`
	Owner     string    `json:"owner"`
	At        time.Time `json:"at"`
	Published bool      `json:"published"`
	Source    string    `json:"source,omitempty"`
}

// DraftRow è la bozza com'è nel database, con il riferimento della richiesta pubblicata e il canale del portale.
type DraftRow struct {
	ID, Owner, Stage, RequestID, Published string
	Revision                               int
	Answers                                map[string]string
	PortalID, Entry                        string
}

// answersJSON codifica le risposte della bozza, che sono testo libero per campo: una mappa nulla resta NULL.
func answersJSON(answers map[string]string) ([]byte, error) {
	if answers == nil {
		return nil, nil
	}
	return json.Marshal(answers)
}

func answersOf(raw []byte) (map[string]string, error) {
	var answers map[string]string
	if len(raw) == 0 {
		return answers, nil
	}
	err := json.Unmarshal(raw, &answers)
	return answers, err
}

// SetEnabled accende o spegne la guida per l'organizzazione.
func SetEnabled(ctx context.Context, tx pgx.Tx, enabled bool) error {
	return guidedsql.New(tx).SetEnabled(ctx, enabled)
}

// IsEnabled dice se la guida è accesa.
func IsEnabled(ctx context.Context, tx pgx.Tx) (bool, error) {
	return guidedsql.New(tx).IsEnabled(ctx)
}

// Summaries elenca le ultime bozze di cui il membro è proprietario o collaboratore. Quelle di una
// richiesta non si vedono se il modulo progetti è spento.
func Summaries(ctx context.Context, tx pgx.Tx, memberID string) ([]Summary, error) {
	rows, err := guidedsql.New(tx).Summaries(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, len(rows))
	for i, r := range rows {
		out[i] = Summary{ID: r.ID, Title: r.Title, Stage: r.Stage, Owner: r.Owner, At: r.UpdatedAt, Published: r.Published, Source: r.Source}
	}
	return out, nil
}

// ReadDraft legge una bozza visibile al membro (o a chi vede tutto); con lock la blocca per la modifica.
// Se non c'è o non è visibile torna pgx.ErrNoRows.
func ReadDraft(ctx context.Context, tx pgx.Tx, id, memberID string, seeAll, lock bool) (*DraftRow, error) {
	q := guidedsql.New(tx)
	var row guidedsql.ReadDraftRow
	var err error
	if lock {
		var locked guidedsql.ReadDraftForUpdateRow
		locked, err = q.ReadDraftForUpdate(ctx, guidedsql.ReadDraftForUpdateParams{ID: id, MemberID: memberID, SeeAll: seeAll})
		row = guidedsql.ReadDraftRow(locked)
	} else {
		row, err = q.ReadDraft(ctx, guidedsql.ReadDraftParams{ID: id, MemberID: memberID, SeeAll: seeAll})
	}
	d := &DraftRow{ID: row.ID, Owner: row.Owner, Stage: row.Stage, RequestID: row.RequestID, Published: row.Published,
		Revision: int(row.Revision), PortalID: row.PortalID, Entry: row.Entry}
	if err != nil {
		return d, err
	}
	d.Answers, err = answersOf(row.Answers)
	return d, err
}

// PreviousAnswers legge le risposte della bozza da cui è stata pubblicata la richiesta; se non c'è
// torna pgx.ErrNoRows.
func PreviousAnswers(ctx context.Context, tx pgx.Tx, publishedID string) (map[string]string, error) {
	raw, err := guidedsql.New(tx).PreviousAnswers(ctx, publishedID)
	if err != nil {
		return nil, err
	}
	return answersOf(raw)
}

// InsertDraft crea la bozza; se esiste già una bozza per la stessa richiesta torna pgx.ErrNoRows.
func InsertDraft(ctx context.Context, tx pgx.Tx, ownerID, stage, source string, answers map[string]string) (string, error) {
	raw, err := answersJSON(answers)
	if err != nil {
		return "", err
	}
	return guidedsql.New(tx).InsertDraft(ctx, guidedsql.InsertDraftParams{OwnerID: ownerID, Stage: stage, Source: source, Answers: raw})
}

// DraftOfRequest cerca la bozza già aperta per la richiesta, se il membro la può vedere; altrimenti pgx.ErrNoRows.
func DraftOfRequest(ctx context.Context, tx pgx.Tx, request, memberID string, seeAll bool) (string, error) {
	return guidedsql.New(tx).DraftOfRequest(ctx, guidedsql.DraftOfRequestParams{Request: request, MemberID: memberID, SeeAll: seeAll})
}

// InsertFirstEdit registra la prima revisione dell'idea.
func InsertFirstEdit(ctx context.Context, tx pgx.Tx, draftID, authorID, idea string) error {
	return guidedsql.New(tx).InsertFirstEdit(ctx, guidedsql.InsertFirstEditParams{DraftID: draftID, AuthorID: authorID, Idea: idea})
}

// DeleteDraft cancella la bozza.
func DeleteDraft(ctx context.Context, tx pgx.Tx, id string) error {
	return guidedsql.New(tx).DeleteDraft(ctx, id)
}

// ChangeCollaborator aggiunge (invite) o toglie un collaboratore; restituisce le righe toccate, che sono
// 0 se la persona non è invitabile (non attiva, già presente, bozza al completo) o non c'era.
func ChangeCollaborator(ctx context.Context, tx pgx.Tx, draftID, memberID string, invite bool) (int64, error) {
	q := guidedsql.New(tx)
	if invite {
		return q.InviteCollaborator(ctx, guidedsql.InviteCollaboratorParams{DraftID: draftID, MemberID: memberID})
	}
	return q.RemoveCollaborator(ctx, guidedsql.RemoveCollaboratorParams{DraftID: draftID, MemberID: memberID})
}

// SetPortalDraft collega la bozza a quella del portale.
func SetPortalDraft(ctx context.Context, tx pgx.Tx, id, portalID string) error {
	return guidedsql.New(tx).SetPortalDraft(ctx, guidedsql.SetPortalDraftParams{ID: id, PortalID: portalID})
}

// SetPublished collega la bozza alla richiesta pubblicata.
func SetPublished(ctx context.Context, tx pgx.Tx, id, elementID string) error {
	return guidedsql.New(tx).SetPublished(ctx, guidedsql.SetPublishedParams{ID: id, PublishedID: elementID})
}

// SaveRevision salva la nuova revisione e le risposte. La revisione è il contatore letto dalla bozza e
// incrementato di uno, non un valore dell'utente.
func SaveRevision(ctx context.Context, tx pgx.Tx, id string, revision int, answers map[string]string) error {
	raw, err := answersJSON(answers)
	if err != nil {
		return err
	}
	return guidedsql.New(tx).SaveRevision(ctx, guidedsql.SaveRevisionParams{ID: id, Revision: int32(revision), Answers: raw})
}

// InsertEdit registra una modifica nella storia della bozza.
func InsertEdit(ctx context.Context, tx pgx.Tx, draftID string, revision int, authorID, field, text string) error {
	return guidedsql.New(tx).InsertEdit(ctx, guidedsql.InsertEditParams{DraftID: draftID, Revision: int32(revision), AuthorID: authorID, Field: field, Content: text})
}

// People elenca chi partecipa alla bozza: prima il proprietario, poi gli altri per nome.
func People(ctx context.Context, tx pgx.Tx, draftID string) ([]Person, error) {
	rows, err := guidedsql.New(tx).People(ctx, draftID)
	if err != nil {
		return nil, err
	}
	out := make([]Person, len(rows))
	for i, r := range rows {
		out[i] = Person(r)
	}
	return out, nil
}

// RecentEdits elenca le ultime 25 modifiche della bozza.
func RecentEdits(ctx context.Context, tx pgx.Tx, draftID string) ([]Edit, error) {
	rows, err := guidedsql.New(tx).RecentEdits(ctx, draftID)
	if err != nil {
		return nil, err
	}
	out := make([]Edit, len(rows))
	for i, r := range rows {
		out[i] = Edit{Revision: int(r.Revision), Author: r.Author, Field: r.Field, Text: r.Text, At: r.At}
	}
	return out, nil
}
