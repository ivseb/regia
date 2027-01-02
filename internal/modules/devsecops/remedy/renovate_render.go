package remedy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"regia/internal/modules/devsecops/metrics"
)

// ---------------------------------------------------------------------------
// Configurazione generata

// RenovatePath è il file che Regia propone.
const RenovatePath = "renovate.json"

// overrideDepTypes sono i tipi di dipendenza con cui i gestori di pacchetti forzano una
// transitiva (npm overrides, yarn resolutions, pnpm overrides).
var overrideDepTypes = []string{"overrides", "resolutions", "pnpm.overrides"}

type renovateRule struct {
	Description                 string   `json:"description"`
	MatchPackageNames           []string `json:"matchPackageNames,omitempty"`
	MatchFileNames              []string `json:"matchFileNames,omitempty"`
	AllowedVersions             string   `json:"allowedVersions,omitempty"`
	GroupSlug                   string   `json:"groupSlug,omitempty"`
	MatchDepTypes               []string `json:"matchDepTypes,omitempty"`
	MatchUpdateTypes            []string `json:"matchUpdateTypes,omitempty"`
	MatchCurrentVersion         string   `json:"matchCurrentVersion,omitempty"`
	GroupName                   string   `json:"groupName,omitempty"`
	Automerge                   *bool    `json:"automerge,omitempty"`
	DependencyDashboardApproval *bool    `json:"dependencyDashboardApproval,omitempty"`
	Enabled                     *bool    `json:"enabled,omitempty"`
}

// L'ordine dei campi è quello del file: json.Marshal di una struttura lo rispetta.
type RenovateFile struct {
	Schema               string         `json:"$schema"`
	Description          string         `json:"description"`
	Extends              []string       `json:"extends"`
	Timezone             string         `json:"timezone,omitempty"`
	Schedule             []string       `json:"schedule,omitempty"`
	MinimumReleaseAge    string         `json:"minimumReleaseAge,omitempty"`
	InternalChecksFilter string         `json:"internalChecksFilter,omitempty"`
	PRConcurrentLimit    int            `json:"prConcurrentLimit,omitempty"`
	Automerge            bool           `json:"automerge"`
	DependencyDashboard  renovateDash   `json:"dependencyDashboard"`
	PackageRules         []renovateRule `json:"packageRules"`
}

// renovateDash: la Dependency Dashboard come oggetto. Renovate considera superato il booleano
// ("dependencyDashboard": true) e chiede di migrarlo a {"enabled": true}.
type renovateDash struct {
	Enabled bool `json:"enabled"`
}

func bp(b bool) *bool { return &b }

// lockedNames: i pacchetti bloccati, senza doppioni (maiuscole comprese) e in ordine.
func lockedNames(locks []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, l := range locks {
		l = strings.TrimSpace(l)
		if l == "" || seen[strings.ToLower(l)] {
			continue
		}
		seen[strings.ToLower(l)] = true
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i]), strings.ToLower(out[j])
		if a == b {
			return out[i] < out[j]
		}
		return a < b
	})
	return out
}

// RenderRenovate genera il renovate.json per una criticità e i pacchetti bloccati.
// Deterministico: stesso ingresso, stessi byte (le regole hanno un ordine fisso, i pacchetti
// sono ordinati), con un a capo finale.
func RenderRenovate(p RenovatePolicy, crit string, locks []string) []byte {
	return renderRepositoryRenovate(p, crit, locks, nil)
}

