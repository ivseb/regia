package devsecops

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/sqlval"
)

// Sicurezza e percorso della versione di un rilascio (/releases/$id).
//
//   - Security: le CVE della versione rilasciata al momento del rilascio (l'ultima analisi per
//     scanner con scanned_at non oltre il rilascio) e oggi (l'ultima analisi per scanner),
//     contando le vulnerabilità ancora da decidere (envOpenCond: eccezioni, falsi positivi,
//     «non ci riguarda» e chiusure a mano valgono ovunque e non contano); la SBOM della versione,
//     l'esito dei controlli e le CVE dichiarate dalla pipeline nel rilascio. Senza analisi la
//     versione è «mai analizzata», non «pulita».
//   - Arrived: per ogni ambiente il primo deploy riuscito di quella versione del servizio,
//     nell'ordine del catalogo; se nell'ambiente gira adesso un'altra versione lo dice.

// VersionScan sono le CVE di una versione in un momento.
type VersionScan struct {
	Analyzed  bool       `json:"analyzed"`
	ScannedAt *time.Time `json:"scanned_at"`
	Scanners  []string   `json:"scanners"`
	Critical  int        `json:"critical"`
	High      int        `json:"high"`
	KEV       int        `json:"kev"`
	// Fixable: critiche e alte con una versione che le corregge.
	Fixable int `json:"fixable"`
}

// SBOMRef è la SBOM più recente della versione.
type SBOMRef struct {
	Format     string    `json:"format"`
	Components int       `json:"components"`
	ReceivedAt time.Time `json:"received_at"`
}

// ReleaseSecurity è il blocco «Sicurezza di questa versione».
type ReleaseSecurity struct {
	ServiceID string      `json:"service_id"`
	Service   string      `json:"service"`
	Version   string      `json:"version"`
	AtRelease VersionScan `json:"at_release"`
	Today     VersionScan `json:"today"`
	SBOM      *SBOMRef    `json:"sbom"`
	// ChecksStatus: l'esito dei controlli del commit rilasciato (vuoto se la pipeline non li manda).
	ChecksStatus string `json:"checks_status"`
	// Declared: le CVE dichiarate dalla pipeline nel rilascio, se le ha mandate.
	Declared *contract.VulnSummary `json:"declared"`
}

// ArrivedEnv è un ambiente dove la versione è arrivata.
type ArrivedEnv struct {
	Environment string    `json:"environment"`
	Production  bool      `json:"production"`
	At          time.Time `json:"at"` // primo deploy riuscito della versione nell'ambiente
	// ReleaseID: il rilascio della versione in quell'ambiente, se registrato.
	ReleaseID *string `json:"release_id"`
	// Current: la versione gira ancora nell'ambiente.
	Current         bool `json:"current"`
	ArtifactChanged bool `json:"artifact_changed,omitempty"`
	// ReplacedBy e ReplacedAt: la versione che gira adesso al suo posto, da quando.
	ReplacedBy *string    `json:"replaced_by"`
	ReplacedAt *time.Time `json:"replaced_at"`
	// RetiredAt: l'installazione è stata dismessa, lì non gira più niente.
	RetiredAt *time.Time `json:"retired_at"`
	// Change e approvazione di quell'arrivo, se il deploy li dichiara.
	Change     *string    `json:"change"`
	ApprovedBy *string    `json:"approved_by"`
	ApprovedAt *time.Time `json:"approved_at"`
}

