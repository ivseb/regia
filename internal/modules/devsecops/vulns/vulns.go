package vulns

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Vulnerabilità: una per servizio, vulnerabilità e componente (fingerprint), qualunque sia lo
// scanner o la scansione che la trova. Ogni report elenca i finding trovati, così si sa cosa
// c'era in una versione a un certo istante (al rilascio, oggi, sette giorni fa).

// MaxVulnerabilities è il limite di vulnerabilità per report.
const MaxVulnerabilities = 20000

var severities = map[string]string{"critical": "critical", "high": "high", "important": "high", "medium": "medium", "moderate": "medium",
	"low": "low", "negligible": "low", "minor": "low", "info": "info", "informational": "info", "unknown": "info", "none": "info"}

// SevRank ordina le gravità normalizzate: più alto è peggio.
var SevRank = map[string]int{"critical": 4, "high": 3, "medium": 2, "low": 1, "info": 0}

// osPURL: tipi di package URL dei pacchetti del sistema operativo (strato immagine).
var osPURL = map[string]bool{"deb": true, "apk": true, "rpm": true, "alpm": true, "alpine": true, "debian": true, "ubuntu": true}

type vuln struct {
	ID, Package, PURL, Version, FixedIn, Severity, Layer, URL, Summary string
	Aliases                                                            []string
	KEV                                                                bool
	EPSS                                                               *float64
	fp                                                                 string
	Image, Tool                                                        string
	ImageFiles                                                         []string
}

// NormVuln pulisce una vulnerabilità del report: identificativo in maiuscolo (si preferisce la
// CVE agli alias), gravità normalizzata, strato dedotto dal tipo di PURL. Falso se mancano
// identificativo o pacchetto.
func NormVuln(v contract.Vulnerability) (vuln, bool) {
	id := strings.ToUpper(core.Clip(v.ID, 100))
	als := []string{}
	for _, a := range v.Aliases {
		if a = strings.ToUpper(core.Clip(a, 100)); a != "" && a != id && !slices.Contains(als, a) && len(als) < 20 {
			als = append(als, a)
		}
	}
	// Si preferisce l'identificativo CVE: lo stesso problema da GHSA e da CVE vale una volta.
	if !strings.HasPrefix(id, "CVE-") {
		for i, a := range als {
			if strings.HasPrefix(a, "CVE-") {
				als[i], id = id, a
				break
			}
		}
	}
	if id == "" {
		return vuln{}, false
	}
	out := vuln{ID: id, Aliases: als, Package: core.Clip(v.Package, 300), PURL: core.Clip(v.PURL, 1000), Version: core.Clip(v.Version, 120),
		FixedIn: core.Clip(v.FixedIn, 200), URL: CleanURL(v.URL), Summary: core.Clip(strings.TrimSpace(v.Summary), 600), KEV: v.Exploited,
		Image: core.Clip(strings.TrimSpace(v.Image), 300), ImageFiles: imageFile(v.ImageFile), Tool: core.Clip(strings.ToLower(strings.TrimSpace(v.ToolState)), 40)}
	if v.EPSS != nil && *v.EPSS >= 0 && *v.EPSS <= 1 {
		e := *v.EPSS
		out.EPSS = &e
	}
	sev, ok := severities[strings.ToLower(strings.TrimSpace(v.Severity))]
	if !ok {
		sev = "info"
	}
	out.Severity = sev
	if out.Package == "" && out.PURL != "" {
		out.Package = core.Clip(purlName(out.PURL), 300)
	}
	if out.Package == "" {
		return vuln{}, false
	}
	switch l := strings.ToLower(strings.TrimSpace(v.Layer)); l {
	case "image", "app":
		out.Layer = l
	default:
		out.Layer = "app"
		if osPURL[PurlType(out.PURL)] {
			out.Layer = "image"
		}
	}
	if out.Image != "" {
		out.Layer = "image"
	}
	return out, true
}

// IngestVulnReport salva un report: i finding deduplicati, il report con i conteggi e i
// collegamenti; poi allinea lo stato dei finding alla versione in produzione.
func (s *Service) IngestVulnReport(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.VulnReport) error {
	_, err := s.ReceiveVulnReport(ctx, tx, actor, in)
	return err
}

