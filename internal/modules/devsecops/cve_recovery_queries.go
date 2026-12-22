package devsecops

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/vulnsql"
)

// CVEReceipt è la ricevuta di un evento CVE arrivato da una fonte dopo una sospensione.
type CVEReceipt struct {
	ID       string    `json:"id"`
	Event    string    `json:"event_id"`
	At       time.Time `json:"occurred_at"`
	Received time.Time `json:"received_at"`
	Attempts int       `json:"attempts"`
	Result   string    `json:"result_id"`
}

// CVEGapHead è un intervallo di sospensione della ricezione CVE, già ripreso.
type CVEGapHead struct {
	Started   time.Time
	Resumed   time.Time
	Checked   *time.Time
	CheckedBy string
	Evidence  string
	// Saved è il confronto fissato alla chiusura della verifica (JSON).
	Saved []byte
}

// CVEGapSource è una fonte da confrontare per un intervallo, con le ricevute arrivate dopo la ripresa.
type CVEGapSource struct {
	ServiceID string
	Name      string
	Source    string
	Kind      string
	Receipts  []CVEReceipt
}

// CVEGapSummary è una riga dello storico delle verifiche chiuse.
type CVEGapSummary struct {
	ID      string    `json:"id"`
	Started time.Time `json:"started_at"`
	Resumed time.Time `json:"resumed_at"`
	Checked time.Time `json:"checked_at"`
}

// LoadCVEGap legge un intervallo ripreso; con lock lo blocca. Senza riga restituisce pgx.ErrNoRows.
func LoadCVEGap(ctx context.Context, tx pgx.Tx, id string, lock bool) (CVEGapHead, error) {
	q := vulnsql.New(tx)
	var r vulnsql.CVEGapHeadRow
	var err error
	if lock {
		var l vulnsql.CVEGapHeadForUpdateRow
		l, err = q.CVEGapHeadForUpdate(ctx, id)
		r = vulnsql.CVEGapHeadRow(l)
	} else {
		r, err = q.CVEGapHead(ctx, id)
	}
	return CVEGapHead{Started: r.StartedAt, Resumed: r.ResumedAt, Checked: r.CheckedAt, CheckedBy: r.CheckedBy, Evidence: r.Evidence, Saved: r.Reconciliation}, err
}

// CVEGapSources elenca le fonti con ricevute prima dell'intervallo o arrivate dopo la ripresa per eventi dell'intervallo.
func CVEGapSources(ctx context.Context, tx pgx.Tx, started, resumed time.Time) ([]CVEGapSource, error) {
	rows, err := vulnsql.New(tx).CVEGapSources(ctx, vulnsql.CVEGapSourcesParams{Started: started, Resumed: resumed})
	if err != nil {
		return nil, err
	}
	var out []CVEGapSource
	for _, r := range rows {
		f := CVEGapSource{ServiceID: r.ServiceID, Name: r.Name, Source: r.Source, Kind: r.Kind}
		if err := json.Unmarshal(r.Receipts, &f.Receipts); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// RecordCVEReceipt registra la ricevuta di un evento; un ripasso identico ne aumenta i tentativi,
// uno con contenuto diverso non restituisce righe (pgx.ErrNoRows).
func RecordCVEReceipt(ctx context.Context, tx pgx.Tx, serviceID, source, kind, event string, at *time.Time, resultID, hash string) (id string, received time.Time, attempts int, err error) {
	r, err := vulnsql.New(tx).RecordCVEReceipt(ctx, vulnsql.RecordCVEReceiptParams{ServiceID: serviceID, Source: source, Kind: kind, EventID: event,
		OccurredAt: at, ResultID: resultID, Sha256: hash})
	return r.ID, r.ReceivedAt, int(r.Attempts), err
}

// CloseCVEGap chiude la verifica dell'intervallo fissando il confronto (serializzato in JSON).
func CloseCVEGap(ctx context.Context, tx pgx.Tx, id, member, evidence string, reconciliation any) error {
	raw, err := json.Marshal(reconciliation)
	if err != nil {
		return err
	}
	if string(raw) == "null" {
		// Come con il driver: un confronto assente è NULL, non il JSON «null».
		raw = nil
	}
	return vulnsql.New(tx).CloseCVEGap(ctx, vulnsql.CloseCVEGapParams{ID: id, CheckedBy: member, Evidence: evidence, Reconciliation: raw})
}

// CVEGapHistory elenca le ultime verifiche chiuse.
func CVEGapHistory(ctx context.Context, tx pgx.Tx) ([]CVEGapSummary, error) {
	rows, err := vulnsql.New(tx).CVEGapHistory(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CVEGapSummary, len(rows))
	for i, r := range rows {
		out[i] = CVEGapSummary{ID: r.ID, Started: r.Started, Resumed: r.Resumed, Checked: r.Checked}
	}
	return out, nil
}
