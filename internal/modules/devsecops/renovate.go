package devsecops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/sqlval"
)

// Renovate governato.
//
// Renovate mal configurato ha rotto applicazioni: versioni appena uscite unite da sole,
// override proposti dal robot, aggiornamenti che litigano con una correzione in corso. Qui la
// sicurezza decide una politica per criticità dell'applicazione (la stessa scala della politica
// delle correzioni: le applicazioni senza criticità valgono «medium»): quanti giorni deve avere
// una versione prima di essere proposta, cosa può unirsi da sé (mai una major, mai sulle
// critiche), raggruppamenti, orari, divieto degli override e blocco dei pacchetti in correzione.
//
// Da politica e blocchi Regia ricava il renovate.json di ogni servizio in modo deterministico
// (stesso ingresso, stessi byte), lo confronta con quello presente nel repository e lo propone
// solo con una pull request (il connettore, se sa farlo; altrimenti il file si copia). Il CI lo
// legge come legge fix-locks.

// RenovateClass è ciò che vale per una criticità.
type RenovateClass struct {
	// MinReleaseAgeDays: giorni da quando una versione è uscita prima di proporla.
	MinReleaseAgeDays int `json:"min_release_age_days"`
	// Automerge: none (mai da sé), patch (solo le correzioni), minor (dentro gli intervalli:
	// patch e minor). Mai le major; mai sulle applicazioni critiche.
	Automerge string `json:"automerge"`
}

// RenovatePolicy è la politica di Renovate del tenant.
type RenovatePolicy struct {
	Classes map[string]RenovateClass `json:"classes"`
	// Schedule: any (sempre), weekdays_night (notte dei giorni feriali), weekend, monday_morning.
	Schedule string `json:"schedule"`
	Timezone string `json:"timezone"`
	// GroupNonMajor: patch e minor in una sola pull request.
	GroupNonMajor bool `json:"group_non_major"`
	// MajorApproval: le major aspettano che una persona le chieda (Dependency Dashboard).
	MajorApproval bool `json:"major_approval"`
	// PRLimit: pull request del robot aperte insieme (0 = nessun limite).
	PRLimit int `json:"pr_limit"`
	// BlockOverrides: il robot non tocca override e resolutions: li decide una correzione giudicata.
	BlockOverrides bool `json:"block_overrides"`
	// LockFixes: i pacchetti delle correzioni in corso sono bloccati.
	LockFixes bool `json:"lock_fixes"`
}

// Valori ammessi della politica.
var (
	RenovateSchedules = []string{"any", "weekdays_night", "weekend", "monday_morning"}
	RenovateAutomerge = []string{"none", "patch", "minor"}
	renovateSchedule  = map[string][]string{
		"weekdays_night": {"after 10pm every weekday", "before 5am every weekday"},
		"weekend":        {"every weekend"},
		"monday_morning": {"before 9am on monday"},
	}
	tzRe = regexp.MustCompile(`^[A-Za-z]+(/[A-Za-z0-9_+-]+){0,2}$`)
)

// MaxReleaseAgeDays: oltre tre mesi non ha senso aspettare una versione.
const MaxReleaseAgeDays = 90

// DefaultRenovatePolicy: prudente. Più la criticità è alta, più si aspetta; unione da sé solo
// delle patch sulle applicazioni basse e medie; niente override; pacchetti in correzione bloccati.
func DefaultRenovatePolicy() RenovatePolicy {
	return RenovatePolicy{
		Classes: map[string]RenovateClass{
			"low":      {MinReleaseAgeDays: 3, Automerge: "patch"},
			"medium":   {MinReleaseAgeDays: 7, Automerge: "patch"},
			"high":     {MinReleaseAgeDays: 14, Automerge: "none"},
			"critical": {MinReleaseAgeDays: 14, Automerge: "none"},
		},
		Schedule: "weekdays_night", Timezone: "Europe/Rome", GroupNonMajor: true, MajorApproval: true, PRLimit: 5,
		BlockOverrides: true, LockFixes: true,
	}
}

func (p *RenovatePolicy) normalize() {
	def := DefaultRenovatePolicy()
	if p.Classes == nil {
		p.Classes = map[string]RenovateClass{}
	}
	for _, k := range FixCriticalities {
		c, ok := p.Classes[k]
		if !ok || c.MinReleaseAgeDays < 0 || c.MinReleaseAgeDays > MaxReleaseAgeDays {
			c.MinReleaseAgeDays = def.Classes[k].MinReleaseAgeDays
		}
		if !slices.Contains(RenovateAutomerge, c.Automerge) || (k == "critical" && c.Automerge != "none") {
			c.Automerge = def.Classes[k].Automerge
		}
		p.Classes[k] = c
	}
	for k := range p.Classes {
		if !slices.Contains(FixCriticalities, k) {
			delete(p.Classes, k)
		}
	}
	if !slices.Contains(RenovateSchedules, p.Schedule) {
		p.Schedule = def.Schedule
	}
	if !tzRe.MatchString(p.Timezone) {
		p.Timezone = def.Timezone
	}
	p.PRLimit = min(max(p.PRLimit, 0), 50)
}

