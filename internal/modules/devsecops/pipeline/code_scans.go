package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/modules/devsecops/vulns"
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

type sarifText struct {
	Text string `json:"text"`
}

type sarifRule struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Short   sarifText `json:"shortDescription"`
	Full    sarifText `json:"fullDescription"`
	HelpURI string    `json:"helpUri"`
	Default struct {
		Level string `json:"level"`
	} `json:"defaultConfiguration"`
	Properties map[string]any `json:"properties"`
}

type sarifResult struct {
	RuleID    string    `json:"ruleId"`
	RuleIndex *int      `json:"ruleIndex"`
	Level     string    `json:"level"`
	Kind      string    `json:"kind"`
	Message   sarifText `json:"message"`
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
	Properties struct {
		Validation string `json:"validationStatus"`
		Severity   string `json:"severity"`
		ResultID   string `json:"resultId"`
	} `json:"properties"`
	Fingerprints map[string]string `json:"fingerprints"`
	Partial      map[string]string `json:"partialFingerprints"`
	Suppressions []json.RawMessage `json:"suppressions"`
}

type sarifRun struct {
	Tool struct {
		Driver struct {
			Name  string      `json:"name"`
			Rules []sarifRule `json:"rules"`
		} `json:"driver"`
	} `json:"tool"`
	Results []sarifResult `json:"results"`
}

// parseSARIF legge i risultati di un file SARIF 2.1.0: regola, gravità, file, riga, testo della regola.
func parseSARIF(category string, raw []byte) (tool string, out []contract.CodeFinding, prints []string, err error) {
	var doc struct {
		Runs []sarifRun `json:"runs"`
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
		rules := map[string]sarifRule{}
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
			f, print := sarifFinding(category, x, ru)
			out, prints = append(out, f), append(prints, print)
			if len(out) > maxCodeFindings {
				return tool, out, prints, nil
			}
		}
	}
	return tool, out, prints, nil
}