// ReceiveVulnReport salva un report e dà la ricevuta; scrive nel registro di audit e prende un
// blocco per servizio, quindi due report dello stesso servizio non corrono insieme.
func (s *Service) ReceiveVulnReport(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.VulnReport) (*Receipt, error) {
	if err := addBaseImages(&in); err != nil {
		return nil, err
	}
	if len(in.Vulnerabilities) > MaxVulnerabilities {
		return nil, engine.InvalidParams("validation.devsecops.vulns_too_many", "vulnerabilities", map[string]any{"max": MaxVulnerabilities}, "troppe vulnerabilità in un report (massimo %d)", MaxVulnerabilities)
	}
	scanner := strings.ToLower(core.Clip(in.Scanner, 60))
	if scanner == "" {
		scanner = "other"
	}
	version, digest, err := resolveVersion(ctx, tx, in.Service, in.Version, in.Digest)
	if err != nil {
		return nil, err
	}
	ref, err := s.EnsureService(ctx, tx, actor, in.Service, "pipeline", !in.Imported)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/vuln/"+ref.ID); err != nil {
		return nil, err
	}
	at := in.ScannedAt
	if at.IsZero() {
		at = s.NowUTC()
	}
	at = at.UTC().Truncate(time.Microsecond)
	rc := &Receipt{Kind: "vuln_report", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID}
	q := vulnsql.New(tx)
	existing, err := q.FindVulnReport(ctx, vulnsql.FindVulnReportParams{ServiceID: ref.ID, Version: version, Digest: digest, Scanner: scanner, ScannedAt: at})
	if err == nil {
		rc.ID, rc.Summary = existing, fmt.Sprintf("report %s di %s %s già ricevuto", scanner, ref.Name, version)
		return rc, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	vs, skipped := dedupVulns(ref.ID, in.Vulnerabilities)
	if skipped > 0 {
		rc.Warnings = append(rc.Warnings, fmt.Sprintf("%d vulnerabilità senza identificativo o pacchetto ignorate", skipped))
	}
	cs := make([]comp, 0, len(vs))
	for _, v := range vs {
		cs = append(cs, comp{PURL: v.PURL, Name: v.Package, Version: v.Version})
	}
	compIDs, err := upsertComponents(ctx, tx, cleanComps(cs))
	if err != nil {
		return nil, err
	}
	findingIDs := make([]string, 0, len(vs))
	for start := 0; start < len(vs); start += 2000 {
		got, err := upsertFindingsBatch(ctx, tx, scanner, ref, at, vs[start:min(start+2000, len(vs))], compIDs)
		if err != nil {
			return nil, err
		}
		findingIDs = append(findingIDs, got...)
	}
	counts, rawCounts := countVulns(vs)
	id := db.NewID()
	reportEnv := core.NormEnv(strings.TrimSpace(in.Environment))
	// I vulnerabili di un report sono al più MaxVulnerabilities (controllato in testa): il totale sta in un int32.
	if err := q.InsertVulnReport(ctx, vulnsql.InsertVulnReportParams{ID: id, ServiceID: ref.ID, Version: version, Digest: digest, Scanner: scanner,
		ScannedAt: at, Counts: rawCounts, Total: int32(len(vs)), Branch: core.Clip(strings.TrimPrefix(strings.TrimSpace(in.Branch), "refs/heads/"), 200),
		Environment: reportEnv, Commit: core.Clip(in.Commit, 80), Target: CleanRef(in.Target), Imported: in.Imported}); err != nil {
		return nil, err
	}
	if err := s.linkVulnReport(ctx, tx, q, ref, in, id, reportEnv, version, digest, at, findingIDs); err != nil {
		return nil, err
	}
	rc.ID, rc.Created, rc.Changed = id, true, true
	rc.Counts = map[string]int{"critical": counts["critical"], "high": counts["high"], "medium": counts["medium"], "low": counts["low"],
		"fixable_critical": counts["fixable_critical"], "fixable_high": counts["fixable_high"], "total": len(vs)}
	rc.Summary = fmt.Sprintf("report %s di %s %s: %d vulnerabilità (%d critiche, %d alte)", scanner, ref.Name, version, len(vs), counts["critical"], counts["high"])
	return rc, vulnAudit(ctx, tx, actor, "devsecops.vuln_report", "vuln_report", id, vulnReportAudit{Service: ref.ID, Scanner: scanner,
		Total: len(vs), Critical: counts["critical"], High: counts["high"]})
}