func (p RenovatePolicy) validate() error {
	for _, k := range FixCriticalities {
		c, ok := p.Classes[k]
		if !ok {
			return engine.InvalidCode("validation.devsecops.renovate_classes", "classes", "indica giorni e unione per ogni criticità")
		}
		if c.MinReleaseAgeDays < 0 || c.MinReleaseAgeDays > MaxReleaseAgeDays {
			return engine.InvalidParams("validation.devsecops.renovate_days", "classes", map[string]any{"max": MaxReleaseAgeDays},
				"i giorni di stabilità vanno da 0 a %d", MaxReleaseAgeDays)
		}
		if !slices.Contains(RenovateAutomerge, c.Automerge) {
			return engine.InvalidValue("classes", "unione da sé: none, patch o minor")
		}
		if k == "critical" && c.Automerge != "none" {
			return engine.InvalidCode("validation.devsecops.renovate_automerge_critical", "classes",
				"sulle applicazioni critiche nessun aggiornamento si unisce da sé")
		}
	}
	if !slices.Contains(RenovateSchedules, p.Schedule) {
		return engine.InvalidValue("schedule", "orario non valido")
	}
	if !tzRe.MatchString(p.Timezone) {
		return engine.InvalidCode("validation.devsecops.renovate_timezone", "timezone", "fuso orario non valido (es. Europe/Rome)")
	}
	if p.PRLimit < 0 || p.PRLimit > 50 {
		return engine.OutOfRange("pr_limit", 0, 50, "le pull request aperte insieme vanno da 0 (nessun limite) a 50")
	}
	return nil
}

func loadRenovatePolicy(ctx context.Context, tx pgx.Tx) (RenovatePolicy, bool, error) {
	var raw []byte
	err := tx.QueryRow(ctx, "select policy from renovate_policy").Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultRenovatePolicy(), true, nil
	}
	if err != nil {
		return RenovatePolicy{}, false, err
	}
	var p RenovatePolicy
	if err := json.Unmarshal(raw, &p); err != nil {
		return RenovatePolicy{}, false, err
	}
	p.normalize()
	return p, false, nil
}

// RenovatePolicyView è la politica con chi può cambiarla.
type RenovatePolicyView struct {
	Policy        RenovatePolicy `json:"policy"`
	Default       bool           `json:"default"`
	CanConfigure  bool           `json:"can_configure"`
	Criticalities []string       `json:"criticalities"`
	Schedules     []string       `json:"schedules"`
	Automerge     []string       `json:"automerge"`
	MaxDays       int            `json:"max_days"`
	// Example: il renovate.json che ne esce per un'applicazione a criticità media, senza blocchi.
	Example string `json:"example"`
}

// GetRenovatePolicy legge la politica di Renovate.
func (s *Service) GetRenovatePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*RenovatePolicyView, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	p, def, err := loadRenovatePolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	return &RenovatePolicyView{Policy: p, Default: def, CanConfigure: canSecure(actor), Criticalities: FixCriticalities, Schedules: RenovateSchedules,
		Automerge: RenovateAutomerge, MaxDays: MaxReleaseAgeDays, Example: string(RenderRenovate(p, "medium", nil))}, nil
}

