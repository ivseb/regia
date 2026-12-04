package devsecops

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// «Cosa è stato rilasciato»: i commit del rilascio (anche senza la chiave di un elemento), le
// CVE chiuse e introdotte e i pacchetti cambiati rispetto al rilascio precedente dello stesso
// servizio e ambiente. Dove un dato manca lo si dice con un motivo (Reason), mai con uno zero.

// Motivi per cui un confronto non è disponibile (il frontend li traduce).
const (
	ReasonNoPrevious     = "no_previous"      // primo rilascio osservato: niente da confrontare
	ReasonNoLog          = "no_log"           // i commit del servizio non sono stati letti
	ReasonNoCurrentScan  = "no_current_scan"  // nessuna analisi della versione rilasciata
	ReasonNoPreviousScan = "no_previous_scan" // nessuna analisi della versione precedente
	ReasonNoCurrentSBOM  = "no_current_sbom"
	ReasonNoPrevSBOM     = "no_previous_sbom"
)

const maxReleaseCommits = 300
const maxChangeRows = 100

// ReleaseCommit è un commit del rilascio.
type ReleaseCommit struct {
	SHA    string    `json:"sha"`
	Title  string    `json:"title"`
	Author string    `json:"author"`
	At     time.Time `json:"at"`
	URL    string    `json:"url"`
}

// ReleaseLog sono i commit tra il rilascio precedente e questo.
type ReleaseLog struct {
	// Available: i commit del servizio sono stati letti (registro non vuoto).
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	// Partial: il registro non risale fino al rilascio precedente (o non c'è): l'elenco può
	// essere incompleto.
	Partial bool            `json:"partial"`
	Total   int             `json:"total"`
	Commits []ReleaseCommit `json:"commits"`
}

// CVEChange è una vulnerabilità chiusa o introdotta.
type CVEChange struct {
	CVE       string `json:"cve"`
	Package   string `json:"package"`
	Severity  string `json:"severity"`
	Installed string `json:"installed"`
	FixedIn   string `json:"fixed_in"`
}

// CVEDiff: le CVE ancora da decidere nell'ultima analisi delle due versioni.
type CVEDiff struct {
	Available  bool        `json:"available"`
	Reason     string      `json:"reason,omitempty"`
	Introduced []CVEChange `json:"introduced"`
	Closed     []CVEChange `json:"closed"`
	Unchanged  int         `json:"unchanged"`
	// IntroducedTotal e ClosedTotal: i numeri veri se gli elenchi sono troncati.
	IntroducedTotal int `json:"introduced_total"`
	ClosedTotal     int `json:"closed_total"`
}

// PackageChange è un pacchetto della SBOM aggiunto, tolto o con la versione cambiata.
type PackageChange struct {
	Name string `json:"name"`
	Type string `json:"type"`
	From string `json:"from"`
	To   string `json:"to"`
}

// SBOMDiff: i pacchetti cambiati fra la SBOM della versione precedente e questa.
type SBOMDiff struct {
	Available    bool            `json:"available"`
	Reason       string          `json:"reason,omitempty"`
	Added        []PackageChange `json:"added"`
	Removed      []PackageChange `json:"removed"`
	Changed      []PackageChange `json:"changed"`
	AddedTotal   int             `json:"added_total"`
	RemovedTotal int             `json:"removed_total"`
	ChangedTotal int             `json:"changed_total"`
}

// ReleaseChanges è il blocco «Cosa è cambiato» di un rilascio.
type ReleaseChanges struct {
	PreviousVersion string     `json:"previous_version"`
	Log             ReleaseLog `json:"log"`
	CVE             CVEDiff    `json:"cve"`
	SBOM            SBOMDiff   `json:"sbom"`
}

// releaseChanges calcola commit e confronti del rilascio; w è la sua finestra (releaseWindow).
func releaseChanges(ctx context.Context, tx pgx.Tx, serviceID, version string, w ReleaseWindow) (*ReleaseChanges, error) {
	out := &ReleaseChanges{
		Log:  ReleaseLog{Commits: []ReleaseCommit{}},
		CVE:  CVEDiff{Introduced: []CVEChange{}, Closed: []CVEChange{}},
		SBOM: SBOMDiff{Added: []PackageChange{}, Removed: []PackageChange{}, Changed: []PackageChange{}},
	}
	if err := releaseLog(ctx, tx, serviceID, w, &out.Log); err != nil {
		return nil, err
	}
	if w.PreviousVersion == nil {
		out.CVE.Reason, out.SBOM.Reason = ReasonNoPrevious, ReasonNoPrevious
		return out, nil
	}
	out.PreviousVersion = *w.PreviousVersion
	if err := relCVEDiff(ctx, tx, serviceID, version, out.PreviousVersion, &out.CVE); err != nil {
		return nil, err
	}
	if err := relSBOMDiff(ctx, tx, serviceID, version, out.PreviousVersion, &out.SBOM); err != nil {
		return nil, err
	}
	return out, nil
}