// dedupVulns normalizza le vulnerabilità del report e le deduplica: stessa vulnerabilità sullo
// stesso componente una volta, con la severità più alta. skipped conta quelle scartate.
func dedupVulns(serviceID string, raws []contract.Vulnerability) (vs []vuln, skipped int) {
	byFP := map[string]int{}
	for _, raw := range raws {
		v, ok := NormVuln(raw)
		if !ok {
			skipped++
			continue
		}
		if v.PURL == "" {
			v.PURL = genericPURL(v.Package, v.Version)
		}
		key := serviceID + "|" + v.ID + "|" + v.PURL
		if v.Image != "" { // la stessa libreria nell'immagine e nel codice sono due lavori diversi
			key += "|" + v.Image
		}
		h := sha256.Sum256([]byte(key))
		v.fp = hex.EncodeToString(h[:])
		if i, ok := byFP[v.fp]; ok {
			mergeVuln(&vs[i], v)
			continue
		}
		byFP[v.fp] = len(vs)
		vs = append(vs, v)
	}
	return vs, skipped
}

// mergeVuln fonde in dst un duplicato della stessa vulnerabilità.
func mergeVuln(dst *vuln, v vuln) {
	if SevRank[v.Severity] > SevRank[dst.Severity] {
		dst.Severity = v.Severity
	}
	if dst.FixedIn == "" {
		dst.FixedIn = v.FixedIn
	}
	if dst.Summary == "" {
		dst.Summary = v.Summary
	}
	dst.KEV = dst.KEV || v.KEV
	dst.ImageFiles = imageFiles(dst.ImageFiles, v.ImageFiles)
	if v.EPSS != nil && (dst.EPSS == nil || *v.EPSS > *dst.EPSS) {
		dst.EPSS = v.EPSS
	}
}

// upsertFindingsBatch scrive un blocco di finding e ne restituisce gli id, nell'ordine di ritorno del database.
func upsertFindingsBatch(ctx context.Context, tx pgx.Tx, scanner string, ref SvcRef, at time.Time, batch []vuln, compIDs map[string]string) ([]string, error) {
	n := len(batch)
	fps, ids, sevs, cves, comps, pkgs, vers, fixes, layers, urls, sums := make([]string, n), make([]string, n), make([]string, n), make([]string, n),
		make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	aliases, images, details := make([]string, n), make([]string, n), make([]string, n)
	kevs := make([]bool, n)
	epss := make([]*float64, n)
	for i, v := range batch {
		fps[i], ids[i], sevs[i], cves[i], comps[i] = v.fp, db.NewID(), v.Severity, v.ID, compIDs[v.PURL]
		pkgs[i], vers[i], fixes[i], layers[i], urls[i], sums[i] = v.Package, v.Version, v.FixedIn, v.Layer, v.URL, v.Summary
		raw, _ := json.Marshal(v.Aliases)
		aliases[i] = string(raw)
		kevs[i], epss[i], images[i] = v.KEV, v.EPSS, v.Image
		raw, _ = json.Marshal(vulnDetails{ImageFiles: v.ImageFiles, Tool: v.Tool})
		details[i] = string(raw)
	}
	// SQL testuale: epss è un array di reali con elementi nulli, che sqlc genererebbe non nulli (float32).
	rows, err := tx.Query(ctx, `insert into findings (tenant_id, id, fingerprint, source, rule_ref, cve, severity, application_element_id, component_id,
			status, first_seen, last_seen, service_id, package, installed_version, fixed_in, layer, aliases, url, kev, epss, summary)
			select app_tenant(), t.id::uuid, t.fp, $1, t.cve, t.cve, t.sev, $2::uuid, nullif(t.comp, '')::uuid, 'open', $3, $3, $4::uuid, t.pkg,
			       nullif(t.ver, ''), nullif(t.fix, ''), t.layer, array(select jsonb_array_elements_text(t.al::jsonb)), nullif(t.url, ''), t.kev, t.epss, nullif(t.summ, '')
			from unnest($5::text[], $6::text[], $7::text[], $8::text[], $9::text[], $10::text[], $11::text[], $12::text[], $13::text[], $14::text[], $15::text[],
			            $16::boolean[], $17::real[], $18::text[])
			  as t(fp, id, sev, cve, comp, pkg, ver, fix, layer, url, al, kev, epss, summ)
			on conflict (tenant_id, fingerprint) do update set severity = excluded.severity, fixed_in = coalesce(excluded.fixed_in, findings.fixed_in),
			  last_seen = greatest(findings.last_seen, excluded.last_seen), first_seen = least(findings.first_seen, excluded.first_seen),
			  aliases = excluded.aliases, url = coalesce(excluded.url, findings.url), application_element_id = excluded.application_element_id,
			  kev = findings.kev or excluded.kev, epss = coalesce(excluded.epss, findings.epss), summary = coalesce(excluded.summary, findings.summary)
			returning id::text`,
		scanner, sqlval.NullableTrim(ref.AppID), at, ref.ID, fps, ids, sevs, cves, comps, pkgs, vers, fixes, layers, urls, aliases, kevs, epss, sums)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	return found, vulnsql.New(tx).SetBaseImages(ctx, vulnsql.SetBaseImagesParams{Fingerprints: fps, Images: images, Details: details})
}