// SaveRenovatePolicy salva la politica (chi fa sicurezza).
func (s *Service) SaveRenovatePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, in RenovatePolicy) (*RenovatePolicyView, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	in.normalize()
	raw, _ := json.Marshal(in)
	if _, err := tx.Exec(ctx, `insert into renovate_policy (tenant_id, policy, updated_by, updated_at) values (app_tenant(), $1, $2, $3)
		on conflict (tenant_id) do update set policy = excluded.policy, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		raw, sqlval.NullableTrim(actor.MemberID), s.now()); err != nil {
		return nil, err
	}
	auto := map[string]string{}
	for k, c := range in.Classes {
		auto[k] = fmt.Sprintf("%d giorni, %s", c.MinReleaseAgeDays, c.Automerge)
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.renovate_policy", "renovate_policy", "", map[string]any{"classes": auto, "schedule": in.Schedule,
		"block_overrides": in.BlockOverrides, "lock_fixes": in.LockFixes}); err != nil {
		return nil, err
	}
	return s.GetRenovatePolicy(ctx, tx, actor)
}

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
	MatchDepTypes               []string `json:"matchDepTypes,omitempty"`
	MatchUpdateTypes            []string `json:"matchUpdateTypes,omitempty"`
	MatchCurrentVersion         string   `json:"matchCurrentVersion,omitempty"`
	GroupName                   string   `json:"groupName,omitempty"`
	Automerge                   *bool    `json:"automerge,omitempty"`
	DependencyDashboardApproval *bool    `json:"dependencyDashboardApproval,omitempty"`
	Enabled                     *bool    `json:"enabled,omitempty"`
}

// L'ordine dei campi è quello del file: json.Marshal di una struttura lo rispetta.
type renovateFile struct {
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
	p.normalize()
	if !slices.Contains(FixCriticalities, crit) {
		crit = "medium"
	}
	c := p.Classes[crit]
	f := renovateFile{
		Schema: "https://docs.renovatebot.com/renovate-schema.json",
		Description: fmt.Sprintf("Generato da Regia dalla politica di Renovate (criticità %s). Le modifiche si fanno in Regia: "+
			"questo file si riallinea con una pull request.", critName[crit]),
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
		f.PackageRules = append(f.PackageRules, renovateRule{Description: "Correzioni e versioni minori in una sola pull request.",
			MatchUpdateTypes: []string{"minor", "patch"}, GroupName: "aggiornamenti non major"})
	}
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
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(f)
	return buf.Bytes()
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
	var want, have map[string]any
	_ = json.Unmarshal(generated, &want)
	if err := json.Unmarshal([]byte(*current), &have); err != nil || have == nil {
		out.Status = "invalid"
		return out
	}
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
		out.Differences = append(out.Differences, d)
	}
	// Le regole del file: quali pacchetti e tipi di dipendenza sono spenti.
	disabledPkg, disabledDep := map[string]bool{}, map[string]bool{}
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

// ---------------------------------------------------------------------------
// Il servizio: configurazione, confronto, aggiornamenti in attesa

// serviceInfo è un servizio con l'applicazione e la criticità.
type serviceInfo struct {
	ID, Name    string
	Repository  *string
	Provider    *string
	AppID       *string
	AppKey      *string
	App         *string
	Criticality *string
}

// resolveService trova un servizio per id, nome o repository.
func resolveService(ctx context.Context, tx pgx.Tx, ref string) (*serviceInfo, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, engine.Required("service", "indica il servizio (o il repository)")
	}
	var si serviceInfo
	err := tx.QueryRow(ctx, `select sv.id::text, sv.name, sv.repository, sv.provider, sv.application_element_id::text, ae.ref, ae.title, a.criticality
		from services sv
		left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id
		left join ext_application a on a.tenant_id = sv.tenant_id and a.element_id = sv.application_element_id
		where sv.archived_at is null and (sv.id::text = $1 or lower(sv.name) = lower($1) or lower(coalesce(sv.repository, '')) = lower($1))
		order by (sv.id::text = $1) desc, (lower(sv.name) = lower($1)) desc limit 1`, ref).
		Scan(&si.ID, &si.Name, &si.Repository, &si.Provider, &si.AppID, &si.AppKey, &si.App, &si.Criticality)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return &si, err
}

func (si *serviceInfo) crit() string {
	if si.Criticality != nil && slices.Contains(FixCriticalities, *si.Criticality) {
		return *si.Criticality
	}
	return "medium"
}

// serviceLocks: i pacchetti delle correzioni in corso del servizio (come FixLocks).
func serviceLocks(ctx context.Context, tx pgx.Tx, serviceIDs []string) ([]FixLock, error) {
	rows, err := tx.Query(ctx, `select distinct c.package, sv.name, 'FX-' || fa.number, fa.status, fa.url
		from fix_attempts fa join services sv on sv.tenant_id = fa.tenant_id and sv.id = fa.service_id
		join fix_attempt_changes c on c.tenant_id = fa.tenant_id and c.attempt_id = fa.id and c.strategy <> 'undeclared' and c.layer = 'app'
		where fa.status in ('proposed','ready','merged') and fa.service_id = any($1::uuid[])
		order by 1, 3`, serviceIDs)
	if err != nil {
		return nil, err
	}
	out := []FixLock{}
	var l FixLock
	_, err = pgx.ForEachRow(rows, []any{&l.Package, &l.Service, &l.Fix, &l.Status, &l.URL}, func() error {
		out = append(out, l)
		return nil
	})
	return out, err
}

// RepoConfig è il renovate.json letto dal repository.
type RepoConfig struct {
	Path    string    `json:"path"`
	Content string    `json:"content"`
	Source  string    `json:"source"` // ci | connector
	ReadAt  time.Time `json:"read_at"`
}

// DepPackage è un pacchetto mosso da un aggiornamento.
type DepPackage struct {
	Name    string `json:"name"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	DepType string `json:"dep_type,omitempty"`
}

// DependencyUpdate è un aggiornamento proposto dal robot e ancora aperto.
type DependencyUpdate struct {
	ID         string  `json:"id"`
	ServiceID  string  `json:"service_id"`
	Service    string  `json:"service"`
	Ref        string  `json:"ref"`
	Engine     string  `json:"engine"`
	Title      string  `json:"title"`
	URL        *string `json:"url"`
	UpdateType string  `json:"update_type"`
	// State: open (c'è la pull request) o pending_approval (il robot l'ha trovato e la apre solo
	// quando qualcuno la chiede dal suo cruscotto nel repository).
	State    string       `json:"state"`
	Packages []DepPackage `json:"packages"`
	// Impact: il confronto con l'immagine proposta, se la pipeline l'ha mandato.
	Impact    *UpdateImpact `json:"impact"`
	Override  bool          `json:"override"`
	Automerge bool          `json:"automerge"`
	OpenedAt  time.Time     `json:"opened_at"`
	SeenAt    time.Time     `json:"seen_at"`
	Days      int           `json:"days"`
	// Locked: i pacchetti bloccati da una correzione in corso che l'aggiornamento tocca, con la correzione.
	Locked []FixLock `json:"locked"`
	// Risk: ok, locked (litiga con una correzione in corso), override (introduce un override).
	Risk string `json:"risk"`
	// L'applicazione del servizio (nil se il servizio non ne ha una).
	ApplicationKey *string `json:"application_key"`
	Application    *string `json:"application"`
}

// openUpdates legge gli aggiornamenti aperti dei servizi e li confronta con i blocchi.
func (s *Service) openUpdates(ctx context.Context, tx pgx.Tx, serviceIDs []string) ([]DependencyUpdate, error) {
	locks, err := serviceLocks(ctx, tx, serviceIDs)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select u.id::text, u.service_id::text, sv.name, ae.ref, ae.title, u.ref, u.engine, u.title, u.url, u.update_type, u.state, u.packages, u.override,
		u.automerge, u.opened_at, u.seen_at, u.impact
		from dependency_updates u join services sv on sv.tenant_id = u.tenant_id and sv.id = u.service_id
		left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id and ae.deleted_at is null
		where sv.archived_at is null and u.closed_at is null and u.service_id = any($1::uuid[]) order by u.opened_at, u.ref, u.id`, serviceIDs)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := []DependencyUpdate{}
	var u DependencyUpdate
	var raw, impactRaw []byte
	_, err = pgx.ForEachRow(rows, []any{&u.ID, &u.ServiceID, &u.Service, &u.ApplicationKey, &u.Application, &u.Ref, &u.Engine, &u.Title, &u.URL, &u.UpdateType, &u.State, &raw, &u.Override, &u.Automerge,
		&u.OpenedAt, &u.SeenAt, &impactRaw}, func() error {
		x := u
		x.Packages = []DepPackage{}
		_ = json.Unmarshal(raw, &x.Packages)
		x.Impact = nil
		if len(impactRaw) > 0 {
			var im UpdateImpact
			if json.Unmarshal(impactRaw, &im) == nil {
				x.Impact = &im
			}
		}
		x.Days = max(0, int(now.Sub(x.OpenedAt).Hours()/24))
		x.Locked = []FixLock{}
		for _, l := range locks {
			if l.Service != x.Service {
				continue
			}
			for _, p := range x.Packages {
				if strings.EqualFold(p.Name, l.Package) {
					x.Locked = append(x.Locked, l)
					break
				}
			}
		}
		switch {
		case len(x.Locked) > 0:
			x.Risk = "locked"
		case x.Override:
			x.Risk = "override"
		default:
			x.Risk = "ok"
		}
		out = append(out, x)
		return nil
	})
	return out, err
}

// RenovateProposal è una pull request della configurazione proposta da Regia.
type RenovateProposal struct {
	Repository string    `json:"repository"`
	Path       string    `json:"path"`
	Branch     string    `json:"branch"`
	Number     *int      `json:"number"`
	URL        *string   `json:"url"`
	By         *string   `json:"by"`
	At         time.Time `json:"at"`
	// ClosedAt: la sincronizzazione del connettore non la trova più tra le aperte (unita o chiusa).
	ClosedAt *time.Time `json:"closed_at"`
}

// RenovateServiceView è la configurazione di Renovate di un servizio.
type RenovateServiceView struct {
	ServiceID   string          `json:"service_id"`
	Service     string          `json:"service"`
	Repository  *string         `json:"repository"`
	Provider    *string         `json:"provider"`
	AppID       *string         `json:"application_id"`
	AppKey      *string         `json:"application_key"`
	App         *string         `json:"application"`
	Criticality string          `json:"criticality"`
	Class       RenovateClass   `json:"class"`
	Path        string          `json:"path"`
	Config      json.RawMessage `json:"config"`
	Content     string          `json:"content"`
	Locks       []FixLock       `json:"locks"`
	// Current: il file del repository, l'ultimo letto (nil: non noto o assente).
	Current *RepoConfig `json:"current"`
	// MissingReadAt: l'ultima lettura ha trovato il repository senza file di Renovate (nil: il
	// file c'è o il repository non è mai stato letto).
	MissingReadAt *time.Time `json:"missing_read_at"`
	// Dependabot: dal repository sono arrivate pull request di Dependabot (aperte o chiuse).
	Dependabot bool               `json:"dependabot"`
	Comparison RenovateComparison `json:"comparison"`
	Updates    []DependencyUpdate `json:"updates"`
	Proposals  []RenovateProposal `json:"proposals"`
	// PullRequestRepo: il repository su cui un connettore può aprire la pull request (nil: si copia il file).
	PullRequestRepo *string `json:"pull_request_repository"`
	// PullRequestVia: il connettore che apre la pull request (github o gitea; vuoto: nessuno).
	PullRequestVia string `json:"pull_request_via"`
	// CanPropose: l'utente può proporre la configurazione (sicurezza o referente del team owner).
	CanPropose bool `json:"can_propose"`
}

// RenovateForService calcola la configurazione di un servizio (id, nome o repository).
func (s *Service) RenovateForService(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*RenovateServiceView, error) {
	if !actor.Has(PermRead) && !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	si, err := resolveService(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	pol, _, err := loadRenovatePolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	locks, err := serviceLocks(ctx, tx, []string{si.ID})
	if err != nil {
		return nil, err
	}
	names := make([]string, len(locks))
	for i, l := range locks {
		names[i] = l.Package
	}
	content := RenderRenovate(pol, si.crit(), names)
	v := &RenovateServiceView{ServiceID: si.ID, Service: si.Name, Repository: si.Repository, Provider: si.Provider, AppID: si.AppID, AppKey: si.AppKey,
		App: si.App, Criticality: si.crit(), Class: pol.Classes[si.crit()], Path: RenovatePath, Config: json.RawMessage(bytes.TrimSpace(content)),
		Content: string(content), Locks: locks, Updates: []DependencyUpdate{}, Proposals: []RenovateProposal{}}
	var rc RepoConfig
	var found bool
	err = tx.QueryRow(ctx, "select path, content, source, read_at, found from renovate_repo_configs where service_id = $1", si.ID).
		Scan(&rc.Path, &rc.Content, &rc.Source, &rc.ReadAt, &found)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	case found:
		v.Current = &rc
		v.Path = rc.Path
	default:
		v.MissingReadAt = &rc.ReadAt
	}
	var cur *string
	if v.Current != nil {
		cur = &v.Current.Content
	}
	v.Comparison = CompareRenovate(content, cur, pol, names)
	if v.MissingReadAt != nil {
		v.Comparison.Status = "missing"
	}
	if err := tx.QueryRow(ctx, "select exists (select 1 from dependency_updates where service_id = $1 and engine = $2)", si.ID, contract.EngineDependabot).
		Scan(&v.Dependabot); err != nil {
		return nil, err
	}
	if v.Updates, err = s.openUpdates(ctx, tx, []string{si.ID}); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select p.repository, p.path, p.branch, p.pr_number, p.pr_url, m.display_name, p.created_at, p.closed_at from renovate_proposals p
		left join members m on m.tenant_id = p.tenant_id and m.id = p.created_by where p.service_id = $1 order by p.created_at desc limit 10`, si.ID)
	if err != nil {
		return nil, err
	}
	var pr RenovateProposal
	if _, err := pgx.ForEachRow(rows, []any{&pr.Repository, &pr.Path, &pr.Branch, &pr.Number, &pr.URL, &pr.By, &pr.At, &pr.ClosedAt}, func() error {
		v.Proposals = append(v.Proposals, pr)
		return nil
	}); err != nil {
		return nil, err
	}
	// Il connettore che può aprire la pull request: un repository GitHub o Gitea attivo con lo
	// stesso nome; prima quello del provider del servizio, poi GitHub.
	if si.Repository != nil && *si.Repository != "" {
		var full, kind string
		provider := ""
		if si.Provider != nil {
			provider = *si.Provider
		}
		err := tx.QueryRow(ctx, `select r.full_name, i.kind from connector_repositories r
			join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.active and i.kind in ('github', 'gitea')
			where lower(r.full_name) = lower($1) and r.missing_since is null and not r.archived
			order by (i.kind = $2) desc, (i.kind = 'github') desc limit 1`, *si.Repository, provider).Scan(&full, &kind)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return nil, err
		default:
			v.PullRequestRepo, v.PullRequestVia = &full, kind
		}
	}
	if v.CanPropose, err = mayActOnApp(ctx, tx, actor, si.AppID); err != nil {
		return nil, err
	}
	return v, nil
}

