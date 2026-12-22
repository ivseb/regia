package profile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"regia/internal/modules/devsecops/contract"
)

// outcomes sono gli esiti ammessi dal contratto.
var outcomes = []string{"passed", "failed", "skipped", "not_run"}

// defaultOutcomes traduce i valori più comuni (GitHub, Sonar, CI generiche).
var defaultOutcomes = map[string]string{
	"success": "passed", "passed": "passed", "pass": "passed", "ok": "passed", "neutral": "passed", "true": "passed",
	"failure": "failed", "failed": "failed", "fail": "failed", "error": "failed", "cancelled": "failed", "timed_out": "failed",
	"action_required": "failed", "startup_failure": "failed", "false": "failed",
	"skipped": "skipped", "skip": "skipped", "stale": "skipped",
	"": "not_run", "not_run": "not_run", "none": "not_run", "null": "not_run",
}

// Outcome traduce un valore in un esito del contratto, con la tabella del profilo prima.
func Outcome(v string, custom map[string]string) string {
	if o, ok := custom[v]; ok {
		return o
	}
	if o, ok := defaultOutcomes[strings.ToLower(strings.TrimSpace(v))]; ok {
		return o
	}
	return "not_run"
}

// ReleaseInput è una Release di GitHub già letta, con gli allegati richiesti dal profilo.
type ReleaseInput struct {
	Service     contract.Service
	Tag         string
	Name        string
	Author      string
	URL         string
	Commit      string // commit del tag, se noto
	PublishedAt time.Time
	// Assets: nome del file → contenuto (solo gli allegati del profilo presenti).
	Assets map[string][]byte
	// Present: nomi di tutti gli allegati della Release (per gli avvisi).
	Present []string
}

// ReleaseOutput sono gli oggetti del contratto ricavati da una Release.
type ReleaseOutput struct {
	Release  contract.Release     `json:"release"`
	SBOM     *contract.SBOM       `json:"sbom,omitempty"`
	Vulns    *contract.VulnReport `json:"vulnerabilities,omitempty"`
	Warnings []string             `json:"warnings,omitempty"`
}

// AcceptsTag dice se il profilo legge una Release con quel tag (filtro generale).
func (d *Definition) AcceptsTag(tag string, prerelease bool) bool {
	return d.AcceptsRepoTag("", tag, prerelease)
}

// AcceptsRepoTag dice se il profilo legge una Release del repository con quel tag: il filtro
// scelto per il repository, se c'è, vale al posto di quello generale.
func (d *Definition) AcceptsRepoTag(repo, tag string, prerelease bool) bool {
	if d == nil || d.Release == nil {
		return !prerelease
	}
	if prerelease && !d.Release.IncludePrereleases {
		return false
	}
	filter := d.Release.TagFilter
	if f, ok := d.Release.TagFilters[repo]; ok && repo != "" {
		filter = f
	}
	if filter != "" {
		ok, _ := path.Match(filter, tag)
		return ok
	}
	return true
}

// ExtractRelease traduce una Release negli oggetti del contratto. Senza profilo (d nil o
// senza sezione release) usa solo i dati base: tag, data, autore. L'ambiente è quello del registro
// di rilascio, altrimenti del profilo, altrimenti defaultEnv (l'integrazione); se nessuno lo dice
// resta vuoto.
func (d *Definition) ExtractRelease(in ReleaseInput, defaultEnv string) ReleaseOutput {
	var spec *ReleaseSpec
	if d != nil {
		spec = d.Release
	}
	env := defaultEnv
	prefix := "v"
	if spec != nil {
		if spec.Environment != "" {
			env = spec.Environment
		}
		prefix = spec.TagPrefix
	}
	// Senza un ambiente indicato la Release è solo una versione pubblicata: dove gira lo dicono i deploy.
	version := in.Tag
	if prefix != "" && strings.HasPrefix(version, prefix) && len(version) > len(prefix) {
		version = version[len(prefix):]
	}
	out := ReleaseOutput{Release: contract.Release{
		Service: in.Service, Version: version, Commit: in.Commit, Environment: env,
		RequestedBy: in.Author, ReleaseURL: in.URL, At: in.PublishedAt.UTC(),
	}}
	if spec == nil {
		return out
	}
	x := &releaseExtraction{spec: spec, in: in, out: &out}

	// Registro di rilascio.
	cvesFromRecord := x.readRecord()
	if out.Release.Environment == "" {
		out.Release.Environment = env
	}
	x.readChecks()
	x.readVulnerabilities()
	if out.Release.CVEsAtRelease == nil && cvesFromRecord != nil {
		out.Release.CVEsAtRelease = cvesFromRecord
	}
	x.readSBOM()
	return out
}

