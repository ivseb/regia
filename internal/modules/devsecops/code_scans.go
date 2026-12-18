package devsecops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/sqlval"
)

// Rilievi del codice: segreti, errori nel codice e nella configurazione, licenze. Arrivano in SARIF (il
// formato di questi strumenti) o come elenco semplice e seguono lo stesso percorso delle vulnerabilità:
// scadenza dalla politica, team, presa in carico, eccezione, chiusura.
//
// Contano i rami che durano (il principale, quelli di rilascio) e le versioni: lì un rilievo si apre, e si
// chiude quando nessuna delle ultime analisi lo contiene. Un ramo di lavoro dice solo che cosa porterebbe.
// Le porzioni di codice del SARIF si scartano: di un segreto restano regola, file e riga, mai il valore.

// CodeCategories sono le categorie dei rilievi del codice.
var CodeCategories = []string{"secret", "code", "config", "license"}

const maxCodeFindings = 5000

type codeRow struct {
	fp string
	contract.CodeFinding
}

func codeSeverity(category, given string) string {
	switch strings.ToLower(strings.TrimSpace(given)) {
	case "critical":
		return "critical"
	case "high", "error":
		return "high"
	case "medium", "moderate", "warning":
		return "medium"
	case "low", "note", "info":
		return "low"
	}
	switch category {
	case "secret":
		return "critical"
	case "license":
		return "low"
	}
	return "medium"
}