// mayActOnApp: chi fa sicurezza ovunque; il referente del team owner sulle sue applicazioni.
func mayActOnApp(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID *string) (bool, error) {
	if canSecure(actor) {
		return true, nil
	}
	if !canAct(actor) || appID == nil {
		return false, nil
	}
	led, err := ledApps(ctx, tx, actor)
	return slices.Contains(led, *appID), err
}

// SaveRepoConfig registra il renovate.json letto dal repository (dal connettore).
func (s *Service) SaveRepoConfig(ctx context.Context, tx pgx.Tx, serviceID, path, content, source string) error {
	if len(content) > 200000 {
		return engine.InvalidCode("validation.devsecops.renovate_config_too_big", "config", "il file di configurazione è troppo grande")
	}
	path = clip(path, 300)
	if path == "" {
		path = RenovatePath
	}
	return s.saveRepoConfig(ctx, tx, serviceID, path, content, source, true)
}

// RepoConfigMissing registra che il repository, letto ora, non ha (più) un file di
// configurazione di Renovate: «letto, il file non c'è» è diverso da «mai letto».
func (s *Service) RepoConfigMissing(ctx context.Context, tx pgx.Tx, serviceID, source string) error {
	return s.saveRepoConfig(ctx, tx, serviceID, RenovatePath, "", source, false)
}