// releaseExtraction è lo stato condiviso dai passi che leggono gli allegati di una Release.
type releaseExtraction struct {
	spec *ReleaseSpec
	in   ReleaseInput
	out  *ReleaseOutput
}

// warn aggiunge un avviso al risultato.
func (x *releaseExtraction) warn(f string, a ...any) {
	x.out.Warnings = append(x.out.Warnings, fmt.Sprintf(f, a...))
}

// asset dà il contenuto di un allegato, con un avviso se manca.
func (x *releaseExtraction) asset(name string) ([]byte, bool) {
	b, ok := x.in.Assets[name]
	if !ok {
		x.warn("allegato %s assente nella Release %s", name, x.in.Tag)
	}
	return b, ok
}

// readRecord applica il registro di rilascio e restituisce le CVE che dichiara, se ci sono.
func (x *releaseExtraction) readRecord() *contract.VulnSummary {
	rec := x.spec.Record
	if rec == nil {
		return nil
	}
	raw, ok := x.asset(rec.Asset)
	if !ok {
		return nil
	}
	doc, err := decodeJSON(raw)
	if err != nil {
		x.warn("%s non è un JSON valido: %v", rec.Asset, err)
		return nil
	}
	return applyRecord(&x.out.Release, rec.Fields, doc, x.warn)
}

// readChecks legge gli esiti dei controlli del commit rilasciato.
func (x *releaseExtraction) readChecks() {
	cs := x.spec.Checks
	if cs == nil {
		return
	}
	raw, ok := x.asset(cs.Asset)
	if !ok {
		return
	}
	doc, err := decodeJSON(raw)
	if err != nil {
		x.warn("%s non è un JSON valido: %v", cs.Asset, err)
		return
	}
	x.out.Release.Checks = extractChecks(cs, doc)
	if len(x.out.Release.Checks) == 0 {
		x.warn("%s non contiene esiti leggibili con le fonti del profilo", cs.Asset)
	}
}

// readVulnerabilities legge il rapporto delle vulnerabilità al rilascio e ne riassume le CVE.
func (x *releaseExtraction) readVulnerabilities() {
	vs := x.spec.Vulnerabilities
	if vs == nil {
		return
	}
	raw, ok := x.asset(vs.Asset)
	if !ok {
		return
	}
	rep, err := ParseVulnReport(raw, vs.Format)
	if err != nil {
		x.warn("%s: %v", vs.Asset, err)
		return
	}
	out := x.out
	rep.Service = x.in.Service
	rep.Version = out.Release.Version
	rep.Digest = out.Release.Digest
	if rep.ScannedAt.IsZero() {
		rep.ScannedAt = out.Release.At
	}
	out.Vulns = rep
	sum := Summarize(rep.Vulnerabilities)
	out.Release.CVEsAtRelease = &sum
}

// readSBOM legge l'SBOM allegato alla Release.
func (x *releaseExtraction) readSBOM() {
	ss := x.spec.SBOM
	if ss == nil {
		return
	}
	raw, ok := x.asset(ss.Asset)
	if !ok {
		return
	}
	format, err := SBOMFormat(raw, ss.Format)
	if err != nil {
		x.warn("%s: %v", ss.Asset, err)
		return
	}
	out := x.out
	out.SBOM = &contract.SBOM{Service: x.in.Service, Version: out.Release.Version, Digest: out.Release.Digest, Format: format,
		Document: json.RawMessage(bytes.TrimSpace(raw))}
}