func releaseLog(ctx context.Context, tx pgx.Tx, serviceID string, w ReleaseWindow, out *ReleaseLog) error {
	var n int
	var oldest *time.Time
	if err := tx.QueryRow(ctx, `select count(*)::int, min(committed_at) from service_commits where service_id = $1`, serviceID).Scan(&n, &oldest); err != nil {
		return err
	}
	if n == 0 {
		out.Reason = ReasonNoLog
		return nil
	}
	out.Available = true
	// Il registro parte dalla prima lettura (al massimo 90 giorni): se il rilascio precedente è
	// più vecchio, o non c'è, l'elenco può non essere completo.
	out.Partial = w.From == nil || (oldest != nil && oldest.After(*w.From))
	var from any
	if w.From != nil {
		from = *w.From
	}
	if err := tx.QueryRow(ctx, `select count(*)::int from service_commits where service_id = $1
		and ($2::timestamptz is null or committed_at > $2) and committed_at <= $3`, serviceID, from, w.To).Scan(&out.Total); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select sha, title, author, committed_at, url from service_commits where service_id = $1
		and ($2::timestamptz is null or committed_at > $2) and committed_at <= $3
		order by committed_at desc, sha limit $4`, serviceID, from, w.To, maxReleaseCommits)
	if err != nil {
		return err
	}
	out.Commits, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ReleaseCommit, error) {
		var c ReleaseCommit
		err := r.Scan(&c.SHA, &c.Title, &c.Author, &c.At, &c.URL)
		c.At = c.At.UTC()
		return c, err
	})
	return err
}

// ---------------------------------------------------------------------------
// CVE

// versionFindings: le CVE ancora da decidere nell'ultima analisi per scanner della versione;
// analyzed è falso se la versione non ha mai avuto un'analisi.
func versionFindings(ctx context.Context, tx pgx.Tx, serviceID, version string) (map[string]CVEChange, bool, error) {
	var reports int
	if err := tx.QueryRow(ctx, `select count(*)::int from vuln_reports where service_id = $1 and lower(version) = lower($2)`, serviceID, version).Scan(&reports); err != nil {
		return nil, false, err
	}
	if reports == 0 {
		return nil, false, nil
	}
	rows, err := tx.Query(ctx, `
		with rep as (
			select distinct on (r.scanner) r.id from vuln_reports r
			where r.service_id = $1 and lower(r.version) = lower($2)
			order by r.scanner, r.scanned_at desc
		)
		select distinct on (f.id) coalesce(f.cve, f.rule_ref, ''), coalesce(f.package, ''), f.severity, coalesce(f.installed_version, ''), coalesce(f.fixed_in, '')
		from rep join vuln_report_findings l on l.report_id = rep.id
		join findings f on f.id = l.finding_id and f.severity <> 'info' and `+envOpenCond, serviceID, version)
	if err != nil {
		return nil, false, err
	}
	out := map[string]CVEChange{}
	for rows.Next() {
		var c CVEChange
		if err := rows.Scan(&c.CVE, &c.Package, &c.Severity, &c.Installed, &c.FixedIn); err != nil {
			return nil, false, err
		}
		out[strings.ToLower(c.CVE)+"|"+strings.ToLower(c.Package)] = c
	}
	return out, true, rows.Err()
}

var relSeverityRank = map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3}

func sortedCVEs(m map[string]CVEChange) []CVEChange {
	out := make([]CVEChange, 0, len(m))
	for _, c := range m {
		out = append(out, c)
	}
	sort.Slice(out, func(a, b int) bool {
		if ra, rb := relSeverityRank[out[a].Severity], relSeverityRank[out[b].Severity]; ra != rb {
			return ra < rb
		}
		if out[a].CVE != out[b].CVE {
			return out[a].CVE < out[b].CVE
		}
		return out[a].Package < out[b].Package
	})
	return out
}

// relCVEDiff confronta le CVE aperte della versione con quelle della precedente: introdotte (ci
// sono ora e non c'erano) e chiuse (c'erano e non ci sono più).
func relCVEDiff(ctx context.Context, tx pgx.Tx, serviceID, version, previous string, out *CVEDiff) error {
	cur, okCur, err := versionFindings(ctx, tx, serviceID, version)
	if err != nil {
		return err
	}
	prev, okPrev, err := versionFindings(ctx, tx, serviceID, previous)
	if err != nil {
		return err
	}
	switch {
	case !okCur:
		out.Reason = ReasonNoCurrentScan
		return nil
	case !okPrev:
		out.Reason = ReasonNoPreviousScan
		return nil
	}
	out.Available = true
	intro, closed := map[string]CVEChange{}, map[string]CVEChange{}
	for k, c := range cur {
		if _, ok := prev[k]; ok {
			out.Unchanged++
		} else {
			intro[k] = c
		}
	}
	for k, c := range prev {
		if _, ok := cur[k]; !ok {
			closed[k] = c
		}
	}
	out.IntroducedTotal, out.ClosedTotal = len(intro), len(closed)
	out.Introduced, out.Closed = sortedCVEs(intro), sortedCVEs(closed)
	if len(out.Introduced) > maxChangeRows {
		out.Introduced = out.Introduced[:maxChangeRows]
	}
	if len(out.Closed) > maxChangeRows {
		out.Closed = out.Closed[:maxChangeRows]
	}
	return nil
}

// ---------------------------------------------------------------------------
// SBOM

// sbomPackages: i pacchetti dell'ultima SBOM della versione per chiave (tipo e nome); ok è
// falso se non c'è nessuna SBOM.
func sbomPackages(ctx context.Context, tx pgx.Tx, serviceID, version string) (map[string]PackageChange, bool, error) {
	var id string
	err := tx.QueryRow(ctx, `select id::text from sboms where service_id = $1 and lower(version) = lower($2)
		order by received_at desc limit 1`, serviceID, version).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	rows, err := tx.Query(ctx, `select c.purl, c.name, coalesce(c.version, '') from sbom_components sc
		join components c on c.tenant_id = sc.tenant_id and c.id = sc.component_id where sc.sbom_id = $1`, id)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := map[string]PackageChange{}
	for rows.Next() {
		var purl, name, ver string
		if err := rows.Scan(&purl, &name, &ver); err != nil {
			return nil, false, err
		}
		t := purlType(purl)
		out[t+"|"+strings.ToLower(name)] = PackageChange{Name: name, Type: t, To: ver}
	}
	return out, true, rows.Err()
}

func capPackages(in []PackageChange) []PackageChange {
	sort.Slice(in, func(a, b int) bool {
		if in[a].Name != in[b].Name {
			return in[a].Name < in[b].Name
		}
		return in[a].Type < in[b].Type
	})
	if len(in) > maxChangeRows {
		return in[:maxChangeRows]
	}
	return in
}

// relSBOMDiff confronta i pacchetti della SBOM della versione con quelli della precedente.
func relSBOMDiff(ctx context.Context, tx pgx.Tx, serviceID, version, previous string, out *SBOMDiff) error {
	cur, okCur, err := sbomPackages(ctx, tx, serviceID, version)
	if err != nil {
		return err
	}
	prev, okPrev, err := sbomPackages(ctx, tx, serviceID, previous)
	if err != nil {
		return err
	}
	switch {
	case !okCur:
		out.Reason = ReasonNoCurrentSBOM
		return nil
	case !okPrev:
		out.Reason = ReasonNoPrevSBOM
		return nil
	}
	out.Available = true
	var added, removed, changed []PackageChange
	for k, c := range cur {
		p, ok := prev[k]
		switch {
		case !ok:
			added = append(added, c)
		case p.To != c.To:
			changed = append(changed, PackageChange{Name: c.Name, Type: c.Type, From: p.To, To: c.To})
		}
	}
	for k, p := range prev {
		if _, ok := cur[k]; !ok {
			removed = append(removed, PackageChange{Name: p.Name, Type: p.Type, From: p.To})
		}
	}
	out.AddedTotal, out.RemovedTotal, out.ChangedTotal = len(added), len(removed), len(changed)
	out.Added, out.Removed, out.Changed = capPackages(added), capPackages(removed), capPackages(changed)
	if out.Added == nil {
		out.Added = []PackageChange{}
	}
	if out.Removed == nil {
		out.Removed = []PackageChange{}
	}
	if out.Changed == nil {
		out.Changed = []PackageChange{}
	}
	return nil
}