func renderRepositoryRenovate(p RenovatePolicy, crit string, locks []string, current *string) []byte {
	p.normalize()
	if !slices.Contains(metrics.FixCriticalities, crit) {
		crit = "medium"
	}
	c := p.Classes[crit]
	f := RenovateFile{
		Schema: "https://docs.renovatebot.com/renovate-schema.json",
		Description: fmt.Sprintf("Generato da Regia dalla politica di Renovate (criticità %s). Le modifiche si fanno in Regia: "+
			"questo file si riallinea con una pull request.", metrics.CritName[crit]),
		Extends:             []string{"config:recommended"},
		Automerge:           false,
		DependencyDashboard: renovateDash{Enabled: true},
		PackageRules:        []renovateRule{},
	}
	if p.Schedule != "any" {
		f.Timezone = p.Timezone
		f.Schedule = renovateSchedule[p.Schedule]
	}
	if c.MinReleaseAgeDays > 0 {
		unit := "days"
		if c.MinReleaseAgeDays == 1 {
			unit = "day"
		}
		f.MinimumReleaseAge = fmt.Sprintf("%d %s", c.MinReleaseAgeDays, unit)
		// Con «strict» il robot non apre nemmeno la pull request prima dei giorni di stabilità.
		f.InternalChecksFilter = "strict"
	}
	f.PRConcurrentLimit = p.PRLimit
	major := renovateRule{Description: "Le nuove versioni principali (major) non si uniscono mai da sole.", MatchUpdateTypes: []string{"major"}, Automerge: bp(false)}
	if p.MajorApproval {
		major.Description = "Le nuove versioni principali (major) aspettano che una persona le chieda e non si uniscono mai da sole."
		major.DependencyDashboardApproval = bp(true)
	}
	f.PackageRules = append(f.PackageRules, major)
	if p.GroupNonMajor {
		f.PackageRules = append(f.PackageRules, renovateRule{Description: "Correzioni e versioni minori in una proposta per gestore di pacchetti.",
			MatchUpdateTypes: []string{"minor", "patch"}, GroupName: "aggiornamenti {{manager}}", GroupSlug: "aggiornamenti-{{manager}}"})
	}
	f.PackageRules = append(f.PackageRules, repositoryVersionLimits(current)...)
	switch c.Automerge {
	case "patch":
		f.PackageRules = append(f.PackageRules, renovateRule{Description: "Le correzioni (patch) si uniscono da sole se i controlli passano; mai le versioni 0.x.",
			MatchUpdateTypes: []string{"patch"}, MatchCurrentVersion: "!/^0/", Automerge: bp(true)})
	case "minor":
		f.PackageRules = append(f.PackageRules, renovateRule{Description: "Correzioni e versioni minori (dentro gli intervalli) si uniscono da sole se i controlli passano; mai le versioni 0.x.",
			MatchUpdateTypes: []string{"minor", "patch"}, MatchCurrentVersion: "!/^0/", Automerge: bp(true)})
	}
	if p.BlockOverrides {
		f.PackageRules = append(f.PackageRules, renovateRule{Description: "Il robot non tocca override e resolutions: forzare una dipendenza indiretta è una correzione da giudicare in Regia.",
			MatchDepTypes: overrideDepTypes, Enabled: bp(false)})
	}
	if names := lockedNames(locks); p.LockFixes && len(names) > 0 {
		f.PackageRules = append(f.PackageRules, renovateRule{Description: "Correzione delle vulnerabilità in corso in Regia: non aggiornare questi pacchetti finché non è rilasciata.",
			MatchPackageNames: names, Enabled: bp(false)})
	}
	return encodeRenovate(f)
}

func encodeRenovate(f RenovateFile) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(f)
	return buf.Bytes()
}