// applyRecord valorizza la Release con i campi del registro; restituisce il riassunto
// delle CVE se il registro lo porta.
func applyRecord(r *contract.Release, fields map[string]Path, doc any, warn func(string, ...any)) *contract.VulnSummary {
	str := func(k string, dst *string) {
		if p, ok := fields[k]; ok {
			if v := p.Text(doc); v != "" {
				*dst = v
			}
		}
	}
	str("version", &r.Version)
	str("commit", &r.Commit)
	str("image", &r.Image)
	str("digest", &r.Digest)
	str("environment", &r.Environment)
	str("change_number", &r.ChangeNumber)
	str("change_title", &r.ChangeTitle)
	str("requested_by", &r.RequestedBy)
	str("approved_by", &r.ApprovedBy)
	str("pull_request", &r.PullRequest)
	if p, ok := fields["approved_at"]; ok {
		if t, ok := p.Time(doc); ok {
			r.ApprovedAt = &t
		}
	}
	if p, ok := fields["at"]; ok {
		if t, ok := p.Time(doc); ok {
			r.At = t
		} else if p.Text(doc) != "" {
			warn("istante del rilascio non leggibile: %q", p.Text(doc))
		}
	}
	var sum contract.VulnSummary
	found := false
	for k, dst := range map[string]*int{"cves.critical": &sum.Critical, "cves.high": &sum.High, "cves.medium": &sum.Medium,
		"cves.low": &sum.Low, "cves.fixable_critical": &sum.FixableCritical, "cves.fixable_high": &sum.FixableHigh} {
		if p, ok := fields[k]; ok {
			if n, ok := p.Int(doc); ok {
				*dst = n
				found = true
			}
		}
	}
	if !found {
		return nil
	}
	return &sum
}

// extractChecks legge gli esiti dalle fonti del profilo, senza duplicati per nome.
func extractChecks(cs *AssetChecksSpec, doc any) []contract.CheckResult {
	var out []contract.CheckResult
	seen := map[string]bool{}
	add := func(c contract.CheckResult) {
		c.Name = strings.TrimSpace(c.Name)
		if c.Name == "" || seen[c.Name] {
			return
		}
		seen[c.Name] = true
		out = append(out, c)
	}
	for _, s := range cs.Sources {
		if s.OnlyIfEmpty && len(out) > 0 {
			continue
		}
		switch s.Kind {
		case "map":
			v, ok := Path{s.Path}.Value(doc)
			m, isMap := v.(map[string]any)
			if !ok || !isMap {
				continue
			}
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				val := m[k]
				// Il valore può essere l'esito o un oggetto con outcome/mode.
				if obj, ok := val.(map[string]any); ok {
					add(contract.CheckResult{Name: k, Outcome: Outcome(Path{"outcome", "conclusion", "status"}.Text(obj), cs.Outcomes),
						Mode: normMode(Path{"mode"}.Text(obj)), Summary: Path{"summary"}.Text(obj), URL: Path{"url"}.Text(obj)})
					continue
				}
				add(contract.CheckResult{Name: k, Outcome: Outcome(scalarString(val), cs.Outcomes)})
			}
		case "list":
			v, ok := Path{s.Path}.Value(doc)
			list, isList := v.([]any)
			if !ok || !isList {
				continue
			}
			for _, it := range list {
				add(contract.CheckResult{
					Name: Path{s.Name}.Text(it), Outcome: Outcome(Path{s.Outcome}.Text(it), cs.Outcomes),
					URL: optText(s.URL, it), Summary: optText(s.Summary, it), Mode: normMode(optText(s.Mode, it)),
				})
			}
		case "single":
			if v, ok := (Path{s.Outcome}).Value(doc); ok {
				add(contract.CheckResult{Name: s.Name, Outcome: Outcome(scalarString(v), cs.Outcomes), URL: optText(s.URL, doc),
					Summary: optText(s.Summary, doc), Mode: normMode(optText(s.Mode, doc))})
			}
		}
	}
	return out
}

func optText(p string, doc any) string {
	if p == "" {
		return ""
	}
	return Path{p}.Text(doc)
}

func normMode(m string) string {
	switch strings.ToLower(m) {
	case "off", "warn", "block":
		return strings.ToLower(m)
	}
	return ""
}

func decodeJSON(raw []byte) (any, error) {
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}