func (s *Service) saveRepoConfig(ctx context.Context, tx pgx.Tx, serviceID, path, content, source string, found bool) error {
	_, err := tx.Exec(ctx, `insert into renovate_repo_configs (tenant_id, service_id, path, content, source, read_at, found) values (app_tenant(), $1, $2, $3, $4, $5, $6)
		on conflict (tenant_id, service_id) do update set path = excluded.path, content = excluded.content, source = excluded.source, read_at = excluded.read_at,
		  found = excluded.found`,
		serviceID, path, content, source, s.now(), found)
	return err
}

// RecordRenovateProposal registra la pull request aperta dal connettore.
func (s *Service) RecordRenovateProposal(ctx context.Context, tx pgx.Tx, actor engine.Actor, serviceID, repository, path, branch string, number int, url string) error {
	if _, err := tx.Exec(ctx, `insert into renovate_proposals (tenant_id, service_id, repository, path, branch, pr_number, pr_url, created_by, created_at)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8)`, serviceID, repository, path, branch, number, sqlval.NullableTrim(url), sqlval.NullableTrim(actor.MemberID), s.now()); err != nil {
		return err
	}
	return auditEvent(ctx, tx, actor, "devsecops.renovate_pr", "service", serviceID, map[string]any{"repository": repository, "path": path,
		"pull_request": number, "url": url})
}