// countVulns conta le vulnerabilità per severità e livello e ne produce il JSON dei conteggi del report.
func countVulns(vs []vuln) (map[string]int, []byte) {
	counts := map[string]int{}
	layer := map[string]map[string]int{"image": {}, "app": {}}
	for _, v := range vs {
		counts[sevKey(v.Severity)]++
		if v.FixedIn != "" && (v.Severity == "critical" || v.Severity == "high") {
			counts["fixable_"+v.Severity]++
		}
		if v.Severity == "critical" || v.Severity == "high" {
			layer[v.Layer][v.Severity]++
		}
	}
	rawCounts, _ := json.Marshal(vulnReportCounts{Critical: counts["critical"], High: counts["high"], Medium: counts["medium"],
		Low: counts["low"], Unknown: counts["unknown"], FixableCritical: counts["fixable_critical"], FixableHigh: counts["fixable_high"],
		Image: vulnLayerCounts{Critical: layer["image"]["critical"], High: layer["image"]["high"]}, App: vulnLayerCounts{Critical: layer["app"]["critical"], High: layer["app"]["high"]}})
	return counts, rawCounts
}

// linkVulnReport collega il report appena scritto a ramo, ambiente e finding, poi allinea lo stato dei finding.
func (s *Service) linkVulnReport(ctx context.Context, tx pgx.Tx, q *vulnsql.Queries, ref SvcRef, in contract.VulnReport, id, reportEnv, version, digest string, at time.Time, findingIDs []string) error {
	if err := SeeBranch(ctx, tx, ref.ID, in.Branch, in.Target, in.Commit, 0, at); err != nil {
		return err
	}
	if reportEnv != "" {
		if err := s.DeclareFromReport(ctx, tx, ref, reportEnv, version, digest, at); err != nil {
			return err
		}
	}
	if err := q.InsertReportFindings(ctx, vulnsql.InsertReportFindingsParams{ReportID: id, FindingIds: findingIDs}); err != nil {
		return err
	}
	if in.Imported {
		if err := q.ApplyImportedReport(ctx, id); err != nil {
			return err
		}
	}
	if err := s.RefreshFindings(ctx, tx, ref.ID); err != nil {
		return err
	}
	// Le correzioni di questa versione si ricontrollano con la scansione nuova.
	return s.RecheckFixes(ctx, tx, ref.ID, version)
}

func sevKey(s string) string {
	if s == "info" {
		return "unknown"
	}
	return s
}

// ---------------------------------------------------------------------------
// Report grezzi degli scanner: l'API di push accetta anche l'output JSON di grype e di trivy
// così com'è, senza conversioni nella pipeline.

// ParseScannerReport traduce il JSON di grype ("matches") o di trivy ("Results") nelle
// vulnerabilità del contratto.
func ParseScannerReport(scanner string, raw []byte) ([]contract.Vulnerability, string, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, "", fmt.Errorf("report non valido: %w", err)
	}
	switch {
	case probe["matches"] != nil || scanner == "grype":
		v, err := parseGrype(raw)
		return v, "grype", err
	case probe["Results"] != nil || scanner == "trivy":
		v, err := parseTrivy(raw)
		return v, "trivy", err
	}
	return nil, "", errors.New("formato del report non riconosciuto (grype o trivy in JSON)")
}