// Conserviamo solo limiti di versione per un singolo pacchetto in un file preciso.
// Scartiamo la regola intera se contiene altri campi, per non estenderne il campo
// di applicazione o importare permessi di unione dal repository.
func repositoryVersionLimits(current *string) []renovateRule {
	var file struct {
		Rules []json.RawMessage `json:"packageRules"`
	}
	if current == nil || json.Unmarshal([]byte(*current), &file) != nil {
		return nil
	}
	var limits []renovateRule
	for _, raw := range file.Rules {
		var limit struct {
			Description string   `json:"description"`
			Names       []string `json:"matchPackageNames"`
			Files       []string `json:"matchFileNames"`
			Versions    string   `json:"allowedVersions"`
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if dec.Decode(&limit) != nil || len(limit.Names) != 1 || len(limit.Files) != 1 ||
			!literalSelector(limit.Names[0]) || !literalSelector(limit.Files[0]) || strings.TrimSpace(limit.Versions) == "" {
			continue
		}
		limits = append(limits, renovateRule{Description: limit.Description, MatchPackageNames: limit.Names,
			MatchFileNames: limit.Files, AllowedVersions: limit.Versions})
	}
	return limits
}

func literalSelector(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.HasPrefix(s, "/") && !strings.ContainsAny(s, "!*?[]{}()\\")
}

// RenovateDiff è una chiave del file diversa da quella attesa (valori in JSON compatto).
type RenovateDiff struct {
	Key      string `json:"key"`
	Expected string `json:"expected"`
	Current  string `json:"current"`
}

// RenovateComparison confronta il file del repository con quello generato.
type RenovateComparison struct {
	// Status: unknown (il file del repository non è noto), missing (letto: il repository non ha il
	// file; lo imposta chi conosce la lettura, non CompareRenovate), aligned, different, invalid (non è JSON).
	Status      string         `json:"status"`
	Differences []RenovateDiff `json:"differences"`
	// MissingLocks: pacchetti bloccati da una correzione che il file lascia aggiornare.
	MissingLocks []string `json:"missing_locks"`
	// OverridesAllowed: il file lascia che il robot tocchi override e resolutions, e la politica lo vieta.
	OverridesAllowed bool `json:"overrides_allowed"`
}

func canonical(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// CompareRenovate confronta il contenuto presente nel repository con quello generato.
// current nil: il file non è noto.
func CompareRenovate(generated []byte, current *string, p RenovatePolicy, locks []string) RenovateComparison {
	out := RenovateComparison{Status: "unknown", Differences: []RenovateDiff{}, MissingLocks: []string{}}
	if current == nil {
		return out
	}
	// Mappe: il file di Renovate ha chiavi libere (anche del robot) e si confronta chiave per chiave.
	var want, have map[string]any
	_ = json.Unmarshal(generated, &want)
	if err := json.Unmarshal([]byte(*current), &have); err != nil || have == nil {
		out.Status = "invalid"
		return out
	}
	out.Differences = append(out.Differences, renovateDifferences(want, have)...)
	disabledPkg, disabledDep := disabledByRules(have)
	if p.LockFixes {
		for _, l := range lockedNames(locks) {
			if !disabledPkg[strings.ToLower(l)] {
				out.MissingLocks = append(out.MissingLocks, l)
			}
		}
	}
	if p.BlockOverrides {
		for _, d := range overrideDepTypes {
			if !disabledDep[d] {
				out.OverridesAllowed = true
			}
		}
	}
	out.Status = "aligned"
	if len(out.Differences) > 0 || len(out.MissingLocks) > 0 || out.OverridesAllowed {
		out.Status = "different"
	}
	return out
}

// renovateDifferences elenca, in ordine di chiave, le chiavi diverse tra il file atteso e quello
// del repository.
func renovateDifferences(want, have map[string]any) []RenovateDiff {
	var diffs []RenovateDiff
	keys := []string{}
	for k := range want {
		keys = append(keys, k)
	}
	for k := range have {
		if _, ok := want[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k == "$schema" || k == "description" {
			continue
		}
		w, wok := want[k]
		h, hok := have[k]
		if wok && hok && canonical(w) == canonical(h) {
			continue
		}
		d := RenovateDiff{Key: k}
		if wok {
			d.Expected = canonical(w)
		}
		if hok {
			d.Current = canonical(h)
		}
		diffs = append(diffs, d)
	}
	return diffs
}

// disabledByRules legge le regole del file: quali pacchetti (in minuscolo) e tipi di dipendenza sono spenti.
func disabledByRules(have map[string]any) (disabledPkg, disabledDep map[string]bool) {
	disabledPkg, disabledDep = map[string]bool{}, map[string]bool{}
	rules, _ := have["packageRules"].([]any)
	for _, r := range rules {
		m, _ := r.(map[string]any)
		if en, ok := m["enabled"].(bool); !ok || en {
			continue
		}
		for _, k := range []string{"matchPackageNames", "packageNames", "matchDepNames"} {
			names, _ := m[k].([]any)
			for _, n := range names {
				if s, ok := n.(string); ok {
					disabledPkg[strings.ToLower(s)] = true
				}
			}
		}
		deps, _ := m["matchDepTypes"].([]any)
		for _, d := range deps {
			if s, ok := d.(string); ok {
				disabledDep[s] = true
			}
		}
	}
	return disabledPkg, disabledDep
}
