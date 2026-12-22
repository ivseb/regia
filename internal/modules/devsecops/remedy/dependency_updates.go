package remedy

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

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
	State     string                `json:"state,omitempty"`
	OpenedAt  time.Time             `json:"opened_at,omitempty"`
	Automerge bool                  `json:"automerge,omitempty"`
	Override  bool                  `json:"override,omitempty"`
	Packages  []devboard.DepPackage `json:"packages"`
	// Impact: il confronto tra l'immagine che gira e quella proposta (facoltativo).
	Impact *devboard.UpdateImpact `json:"impact,omitempty"`
}

const maxDependencyUpdates = 300

var updateTypes = []string{"patch", "minor", "major", "digest", "pin", "lockfile", "other"}

var updateStates = []string{UpdateOpen, UpdatePendingApproval}

// PushDependencyUpdates riceve gli aggiornamenti aperti di un servizio.
func (s *Service) PushDependencyUpdates(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DependencyUpdatesInput) (*vulns.Receipt, error) {
	return s.pushDependencyUpdates(ctx, tx, actor, in, false)
}

// pushDependencyUpdates: sameEngine limita la chiusura degli assenti agli aggiornamenti dello
// stesso motore (i connettori mandano un elenco per motore: updates_ingest.go); senza, come il
// CI, si chiudono tutti quelli del servizio che mancano dall'invio.
func (s *Service) pushDependencyUpdates(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DependencyUpdatesInput, sameEngine bool) (*vulns.Receipt, error) {
	if len(in.Updates) > maxDependencyUpdates {
		return nil, engine.InvalidParam("validation.devsecops.updates_too_many", "updates", "max", maxDependencyUpdates,
			"al massimo %d aggiornamenti per invio", maxDependencyUpdates)
	}
	at := in.At
	if at.IsZero() {
		at = s.NowUTC()
	}
	at = at.UTC().Truncate(time.Microsecond)
	ups, err := parseDependencyUpdates(in.Updates, at)
	if err != nil {
		return nil, err
	}
	ref, err := s.EnsureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/updates/"+ref.ID); err != nil {
		return nil, err
	}
	engineName := core.Clip(in.Engine, 120)
	if engineName == "" {
		engineName = "renovate"
	}
	if err := storeDependencyUpdates(ctx, tx, ref.ID, ups, engineName, at, sameEngine); err != nil {
		return nil, err
	}
	if in.Config != nil {
		if err := s.SaveRepoConfig(ctx, tx, ref.ID, in.Config.Path, in.Config.Content, "ci"); err != nil {
			return nil, err
		}
	}
	open, err := s.OpenUpdates(ctx, tx, []string{ref.ID})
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
	if err := remedyAudit(ctx, tx, actor, "devsecops.dependency_updates", "service", ref.ID, DependencyUpdatesAudit{Service: ref.Name, Open: len(open),
		PendingApproval: pending, Risky: risky, Config: in.Config != nil}); err != nil {
		return nil, err
	}
	rc := &vulns.Receipt{Kind: "dependency_updates", ID: ref.ID, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Changed: true}
	rc.Summary = fmt.Sprintf("%d aggiornamenti in attesa per %s (%d da approvare), %d da guardare (toccano un pacchetto in correzione o introducono un override)", len(open), ref.Name, pending, risky)
	return rc, nil
}

// pendingUpdate è un aggiornamento ricevuto, già ripulito e pronto da salvare.
type pendingUpdate struct {
	ref, title, url, kind, state string
	impact                       []byte
	opened                       time.Time
	automerge, override          bool
	pkgs                         []devboard.DepPackage
}

// parseDependencyUpdates ripulisce l'elenco ricevuto; i riferimenti ripetuti contano una volta.
func parseDependencyUpdates(updates []DependencyUpdateInput, at time.Time) ([]pendingUpdate, error) {
	var ups []pendingUpdate
	seen := map[string]bool{}
	for i, u := range updates {
		ref := core.Clip(u.Ref, 300)
		if ref == "" {
			return nil, engine.InvalidParam("validation.devsecops.update_ref", "updates", "item", i+1,
				"aggiornamento %d: serve il riferimento (il ramo o il numero della pull request)", i+1)
		}
		if seen[ref] {
			continue
		}
		seen[ref] = true
		x, err := buildPendingUpdate(i, u, ref, at)
		if err != nil {
			return nil, err
		}
		ups = append(ups, x)
	}
	return ups, nil
}