// releaseSecurity completa il dettaglio di un rilascio della pipeline con la sicurezza della
// versione e gli ambienti dove è arrivata.
func releaseSecurity(ctx context.Context, tx pgx.Tx, out *ReleaseDetail) error {
	r := out.Release
	if r.ServiceID == "" || r.Version == "" {
		return nil
	}
	sec := &ReleaseSecurity{ServiceID: r.ServiceID, Service: r.Service, Version: r.Version, ChecksStatus: r.ChecksStatus, Declared: r.CVEsDeclared}
	at := r.At
	var err error
	if sec.AtRelease, err = versionScan(ctx, tx, r.ServiceID, r.Version, &at); err != nil {
		return err
	}
	if sec.Today, err = versionScan(ctx, tx, r.ServiceID, r.Version, nil); err != nil {
		return err
	}
	var sb SBOMRef
	err = tx.QueryRow(ctx, `select format, components, received_at from sboms
		where service_id = $1 and lower(version) = lower($2) order by received_at desc limit 1`, r.ServiceID, r.Version).
		Scan(&sb.Format, &sb.Components, &sb.ReceivedAt)
	switch {
	case err == nil:
		sec.SBOM = &sb
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	out.Security = sec
	out.Arrived, err = versionArrived(ctx, tx, r.ServiceID, r.Version, sqlval.Deref(r.Digest), sqlval.Deref(r.Commit))
	return err
}

// versionScan conta le CVE ancora da decidere nell'ultima analisi per scanner della versione;
// con until, solo le analisi fatte fino a quel momento.
func versionScan(ctx context.Context, tx pgx.Tx, serviceID, version string, until *time.Time) (VersionScan, error) {
	var v VersionScan
	var n int
	err := tx.QueryRow(ctx, `
		with rep as (
			select distinct on (r.scanner) r.id, r.scanner, r.scanned_at from vuln_reports r
			where r.service_id = $1 and lower(r.version) = lower($2) and ($3::timestamptz is null or r.scanned_at <= $3)
			order by r.scanner, r.scanned_at desc
		)
		select count(distinct rep.id), max(rep.scanned_at), coalesce(array_agg(distinct rep.scanner) filter (where rep.scanner is not null), '{}'),
			`+countSev("critical", "")+`,
			`+countSev("high", "")+`,
			`+countVulns(`f.kev`)+`,
			`+countVulns(`f.severity in ('critical', 'high') and f.fixed_in is not null and f.fixed_in <> ''`)+`
		from rep
		left join vuln_report_findings l on l.report_id = rep.id
		left join findings f on f.id = l.finding_id and `+envOpenCond, serviceID, version, until).
		Scan(&n, &v.ScannedAt, &v.Scanners, &v.Critical, &v.High, &v.KEV, &v.Fixable)
	v.Analyzed = n > 0
	return v, err
}

// versionArrived: gli ambienti dove la versione ha avuto un deploy riuscito, con la versione
// che ci gira adesso.
// Un tag riutilizzato non dimostra l'identità di due artefatti.
func changedArtifact(digest1, digest2, commit1, commit2 string) bool {
	return digest1 != "" && digest2 != "" && digest1 != digest2 || commit1 != "" && commit2 != "" && commit1 != commit2
}
func versionArrived(ctx context.Context, tx pgx.Tx, serviceID, version, digest, commit string) ([]ArrivedEnv, error) {
	rows, err := tx.Query(ctx, `
		with run as (select distinct on (d.environment_id) d.environment_id,d.started_at,d.version,coalesce(nullif(d.digest,''),r.digest,'') as digest,coalesce(r.commit,'') as sha
         from deployments_live d join environments e on e.id=d.environment_id and e.tenant_id=d.tenant_id
         left join releases r on r.tenant_id=d.tenant_id and r.id=d.release_id
         where d.service_id=$1 and d.status='succeeded' and not e.ignored and not e.temporary
         order by d.environment_id,d.started_at desc,d.id desc)
		select e.name, e.is_production, min(d.started_at),
			(select r.release_id::text from release_arrivals r where r.service_id = $1 and r.environment_id = e.id and r.version = $2
			 order by r.arrived_at limit 1),
			run.version, run.started_at, coalesce(run.digest,''),coalesce(run.sha,''), i.retired_at,
			(array_agg(c.number order by d.started_at desc) filter (where c.number is not null))[1],
			(array_agg(d.approved_by order by d.started_at desc) filter (where d.approved_by is not null))[1], max(d.approved_at)
		from deployments d
		left join changes c on c.tenant_id = d.tenant_id and c.id = d.change_id
		join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		left join run on run.environment_id = e.id
		left join installations i on i.tenant_id = d.tenant_id and i.service_id = d.service_id and i.environment_id = d.environment_id
		where d.service_id = $1 and d.version=$2 and d.status = 'succeeded'
        and ($3='' or coalesce(d.digest,'')='' or d.digest=$3)
		group by e.id, e.name, e.is_production, e.ordinal, run.version, run.started_at,run.digest,run.sha,i.retired_at
		order by e.ordinal, min(d.started_at), e.name`, serviceID, version, digest)
	if err != nil {
		return nil, err
	}
	out := []ArrivedEnv{}
	var a ArrivedEnv
	var runV *string
	var runDigest, runCommit string
	var runAt *time.Time
	_, err = pgx.ForEachRow(rows, []any{&a.Environment, &a.Production, &a.At, &a.ReleaseID, &runV, &runAt, &runDigest, &runCommit, &a.RetiredAt, &a.Change, &a.ApprovedBy, &a.ApprovedAt}, func() error {
		x := a
		x.At = x.At.UTC()
		x.ArtifactChanged = runV != nil && *runV == version && changedArtifact(digest, runDigest, commit, runCommit)
		x.Current = runV != nil && *runV == version && !x.ArtifactChanged
		if runV != nil && !x.Current {
			x.ReplacedBy, x.ReplacedAt = runV, runAt
		}
		out = append(out, x)
		a = ArrivedEnv{}
		return nil
	})
	return out, err
}