// ---------------------------------------------------------------------------
// Aggiornamenti in attesa mandati dal CI (contratto neutro)

// DependencyUpdatesInput è l'invio del CI: l'elenco completo degli aggiornamenti aperti dal robot
// per un servizio (chi manca si chiude) e, se c'è, il file di configurazione del repository.
type DependencyUpdatesInput struct {
	Service contract.Service        `json:"service"`
	Engine  string                  `json:"engine,omitempty"`
	At      time.Time               `json:"at,omitempty"`
	Config  *RepoConfigInput        `json:"config,omitempty"`
	Updates []DependencyUpdateInput `json:"updates"`
}

// RepoConfigInput è il file di configurazione presente nel repository.
type RepoConfigInput struct {
	Path    string `json:"path,omitempty"`
	Content string `json:"content"`
}

// DependencyUpdateInput è un aggiornamento aperto.
type DependencyUpdateInput struct {
	Ref        string `json:"ref"`
	Title      string `json:"title,omitempty"`
	URL        string `json:"url,omitempty"`
	UpdateType string `json:"update_type,omitempty"`
	// State: open (predefinito) o pending_approval.
	State     string       `json:"state,omitempty"`
	OpenedAt  time.Time    `json:"opened_at,omitempty"`
	Automerge bool         `json:"automerge,omitempty"`
	Override  bool         `json:"override,omitempty"`
	Packages  []DepPackage `json:"packages"`
	// Impact: il confronto tra l'immagine che gira e quella proposta (facoltativo).
	Impact *UpdateImpact `json:"impact,omitempty"`
}

