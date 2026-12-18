package devsecops

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// CVEProfileSummary è lo stato del profilo CVE con i conteggi mostrati nel pannello.
type CVEProfileSummary struct {
	Scope    string
	Group    string
	Features []string
	Open     int
	Unowned  int
	Services int
}

// CVEGap è un intervallo di sospensione della ricezione CVE ancora da verificare.
type CVEGap struct {
	ID      string     `json:"id"`
	Started time.Time  `json:"started_at"`
	Resumed *time.Time `json:"resumed_at"`
}

// CVEProfileFeatures legge le funzioni abilitate alla persona dal profilo che la riguarda (tutti o un suo gruppo);
// senza profilo restituisce pgx.ErrNoRows.
func CVEProfileFeatures(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	var features []string
	err := tx.QueryRow(ctx, `select features from cve_profiles
   where group_id is null or group_id in (select member_groups($1))`, memberID).Scan(&features)
	return features, err
}

// LoadCVEProfileSummary legge profilo e conteggi delle campagne e dei servizi.
func LoadCVEProfileSummary(ctx context.Context, tx pgx.Tx) (CVEProfileSummary, error) {
	var s CVEProfileSummary
	err := tx.QueryRow(ctx, `select coalesce((select case when group_id is null then 'all' else 'group' end from cve_profiles),'off'),
   coalesce((select group_id::text from cve_profiles),''),coalesce((select features from cve_profiles),array['inventory']::text[]),
   (select count(*) from vuln_campaigns where status='open'),
   (select count(*) from vuln_campaigns where status='open' and owner_id is null),
   (select count(*) from services)`).Scan(&s.Scope, &s.Group, &s.Features, &s.Open, &s.Unowned, &s.Services)
	return s, err
}

// OpenCVEGaps elenca gli intervalli non ancora verificati, i più recenti per primi.
func OpenCVEGaps(ctx context.Context, tx pgx.Tx) ([]CVEGap, error) {
	rows, err := tx.Query(ctx, `select id,started_at,resumed_at from cve_interruptions where checked_at is null order by started_at desc`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CVEGap])
}

// ClearCVEProfile toglie il profilo dell'organizzazione.
func ClearCVEProfile(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "delete from cve_profiles where tenant_id=app_tenant()")
	return err
}

// SetCVEProfile imposta il profilo (per tutti se group è vuoto); restituisce le righe scritte,
// zero se il gruppo non esiste o è di sistema.
func SetCVEProfile(ctx context.Context, tx pgx.Tx, group string, features []string) (int64, error) {
	res, err := tx.Exec(ctx, `insert into cve_profiles(tenant_id,group_id,features)
    select app_tenant(),g.id,$2::text[] from (values($1::text)) as target(gid) left join groups g on g.id::text=target.gid and g.system_kind is null where target.gid='' or g.id is not null
    on conflict(tenant_id) do update set group_id=excluded.group_id, features=excluded.features`, group, features)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}
