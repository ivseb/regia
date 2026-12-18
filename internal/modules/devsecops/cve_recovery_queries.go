package devsecops

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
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
	var g CVEGapHead
	q := "select started_at,resumed_at,checked_at,coalesce(checked_by::text,''),coalesce(evidence,''), reconciliation from cve_interruptions where id::text=$1 and resumed_at is not null"
	if lock {
		q += " for update"
	}
	err := tx.QueryRow(ctx, q, id).Scan(&g.Started, &g.Resumed, &g.Checked, &g.CheckedBy, &g.Evidence, &g.Saved)
	return g, err
}

// CVEGapSources elenca le fonti con ricevute prima dell'intervallo o arrivate dopo la ripresa per eventi dell'intervallo.
func CVEGapSources(ctx context.Context, tx pgx.Tx, started, resumed time.Time) ([]CVEGapSource, error) {
	rows, err := tx.Query(ctx, `with sources as (
    select distinct service_id,source,kind from cve_receipts where received_at<$1 or (received_at>=$2 and occurred_at>=$1 and occurred_at<$2)
 ) select f.service_id::text,coalesce(s.name,f.service_id::text),f.source,f.kind,
 coalesce(jsonb_agg(jsonb_build_object('id',r.id,'event_id',r.event_id,'occurred_at',r.occurred_at,'received_at',r.received_at,'attempts',r.attempts,'result_id',r.result_id) order by r.event_id) filter(where r.id is not null),'[]')
 from sources f left join services s on s.id=f.service_id left join cve_receipts r on r.service_id=f.service_id and r.source=f.source and r.kind=f.kind and r.received_at>=$2 and r.occurred_at>=$1 and r.occurred_at<$2
 group by f.service_id,s.name,f.source,f.kind order by s.name,f.source,f.kind`, started, resumed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CVEGapSource
	for rows.Next() {
		var f CVEGapSource
		if err := rows.Scan(&f.ServiceID, &f.Name, &f.Source, &f.Kind, &f.Receipts); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// RecordCVEReceipt registra la ricevuta di un evento; un ripasso identico ne aumenta i tentativi,
// uno con contenuto diverso non restituisce righe (pgx.ErrNoRows).
func RecordCVEReceipt(ctx context.Context, tx pgx.Tx, serviceID, source, kind, event string, at *time.Time, resultID, hash string) (id string, received time.Time, attempts int, err error) {
	err = tx.QueryRow(ctx, `insert into cve_receipts(tenant_id,service_id,source,kind,event_id,occurred_at,result_id,sha256)
 values(app_tenant(),$1,$2,$3,$4,$5,$6,$7)
 on conflict (tenant_id,service_id,source,kind,event_id) do update set attempts=cve_receipts.attempts+1,last_received_at=now()
 where cve_receipts.sha256=excluded.sha256 and cve_receipts.occurred_at is not distinct from excluded.occurred_at
 returning id::text,received_at,attempts`, serviceID, source, kind, event, at, resultID, hash).Scan(&id, &received, &attempts)
	return
}

// CloseCVEGap chiude la verifica dell'intervallo fissando il confronto (serializzato in JSON dal driver).
func CloseCVEGap(ctx context.Context, tx pgx.Tx, id, member, evidence string, reconciliation any) error {
	_, err := tx.Exec(ctx, `update cve_interruptions set checked_at=now(),checked_by=$2,evidence=$3,reconciliation=$4 where id::text=$1`, id, member, evidence, reconciliation)
	return err
}

// CVEGapHistory elenca le ultime verifiche chiuse.
func CVEGapHistory(ctx context.Context, tx pgx.Tx) ([]CVEGapSummary, error) {
	rows, err := tx.Query(ctx, `select id::text,started_at,resumed_at,checked_at from cve_interruptions where checked_at is not null order by checked_at desc limit 25`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CVEGapSummary])
}