// UpdateImpact è l'effetto di un aggiornamento sulle vulnerabilità, calcolato dalla pipeline.
type UpdateImpact struct {
	Closes     SevSplit  `json:"closes"`
	Adds       SevSplit  `json:"adds"`
	Remains    SevSplit  `json:"remains"`
	Target     string    `json:"target,omitempty"`
	AnalyzedAt time.Time `json:"analyzed_at,omitzero"`
}

const maxImpactCount = 1000000

// valid dice se i conteggi sono sensati (non negativi, non assurdi).
func (s SevSplit) valid() bool {
	for _, n := range []int{s.Critical, s.High, s.Other} {
		if n < 0 || n > maxImpactCount {
			return false
		}
	}
	return true
}

const maxDependencyUpdates = 300

var updateTypes = []string{"patch", "minor", "major", "digest", "pin", "lockfile", "other"}

// Stati di un aggiornamento: open (pull request aperta) o pending_approval (trovato dal robot,
// la proposta si apre quando qualcuno la chiede dal suo cruscotto).
const (
	UpdateOpen            = "open"
	UpdatePendingApproval = "pending_approval"
)

var updateStates = []string{UpdateOpen, UpdatePendingApproval}

// PushDependencyUpdates riceve gli aggiornamenti aperti di un servizio.
func (s *Service) PushDependencyUpdates(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DependencyUpdatesInput) (*Receipt, error) {
	return s.pushDependencyUpdates(ctx, tx, actor, in, false)
}