func buildPendingUpdate(i int, u DependencyUpdateInput, ref string, at time.Time) (pendingUpdate, error) {
	kind := strings.ToLower(strings.TrimSpace(u.UpdateType))
	if !slices.Contains(updateTypes, kind) {
		kind = "other"
	}
	state := strings.ToLower(strings.TrimSpace(u.State))
	if state == "" {
		state = UpdateOpen
	}
	if !slices.Contains(updateStates, state) {
		return pendingUpdate{}, engine.InvalidParamPair("validation.devsecops.update_state", "updates", "item", i+1, "state", core.Clip(u.State, 40),
			"aggiornamento %d: lo stato %q non è valido (open o pending_approval)", i+1, core.Clip(u.State, 40))
	}
	x := pendingUpdate{ref: ref, title: core.Clip(u.Title, 500), url: vulns.CleanURL(u.URL), kind: kind, state: state, opened: u.OpenedAt, automerge: u.Automerge, override: u.Override}
	if x.opened.IsZero() {
		x.opened = at
	}
	x.opened = x.opened.UTC().Truncate(time.Microsecond)
	if im := u.Impact; im != nil {
		if !im.Closes.Valid() || !im.Adds.Valid() || !im.Remains.Valid() {
			return pendingUpdate{}, engine.InvalidParamPair("validation.devsecops.update_impact", "updates", "item", i+1, "max", devboard.MaxImpactCount,
				"aggiornamento %d: i numeri dell'impatto devono stare tra 0 e %d", i+1, devboard.MaxImpactCount)
		}
		c := *im
		c.Target = core.Clip(c.Target, 300)
		if c.AnalyzedAt.IsZero() {
			c.AnalyzedAt = at
		}
		c.AnalyzedAt = c.AnalyzedAt.UTC().Truncate(time.Second)
		x.impact, _ = json.Marshal(c)
	}
	collectUpdatePackages(&x, u.Packages)
	return x, nil
}

// collectUpdatePackages tiene al più 100 pacchetti con nome; un pacchetto di tipo override
// segna l'intero aggiornamento come override.
func collectUpdatePackages(x *pendingUpdate, packages []devboard.DepPackage) {
	for _, p := range packages {
		n := core.Clip(p.Name, 300)
		if n == "" || len(x.pkgs) >= 100 {
			continue
		}
		dt := core.Clip(p.DepType, 60)
		if slices.Contains(overrideDepTypes, dt) || strings.EqualFold(dt, "override") {
			x.override = true
		}
		x.pkgs = append(x.pkgs, devboard.DepPackage{Name: n, From: core.Clip(p.From, 120), To: core.Clip(p.To, 120), DepType: dt})
	}
	if x.pkgs == nil {
		x.pkgs = []devboard.DepPackage{}
	}
}

func storeDependencyUpdates(ctx context.Context, tx pgx.Tx, serviceID string, ups []pendingUpdate, engineName string, at time.Time, sameEngine bool) error {
	refs := []string{}
	for _, u := range ups {
		raw, _ := json.Marshal(u.pkgs)
		if err := remedysql.New(tx).UpsertDependencyUpdate(ctx, remedysql.UpsertDependencyUpdateParams{ServiceID: serviceID, Ref: u.ref, Engine: engineName, Title: u.title,
			Url: sqlval.OptionalString(u.url), UpdateType: u.kind, State: u.state, Packages: raw, Override: u.override, Automerge: u.automerge, OpenedAt: u.opened, SeenAt: at,
			Impact: u.impact}); err != nil {
			return err
		}
		refs = append(refs, u.ref)
	}
	return remedysql.New(tx).CloseMissingUpdates(ctx, remedysql.CloseMissingUpdatesParams{ServiceID: serviceID, Refs: refs, At: &at, SameEngine: sameEngine, Engine: engineName})
}

// DependencyUpdates elenca gli aggiornamenti aperti di un'applicazione o di un servizio
// (vuoti entrambi: tutti). risky: solo quelli da guardare.
func (s *Service) DependencyUpdates(ctx context.Context, tx pgx.Tx, actor engine.Actor, application, service string, risky bool) ([]devboard.DependencyUpdate, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	ids, err := remedysql.New(tx).ServicesWithOpenUpdates(ctx, remedysql.ServicesWithOpenUpdatesParams{Application: strings.TrimSpace(application), Service: strings.TrimSpace(service)})
	if err != nil {
		return nil, err
	}
	all, err := s.OpenUpdates(ctx, tx, ids)
	if err != nil || !risky {
		return all, err
	}
	out := []devboard.DependencyUpdate{}
	for _, u := range all {
		if u.Risk != "ok" {
			out = append(out, u)
		}
	}
	return out, nil
}