// parseSARIF legge i risultati di un file SARIF 2.1.0: regola, gravità, file, riga, testo della regola.
func parseSARIF(category string, raw []byte) (tool string, out []contract.CodeFinding, prints []string, err error) {
	type text struct {
		Text string `json:"text"`
	}
	type rule struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Short   text   `json:"shortDescription"`
		Full    text   `json:"fullDescription"`
		HelpURI string `json:"helpUri"`
		Default struct {
			Level string `json:"level"`
		} `json:"defaultConfiguration"`
		Properties map[string]any `json:"properties"`
	}
	var doc struct {
		Runs []struct {
			Tool struct {
				Driver struct {
					Name  string `json:"name"`
					Rules []rule `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID    string `json:"ruleId"`
				RuleIndex *int   `json:"ruleIndex"`
				Level     string `json:"level"`
				Kind      string `json:"kind"`
				Message   text   `json:"message"`
				Locations []struct {
					Physical struct {
						Artifact struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
						Region struct {
							StartLine int `json:"startLine"`
						} `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
				Fingerprints map[string]string `json:"fingerprints"`
				Partial      map[string]string `json:"partialFingerprints"`
				Suppressions []json.RawMessage `json:"suppressions"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", nil, nil, fmt.Errorf("il report non è un file SARIF: %w", err)
	}
	if len(doc.Runs) == 0 {
		return "", nil, nil, errors.New("il report SARIF non ha esecuzioni (runs)")
	}
	for _, r := range doc.Runs {
		if tool == "" {
			tool = r.Tool.Driver.Name
		}
		rules := map[string]rule{}
		for _, x := range r.Tool.Driver.Rules {
			rules[x.ID] = x
		}
		for _, x := range r.Results {
			if len(x.Suppressions) > 0 || (x.Kind != "" && x.Kind != "fail" && x.Kind != "review" && x.Kind != "open") {
				continue // soppresso nel sorgente, o non è un problema
			}
			ru, ok := rules[x.RuleID]
			if !ok && x.RuleIndex != nil && *x.RuleIndex >= 0 && *x.RuleIndex < len(r.Tool.Driver.Rules) {
				ru = r.Tool.Driver.Rules[*x.RuleIndex]
			}
			f := contract.CodeFinding{Rule: x.RuleID, URL: ru.HelpURI}
			if f.Rule == "" {
				f.Rule = ru.ID
			}
			// Per un segreto il messaggio dello strumento può contenere il valore: vale solo il testo della regola.
			for _, t := range []string{ru.Short.Text, ru.Full.Text, ru.Name} {
				if f.Summary == "" {
					f.Summary = strings.TrimSpace(t)
				}
			}
			if f.Summary == "" && category != "secret" {
				f.Summary = strings.TrimSpace(x.Message.Text)
			}
			if f.Severity = x.Level; f.Severity == "" {
				f.Severity = ru.Default.Level
			}
			if v, ok := ru.Properties["security-severity"]; ok {
				if n, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(v)), 64); err == nil {
					switch {
					case n >= 9:
						f.Severity = "critical"
					case n >= 7:
						f.Severity = "high"
					case n >= 4:
						f.Severity = "medium"
					default:
						f.Severity = "low"
					}
				}
			} else if category == "secret" {
				f.Severity = "" // error e warning qui non dicono quanto è grave
			}
			if len(x.Locations) > 0 {
				f.File, f.Line = x.Locations[0].Physical.Artifact.URI, x.Locations[0].Physical.Region.StartLine
			}
			print := x.Partial["primaryLocationLineHash"]
			for _, k := range sortedKeys(x.Fingerprints) {
				if print == "" {
					print = x.Fingerprints[k]
				}
			}
			out, prints = append(out, f), append(prints, print)
			if len(out) > maxCodeFindings {
				return tool, out, prints, nil
			}
		}
	}
	return tool, out, prints, nil
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// PushCodeScan salva un'analisi del codice mandata da una pipeline.
func (s *Service) PushCodeScan(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.CodeScan) (*Receipt, error) {
	in.Category = strings.ToLower(strings.TrimSpace(in.Category))
	if !slices.Contains(CodeCategories, in.Category) {
		return nil, engine.InvalidValue("category", "categoria non ammessa (%s)", strings.Join(CodeCategories, ", "))
	}
	list := in.Findings
	prints := make([]string, len(list))
	if len(in.Report) > 0 && string(in.Report) != "null" {
		tool, fs, ps, err := parseSARIF(in.Category, in.Report)
		if err != nil {
			return nil, engine.InvalidValue("report", "%s", err.Error())
		}
		list, prints = append(list, fs...), append(prints, ps...)
		if in.Scanner == "" {
			in.Scanner = tool
		}
	}
	if len(list) > maxCodeFindings {
		return nil, engine.InvalidValue("findings", "al massimo %d rilievi per analisi", maxCodeFindings)
	}
	scanner := strings.ToLower(clip(strings.TrimSpace(in.Scanner), 60))
	if scanner == "" {
		scanner = "other"
	}
	branch, version := clip(strings.TrimPrefix(strings.TrimSpace(in.Branch), "refs/heads/"), 200), clip(strings.TrimSpace(in.Version), 200)
	if branch == "" && version == "" {
		return nil, engine.Required("branch", "serve il ramo o la versione analizzata")
	}
	at := in.ScannedAt
	if at.IsZero() {
		at = s.now()
	}
	at = at.UTC().Truncate(time.Microsecond)
	ref, err := s.ensureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	if err := lock(ctx, tx, "dso/vuln/"+ref.ID); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	rows, fps := []codeRow{}, []string{}
	for i, f := range list {
		f.Rule, f.File = clip(strings.TrimSpace(f.Rule), 200), clip(strings.TrimSpace(f.File), 500)
		if f.Rule == "" {
			return nil, engine.InvalidValue("findings", "rilievo %d: serve la regola", i+1)
		}
		f.Severity, f.Summary, f.URL = codeSeverity(in.Category, f.Severity), clip(strings.TrimSpace(f.Summary), 300), cleanURL(f.URL)
		key := prints[i]
		if key == "" {
			key = strconv.Itoa(f.Line)
		}
		h := sha256.Sum256([]byte(ref.ID + "|" + in.Category + "|" + f.Rule + "|" + f.File + "|" + key))
		fp := hex.EncodeToString(h[:])
		if !seen[fp] {
			seen[fp] = true
			rows, fps = append(rows, codeRow{fp, f}), append(fps, fp)
		}
	}
	var id string
	err = tx.QueryRow(ctx, `insert into code_scans (tenant_id, service_id, category, scanner, branch, version, commit, fingerprints, scanned_at)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8)
		on conflict (tenant_id, service_id, category, scanner, branch, version) do update set commit = excluded.commit, fingerprints = excluded.fingerprints,
			scanned_at = excluded.scanned_at, received_at = now() where code_scans.scanned_at < excluded.scanned_at
		returning id::text`, ref.ID, in.Category, scanner, branch, version, clip(in.Commit, 80), fps, at).Scan(&id)
	rc := &Receipt{Kind: "findings", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID}
	if errors.Is(err, pgx.ErrNoRows) {
		rc.Summary = fmt.Sprintf("%s: analisi già ricevuta, o più vecchia di quella che c'è", ref.Name)
		return rc, nil
	}
	if err != nil {
		return nil, err
	}
	if branch != "" {
		if err := seeBranch(ctx, tx, ref.ID, branch, "", in.Commit, 0, at); err != nil {
			return nil, err
		}
	}
	lasting := version != ""
	if !lasting {
		if lasting, err = lastingBranch(ctx, tx, ref.ID, branch); err != nil {
			return nil, err
		}
	}
	if lasting {
		for _, r := range rows {
			details, _ := json.Marshal(map[string]any{"file": r.File, "line": r.Line})
			title := r.Summary
			if title == "" {
				title = r.Rule
			}
			if _, err := tx.Exec(ctx, `insert into findings (tenant_id, fingerprint, source, category, rule_ref, cve, severity, application_element_id, status,
					first_seen, last_seen, service_id, package, layer, url, summary, details)
				values (app_tenant(), $1, $2, $3, $4, $4, $5, $6, 'open', $7, $7, $8, $9, 'app', $10, $11, $12)
				on conflict (tenant_id, fingerprint) do update set severity = excluded.severity, last_seen = greatest(findings.last_seen, excluded.last_seen),
					first_seen = least(findings.first_seen, excluded.first_seen), application_element_id = excluded.application_element_id,
					package = excluded.package, summary = excluded.summary, details = findings.details || excluded.details, url = coalesce(excluded.url, findings.url)`,
				r.fp, scanner, in.Category, r.Rule, r.Severity, sqlval.NullableTrim(ref.AppID), at, ref.ID, clip(title, 200), sqlval.NullableTrim(r.URL), sqlval.NullableTrim(r.Summary), details); err != nil {
				return nil, err
			}
		}
		if err := s.refreshCodeFindings(ctx, tx, ref.ID); err != nil {
			return nil, err
		}
	}
	rc.ID, rc.Created, rc.Changed = id, true, true
	rc.Counts = map[string]int{"total": len(rows)}
	for _, r := range rows {
		rc.Counts[r.Severity]++
	}
	rc.Summary = fmt.Sprintf("%s, %s: %d rilievi", ref.Name, in.Category, len(rows))
	return rc, auditEvent(ctx, tx, actor, "devsecops.findings", "code_scan", id, map[string]any{"service": ref.ID, "category": in.Category, "scanner": scanner, "total": len(rows)})
}

// lastingBranch: il ramo principale o uno di quelli duraturi, non un ramo di lavoro.
func lastingBranch(ctx context.Context, tx pgx.Tx, serviceID, branch string) (bool, error) {
	durable, err := durableBranches(ctx, tx)
	if err != nil {
		return false, err
	}
	if branchIsDurable(durable, branch) {
		return true, nil
	}
	var def bool
	err = tx.QueryRow(ctx, "select exists (select 1 from branches where service_id = $1 and ref = $2 and is_default)", serviceID, branch).Scan(&def)
	return def, err
}

// refreshCodeFindings apre e chiude i rilievi del codice: restano aperti quelli che compaiono nell'ultima
// analisi di almeno un ramo duraturo ancora aperto, o dell'ultima versione analizzata.
func (s *Service) refreshCodeFindings(ctx context.Context, tx pgx.Tx, serviceID string) error {
	rows, err := tx.Query(ctx, `with last_version as (
			select distinct on (category, scanner) id from code_scans where service_id = $1 and version <> '' and branch = '' order by category, scanner, scanned_at desc
		)
		select cs.branch, coalesce(b.is_default, false), cs.fingerprints from code_scans cs
		left join branches b on b.service_id = cs.service_id and b.ref = cs.branch
		where cs.service_id = $1 and ((cs.branch <> '' and coalesce(b.state, 'open') in ('open', 'draft')) or cs.id in (select id from last_version))`, serviceID)
	if err != nil {
		return err
	}
	type scan struct {
		branch string
		def    bool
		fps    []string
	}
	scans, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (scan, error) {
		var x scan
		return x, r.Scan(&x.branch, &x.def, &x.fps)
	})
	if err != nil {
		return err
	}
	durable, err := durableBranches(ctx, tx)
	if err != nil {
		return err
	}
	open := []string{}
	for _, x := range scans {
		if x.branch == "" || x.def || branchIsDurable(durable, x.branch) {
			open = append(open, x.fps...)
		}
	}
	if _, err := tx.Exec(ctx, `update findings f set status = case when f.fingerprint = any($2::text[]) then 'open' else 'fixed' end
		where f.service_id = $1 and f.category <> 'vulnerability' and f.status in ('open', 'fixed')
		  and (f.status = 'open') is distinct from (f.fingerprint = any($2::text[]))`, serviceID, open); err != nil {
		return err
	}
	return s.syncVulnLifecycle(ctx, tx, serviceID)
}