// pushDependencyUpdates: sameEngine limita la chiusura degli assenti agli aggiornamenti dello
// stesso motore (i connettori mandano un elenco per motore: updates_ingest.go); senza, come il
// CI, si chiudono tutti quelli del servizio che mancano dall'invio.
func (s *Service) pushDependencyUpdates(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DependencyUpdatesInput, sameEngine bool) (*Receipt, error) {
	if len(in.Updates) > maxDependencyUpdates {
		return nil, engine.InvalidParams("validation.devsecops.updates_too_many", "updates", map[string]any{"max": maxDependencyUpdates},
			"al massimo %d aggiornamenti per invio", maxDependencyUpdates)
	}
	type upd struct {
		ref, title, url, kind, state string
		impact                       []byte
		opened                       time.Time
		automerge, override          bool
		pkgs                         []DepPackage
	}
	at := in.At
	if at.IsZero() {
		at = s.now()
	}
	at = at.UTC().Truncate(time.Microsecond)
	var ups []upd
	seen := map[string]bool{}
	for i, u := range in.Updates {
		ref := clip(u.Ref, 300)
		if ref == "" {
			return nil, engine.InvalidParams("validation.devsecops.update_ref", "updates", map[string]any{"item": i + 1},
				"aggiornamento %d: serve il riferimento (il ramo o il numero della pull request)", i+1)
		}
		if seen[ref] {
			continue
		}
		seen[ref] = true
		kind := strings.ToLower(strings.TrimSpace(u.UpdateType))
		if !slices.Contains(updateTypes, kind) {
			kind = "other"
		}
		state := strings.ToLower(strings.TrimSpace(u.State))
		if state == "" {
			state = UpdateOpen
		}
		if !slices.Contains(updateStates, state) {
			return nil, engine.InvalidParams("validation.devsecops.update_state", "updates", map[string]any{"item": i + 1, "state": clip(u.State, 40)},
				"aggiornamento %d: lo stato %q non è valido (open o pending_approval)", i+1, clip(u.State, 40))
		}
		x := upd{ref: ref, title: clip(u.Title, 500), url: cleanURL(u.URL), kind: kind, state: state, opened: u.OpenedAt, automerge: u.Automerge, override: u.Override}
		if x.opened.IsZero() {
			x.opened = at
		}
		x.opened = x.opened.UTC().Truncate(time.Microsecond)
		if im := u.Impact; im != nil {
			if !im.Closes.valid() || !im.Adds.valid() || !im.Remains.valid() {
				return nil, engine.InvalidParams("validation.devsecops.update_impact", "updates", map[string]any{"item": i + 1, "max": maxImpactCount},
					"aggiornamento %d: i numeri dell'impatto devono stare tra 0 e %d", i+1, maxImpactCount)
			}
			c := *im
			c.Target = clip(c.Target, 300)
			if c.AnalyzedAt.IsZero() {
				c.AnalyzedAt = at
			}
			c.AnalyzedAt = c.AnalyzedAt.UTC().Truncate(time.Second)
			x.impact, _ = json.Marshal(c)
		}
		for _, p := range u.Packages {
			n := clip(p.Name, 300)
			if n == "" || len(x.pkgs) >= 100 {
				continue
			}
			dt := clip(p.DepType, 60)
			if slices.Contains(overrideDepTypes, dt) || strings.EqualFold(dt, "override") {
				x.override = true
			}
			x.pkgs = append(x.pkgs, DepPackage{Name: n, From: clip(p.From, 120), To: clip(p.To, 120), DepType: dt})
		}
		if x.pkgs == nil {
			x.pkgs = []DepPackage{}
		}
		ups = append(ups, x)
	}
	ref, err := s.ensureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	if err := lock(ctx, tx, "dso/updates/"+ref.ID); err != nil {
		return nil, err
	}
	engineName := clip(in.Engine, 120)
	if engineName == "" {
		engineName = "renovate"
	}
	refs := []string{}
	for _, u := range ups {
		raw, _ := json.Marshal(u.pkgs)
		if _, err := tx.Exec(ctx, `insert into dependency_updates (tenant_id, service_id, ref, engine, title, url, update_type, state, packages, override, automerge, opened_at, seen_at, impact)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $12, $7, $8, $9, $10, $11, $13)
			on conflict (tenant_id, service_id, ref) do update set engine = excluded.engine, title = excluded.title, url = excluded.url,
			  update_type = excluded.update_type, state = excluded.state, packages = excluded.packages, override = excluded.override, automerge = excluded.automerge,
			  opened_at = least(dependency_updates.opened_at, excluded.opened_at), seen_at = excluded.seen_at, impact = excluded.impact, closed_at = null`,
			ref.ID, u.ref, engineName, u.title, sqlval.NullableTrim(u.url), u.kind, raw, u.override, u.automerge, u.opened, at, u.state, u.impact); err != nil {
			return nil, err
		}
		refs = append(refs, u.ref)
	}
	if _, err := tx.Exec(ctx, `update dependency_updates set closed_at = $3 where service_id = $1 and closed_at is null and not (ref = any($2::text[]))
		and (not $4::bool or engine = $5)`,
		ref.ID, refs, at, sameEngine, engineName); err != nil {
		return nil, err
	}
	if in.Config != nil {
		if err := s.SaveRepoConfig(ctx, tx, ref.ID, in.Config.Path, in.Config.Content, "ci"); err != nil {
			return nil, err
		}
	}
	open, err := s.openUpdates(ctx, tx, []string{ref.ID})
	if err != nil {
		return nil, err
	}
	var risky, pending int
	for _, u := range open {
		if u.Risk != "ok" {
			risky++
		}
		if u.State == UpdatePendingApproval {
			pending++
		}
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.dependency_updates", "service", ref.ID, map[string]any{"service": ref.Name, "open": len(open),
		"pending_approval": pending, "risky": risky, "config": in.Config != nil}); err != nil {
		return nil, err
	}
	rc := &Receipt{Kind: "dependency_updates", ID: ref.ID, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Changed: true}
	rc.Summary = fmt.Sprintf("%d aggiornamenti in attesa per %s (%d da approvare), %d da guardare (toccano un pacchetto in correzione o introducono un override)", len(open), ref.Name, pending, risky)
	return rc, nil
}

// DependencyUpdates elenca gli aggiornamenti aperti di un'applicazione o di un servizio
// (vuoti entrambi: tutti). risky: solo quelli da guardare.
func (s *Service) DependencyUpdates(ctx context.Context, tx pgx.Tx, actor engine.Actor, application, service string, risky bool) ([]DependencyUpdate, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := tx.Query(ctx, `select sv.id::text from services sv left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id
		where sv.archived_at is null and ($1 = '' or sv.application_element_id::text = $1 or ae.id = element_ref_id($1) or lower(coalesce(ae.ref, '')) = lower($1))
		  and ($2 = '' or sv.id::text = $2 or lower(sv.name) = lower($2))
		  and exists (select 1 from dependency_updates u where u.tenant_id = sv.tenant_id and u.service_id = sv.id and u.closed_at is null)`,
		strings.TrimSpace(application), strings.TrimSpace(service))
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	all, err := s.openUpdates(ctx, tx, ids)
	if err != nil || !risky {
		return all, err
	}
	out := []DependencyUpdate{}
	for _, u := range all {
		if u.Risk != "ok" {
			out = append(out, u)
		}
	}
	return out, nil
}