var opaqueRule = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// sarifFinding costruisce il rilievo di un risultato SARIF con la sua impronta.
func sarifFinding(category string, x sarifResult, ru sarifRule) (contract.CodeFinding, string) {
	f := contract.CodeFinding{Rule: x.RuleID, URL: ru.HelpURI}
	if f.Rule == "" {
		f.Rule = ru.ID
	}
	// Alcuni strumenti danno alla regola un codice illeggibile e mettono il nome a parte.
	if ru.Name != "" && opaqueRule.MatchString(f.Rule) {
		f.Rule = ru.Name
	}
	f.Validity = x.Properties.Validation
	// Per un segreto il messaggio dello strumento può contenere il valore: vale solo il testo della regola.
	for _, t := range []string{ru.Short.Text, ru.Full.Text, ru.Name} {
		if f.Summary == "" {
			f.Summary = strings.TrimSpace(t)
		}
	}
	if f.Summary == "" && category != "secret" {
		f.Summary = strings.TrimSpace(x.Message.Text)
	}
	if f.Severity = strings.ToLower(x.Properties.Severity); f.Severity == "" {
		f.Severity = sarifSeverity(category, x.Level, ru)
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
	if print == "" {
		print = x.Properties.ResultID
	}
	return f, print
}

// sarifSeverity ricava la gravità dal livello del risultato, da quello predefinito della regola
// o dalla sua security-severity.
func sarifSeverity(category, level string, ru sarifRule) string {
	severity := level
	if severity == "" {
		severity = ru.Default.Level
	}
	if v, ok := ru.Properties["security-severity"]; ok {
		if n, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(v)), 64); err == nil {
			switch {
			case n >= 9:
				severity = "critical"
			case n >= 7:
				severity = "high"
			case n >= 4:
				severity = "medium"
			default:
				severity = "low"
			}
		}
	} else if category == "secret" {
		severity = "" // error e warning qui non dicono quanto è grave
	}
	return severity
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
func (s *Service) PushCodeScan(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.CodeScan) (*vulns.Receipt, error) {
	in.Category = strings.ToLower(strings.TrimSpace(in.Category))
	if !slices.Contains(CodeCategories, in.Category) {
		return nil, engine.InvalidValue("category", "categoria non ammessa (%s)", strings.Join(CodeCategories, ", "))
	}
	list, prints, err := collectCodeFindings(&in)
	if err != nil {
		return nil, err
	}
	scanner := strings.ToLower(core.Clip(strings.TrimSpace(in.Scanner), 60))
	if scanner == "" {
		scanner = "other"
	}
	branch, version := core.Clip(strings.TrimPrefix(strings.TrimSpace(in.Branch), "refs/heads/"), 200), core.Clip(strings.TrimSpace(in.Version), 200)
	if branch == "" && version == "" {
		return nil, engine.Required("branch", "serve il ramo o la versione analizzata")
	}
	at := in.ScannedAt
	if at.IsZero() {
		at = s.NowUTC()
	}
	at = at.UTC().Truncate(time.Microsecond)
	ref, err := s.EnsureService(ctx, tx, actor, in.Service, "pipeline", !in.Imported)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/vuln/"+ref.ID); err != nil {
		return nil, err
	}
	rows, fps, err := dedupCodeRows(in.Category, ref.ID, list, prints)
	if err != nil {
		return nil, err
	}
	q := pipelinesql.New(tx)
	id, err := q.CodeScanUpsert(ctx, pipelinesql.CodeScanUpsertParams{ServiceID: ref.ID, Category: in.Category, Scanner: scanner, Branch: branch,
		Version: version, Commit: core.Clip(in.Commit, 80), Fingerprints: fps, ScannedAt: at})
	rc := &vulns.Receipt{Kind: "findings", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID}
	if errors.Is(err, pgx.ErrNoRows) {
		rc.Summary = fmt.Sprintf("%s: analisi già ricevuta, o più vecchia di quella che c'è", ref.Name)
		return rc, nil
	}
	if err != nil {
		return nil, err
	}
	if branch != "" {
		if err := vulns.SeeBranch(ctx, tx, ref.ID, branch, "", in.Commit, 0, at); err != nil {
			return nil, err
		}
	}
	scan := codeScanStore{in: in, scanner: scanner, branch: branch, version: version, at: at, ref: ref, rows: rows}
	if err := s.storeCodeFindings(ctx, tx, q, scan); err != nil {
		return nil, err
	}
	rc.ID, rc.Created, rc.Changed = id, true, true
	rc.Counts = map[string]int{"total": len(rows)}
	for _, r := range rows {
		rc.Counts[r.Severity]++
	}
	rc.Summary = fmt.Sprintf("%s, %s: %d rilievi", ref.Name, in.Category, len(rows))
	return rc, core.AuditEvent(ctx, tx, actor, "devsecops.findings", "code_scan", id, map[string]any{"service": ref.ID, "category": in.Category, "scanner": scanner, "total": len(rows)})
}

// collectCodeFindings unisce i rilievi dell'elenco e quelli del report SARIF, con le loro
// impronte; se manca lo strumento prende quello del report.
func collectCodeFindings(in *contract.CodeScan) ([]contract.CodeFinding, []string, error) {
	list := in.Findings
	prints := make([]string, len(list))
	for i, f := range list {
		prints[i] = f.Fingerprint
	}
	if len(in.Report) > 0 && string(in.Report) != "null" {
		tool, fs, ps, err := parseCodeReport(in.Category, in.Report)
		if err != nil {
			return nil, nil, engine.InvalidValue("report", "%s", err.Error())
		}
		list, prints = append(list, fs...), append(prints, ps...)
		if in.Scanner == "" {
			in.Scanner = tool
		}
	}
	if len(list) > maxCodeFindings {
		return nil, nil, engine.InvalidValue("findings", "al massimo %d rilievi per analisi", maxCodeFindings)
	}
	return list, prints, nil
}