func parseGrype(raw []byte) ([]contract.Vulnerability, error) {
	var r struct {
		Matches []struct {
			Vulnerability struct {
				ID         string `json:"id"`
				Severity   string `json:"severity"`
				DataSource string `json:"dataSource"`
				// Description: il riassunto dell'avviso (grype lo riporta nel JSON).
				Description string `json:"description"`
				// Catalogo KEV ed EPSS: li aggiunge grype dalla 0.80 (vuoti nelle versioni prima).
				KnownExploited []json.RawMessage `json:"knownExploited"`
				EPSS           []struct {
					EPSS float64 `json:"epss"`
				} `json:"epss"`
				Fix struct {
					Versions []string `json:"versions"`
					State    string   `json:"state"`
				} `json:"fix"`
			} `json:"vulnerability"`
			Related []struct {
				ID string `json:"id"`
			} `json:"relatedVulnerabilities"`
			Artifact struct {
				Name    string `json:"name"`
				Version string `json:"version"`
				Type    string `json:"type"`
				PURL    string `json:"purl"`
			} `json:"artifact"`
		} `json:"matches"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("report grype non valido: %w", err)
	}
	out := make([]contract.Vulnerability, 0, len(r.Matches))
	for _, m := range r.Matches {
		v := contract.Vulnerability{ID: m.Vulnerability.ID, Package: m.Artifact.Name, PURL: m.Artifact.PURL, Version: m.Artifact.Version,
			Severity: m.Vulnerability.Severity, URL: m.Vulnerability.DataSource, Summary: m.Vulnerability.Description}
		for _, rel := range m.Related {
			v.Aliases = append(v.Aliases, rel.ID)
		}
		v.Exploited = len(m.Vulnerability.KnownExploited) > 0
		for _, e := range m.Vulnerability.EPSS {
			if v.EPSS == nil || e.EPSS > *v.EPSS {
				x := e.EPSS
				v.EPSS = &x
			}
		}
		if m.Vulnerability.Fix.State == "fixed" && len(m.Vulnerability.Fix.Versions) > 0 {
			v.FixedIn = strings.Join(m.Vulnerability.Fix.Versions, ", ")
		}
		switch m.Artifact.Type {
		case "deb", "apk", "rpm", "alpm", "linux-kernel":
			v.Layer = "image"
		default:
			v.Layer = "app"
		}
		out = append(out, v)
	}
	return out, nil
}

func parseTrivy(raw []byte) ([]contract.Vulnerability, error) {
	var r struct {
		Results []struct {
			Class           string `json:"Class"`
			Vulnerabilities []struct {
				VulnerabilityID  string `json:"VulnerabilityID"`
				PkgName          string `json:"PkgName"`
				InstalledVersion string `json:"InstalledVersion"`
				FixedVersion     string `json:"FixedVersion"`
				Severity         string `json:"Severity"`
				PrimaryURL       string `json:"PrimaryURL"`
				Title            string `json:"Title"`
				Description      string `json:"Description"`
				PkgIdentifier    struct {
					PURL string `json:"PURL"`
				} `json:"PkgIdentifier"`
				VendorIDs []string `json:"VendorIDs"`
			} `json:"Vulnerabilities"`
		} `json:"Results"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("report trivy non valido: %w", err)
	}
	var out []contract.Vulnerability
	for _, res := range r.Results {
		layer := "app"
		if res.Class == "os-pkgs" {
			layer = "image"
		}
		for _, x := range res.Vulnerabilities {
			summary := x.Description
			if summary == "" {
				summary = x.Title
			}
			out = append(out, contract.Vulnerability{ID: x.VulnerabilityID, Aliases: x.VendorIDs, Package: x.PkgName, PURL: x.PkgIdentifier.PURL,
				Version: x.InstalledVersion, FixedIn: x.FixedVersion, Severity: x.Severity, Layer: layer, URL: x.PrimaryURL, Summary: summary})
		}
	}
	return out, nil
}
