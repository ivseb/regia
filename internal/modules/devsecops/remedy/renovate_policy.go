package remedy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/vulns"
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
	// GroupNonMajor: patch e minor in una pull request per gestore di pacchetti.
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
	for _, k := range metrics.FixCriticalities {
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
		if !slices.Contains(metrics.FixCriticalities, k) {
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
	for _, k := range metrics.FixCriticalities {
		c, ok := p.Classes[k]
		if !ok {
			return engine.InvalidCode("validation.devsecops.renovate_classes", "classes", "indica giorni e unione per ogni criticità")
		}
		if c.MinReleaseAgeDays < 0 || c.MinReleaseAgeDays > MaxReleaseAgeDays {
			return engine.InvalidParam("validation.devsecops.renovate_days", "classes", "max", MaxReleaseAgeDays,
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
	raw, err := remedysql.New(tx).RenovatePolicy(ctx)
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
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	p, def, err := loadRenovatePolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	return &RenovatePolicyView{Policy: p, Default: def, CanConfigure: vulns.CanSecure(actor), Criticalities: metrics.FixCriticalities, Schedules: RenovateSchedules,
		Automerge: RenovateAutomerge, MaxDays: MaxReleaseAgeDays, Example: string(RenderRenovate(p, "medium", nil))}, nil
}

// SaveRenovatePolicy salva la politica (chi fa sicurezza).
func (s *Service) SaveRenovatePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, in RenovatePolicy) (*RenovatePolicyView, error) {
	if !vulns.CanSecure(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	in.normalize()
	raw, _ := json.Marshal(in)
	if err := remedysql.New(tx).SaveRenovatePolicy(ctx, remedysql.SaveRenovatePolicyParams{Policy: raw, UpdatedBy: sqlval.OptionalString(actor.MemberID), At: s.NowUTC()}); err != nil {
		return nil, err
	}
	auto := map[string]string{}
	for k, c := range in.Classes {
		auto[k] = fmt.Sprintf("%d giorni, %s", c.MinReleaseAgeDays, c.Automerge)
	}
	if err := remedyAudit(ctx, tx, actor, "devsecops.renovate_policy", "renovate_policy", "", RenovatePolicyAudit{Classes: auto, Schedule: in.Schedule,
		BlockOverrides: in.BlockOverrides, LockFixes: in.LockFixes}); err != nil {
		return nil, err
	}
	return s.GetRenovatePolicy(ctx, tx, actor)
}