// dedupCodeRows normalizza i rilievi e calcola l'impronta di ciascuno, tenendo il primo
// di quelli con la stessa impronta.
func dedupCodeRows(category, serviceID string, list []contract.CodeFinding, prints []string) ([]codeRow, []string, error) {
	seen := map[string]bool{}
	rows, fps := []codeRow{}, []string{}
	for i, f := range list {
		f.Rule, f.File = core.Clip(strings.TrimSpace(f.Rule), 200), core.Clip(strings.TrimSpace(f.File), 500)
		if f.Rule == "" {
			return nil, nil, engine.InvalidValue("findings", "rilievo %d: serve la regola", i+1)
		}
		f.Severity, f.Summary, f.URL = codeSeverity(category, f.Severity), core.Clip(strings.TrimSpace(f.Summary), 300), vulns.CleanURL(f.URL)
		key := prints[i]
		if key == "" {
			key = strconv.Itoa(f.Line)
		}
		h := sha256.Sum256([]byte(serviceID + "|" + category + "|" + f.Rule + "|" + f.File + "|" + key))
		fp := hex.EncodeToString(h[:])
		if !seen[fp] {
			seen[fp] = true
			rows, fps = append(rows, codeRow{fp, f}), append(fps, fp)
		}
	}
	return rows, fps, nil
}

// codeScanStore raccoglie ciò che serve a registrare i rilievi di un'analisi già salvata.
type codeScanStore struct {
	in      contract.CodeScan
	scanner string
	branch  string
	version string
	at      time.Time
	ref     vulns.SvcRef
	rows    []codeRow
}

// storeCodeFindings registra i rilievi solo se l'analisi riguarda una versione o un ramo duraturo,
// poi riallinea quelli aperti.
func (s *Service) storeCodeFindings(ctx context.Context, tx pgx.Tx, q *pipelinesql.Queries, scan codeScanStore) error {
	in, scanner, branch, version, at, ref, rows := scan.in, scan.scanner, scan.branch, scan.version, scan.at, scan.ref, scan.rows
	var err error
	lasting := version != ""
	if !lasting {
		if lasting, err = lastingBranch(ctx, tx, ref.ID, branch); err != nil {
			return err
		}
	}
	if !lasting {
		return nil
	}
	for _, r := range rows {
		details, _ := json.Marshal(detailsOf(in.Category, r.CodeFinding))
		title := r.Summary
		if title == "" {
			title = r.Rule
		}
		pkg := core.Clip(title, 200)
		if err := q.CodeFindingUpsert(ctx, pipelinesql.CodeFindingUpsertParams{Fingerprint: r.fp, Source: scanner, Category: in.Category, Rule: &r.Rule,
			Severity: r.Severity, ApplicationElementID: sqlval.OptionalString(ref.AppID), SeenAt: at, ServiceID: &ref.ID, Package: &pkg,
			Url: sqlval.OptionalString(r.URL), Summary: sqlval.OptionalString(r.Summary), Details: details,
			Validity: sqlval.OptionalString(codeValidity(in.Category, r.Validity))}); err != nil {
			return err
		}
	}
	return s.refreshCodeFindings(ctx, tx, ref.ID)
}

// lastingBranch: il ramo principale o uno di quelli duraturi, non un ramo di lavoro.
func lastingBranch(ctx context.Context, tx pgx.Tx, serviceID, branch string) (bool, error) {
	durable, err := deploy.DurableBranches(ctx, tx)
	if err != nil {
		return false, err
	}
	if deploy.BranchIsDurable(durable, branch) {
		return true, nil
	}
	return pipelinesql.New(tx).BranchIsDefault(ctx, pipelinesql.BranchIsDefaultParams{ServiceID: serviceID, Ref: branch})
}

// refreshCodeFindings apre e chiude i rilievi del codice: restano aperti quelli che compaiono nell'ultima
// analisi di almeno un ramo duraturo ancora aperto, o dell'ultima versione analizzata.
func (s *Service) refreshCodeFindings(ctx context.Context, tx pgx.Tx, serviceID string) error {
	q := pipelinesql.New(tx)
	scans, err := q.CodeScansToRefresh(ctx, serviceID)
	if err != nil {
		return err
	}
	durable, err := deploy.DurableBranches(ctx, tx)
	if err != nil {
		return err
	}
	open := []string{}
	for _, x := range scans {
		if x.Branch == "" || x.IsDefault || deploy.BranchIsDurable(durable, x.Branch) {
			open = append(open, x.Fingerprints...)
		}
	}
	if err := q.CodeFindingsRefresh(ctx, pipelinesql.CodeFindingsRefreshParams{ServiceID: &serviceID, Open: open}); err != nil {
		return err
	}
	return s.SyncVulnLifecycle(ctx, tx, serviceID)
}
