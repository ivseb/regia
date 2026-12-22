package devsecops

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/platform/sqlval"
)

// CABTask è un punto all'ordine del giorno di una riunione CAB che riguarda un change.
type CABTask struct {
	Meeting string    `json:"meeting"`
	Body    string    `json:"body"`
	At      time.Time `json:"at"`
	Key     string    `json:"key"`
	Title   string    `json:"title"`
	Purpose string    `json:"purpose"`
	Outcome string    `json:"outcome"`
	Version string    `json:"version,omitempty"`
}

// CABTasks elenca i punti del change indicato (ref) o, senza ref, quelli ancora aperti di cui la persona
// è presidente, segretaria o convocata.
func CABTasks(ctx context.Context, tx pgx.Tx, ref, memberID string) ([]CABTask, error) {
	rows, err := releasesql.New(tx).CabTasks(ctx, releasesql.CabTasksParams{Kinds: cabKinds, Ref: ref, MemberID: memberID})
	if err != nil {
		return nil, err
	}
	out := make([]CABTask, len(rows))
	for i, r := range rows {
		out[i] = CABTask{Meeting: r.Meeting, Body: r.Body, At: r.ScheduledAt, Key: sqlval.Deref(r.Ref), Title: r.Title, Purpose: r.Purpose, Outcome: r.Outcome, Version: r.Version}
	}
	return out, nil
}

// HandoffTickets elenca i ticket esterni collegati ai riferimenti del change.
func HandoffTickets(ctx context.Context, tx pgx.Tx, refs []string) ([]string, error) {
	return releasesql.New(tx).HandoffTickets(ctx, refs)
}

// LastCABReview legge l'ultima revisione del fascicolo fatta dalla persona; senza revisioni restituisce pgx.ErrNoRows.
func LastCABReview(ctx context.Context, tx pgx.Tx, changeID, memberID string) (version string, at *time.Time, sections map[string]string, err error) {
	row, err := releasesql.New(tx).LastCabReview(ctx, releasesql.LastCabReviewParams{ChangeID: changeID, MemberID: memberID})
	if err != nil {
		return "", nil, nil, err
	}
	// Le sezioni sono un oggetto JSON con chiavi libere (una per sezione del fascicolo): resta una mappa.
	if len(row.Sections) > 0 {
		err = json.Unmarshal(row.Sections, &sections)
	}
	return row.Version, &row.ReviewedAt, sections, err
}

// InsertCABReview registra che la persona ha visto la versione del fascicolo (la riunione è facoltativa).
func InsertCABReview(ctx context.Context, tx pgx.Tx, changeID, memberID, meeting, version string, sections map[string]string) error {
	var raw []byte
	if sections != nil {
		var err error
		if raw, err = json.Marshal(sections); err != nil {
			return err
		}
	}
	return releasesql.New(tx).InsertCabReview(ctx, releasesql.InsertCabReviewParams{ChangeID: changeID, MemberID: memberID, Meeting: meeting, Version: version, Sections: raw})
}

// IsCABMeeting dice se l'identificativo è una riunione CAB con soli change o modelli di change all'ordine del giorno.
func IsCABMeeting(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	return releasesql.New(tx).IsCabMeeting(ctx, releasesql.IsCabMeetingParams{ID: id, Kinds: cabKinds})
}

// IsCABBody dice se l'identificativo è un organo di tipo CAB.
func IsCABBody(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	return releasesql.New(tx).IsCabBody(ctx, releasesql.IsCabBodyParams{ID: id, Kinds: cabKinds})
}

// IsChangeSubject dice se l'elemento è un change o un modello di change non eliminato.
func IsChangeSubject(ctx context.Context, tx pgx.Tx, elementID string) (bool, error) {
	return releasesql.New(tx).IsChangeSubject(ctx, elementID)
}
