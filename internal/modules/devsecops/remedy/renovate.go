package remedy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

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
	r, err := remedysql.New(tx).ResolveService(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &serviceInfo{ID: r.ID, Name: r.Name, Repository: r.Repository, Provider: r.Provider, AppID: r.ApplicationElementID, AppKey: r.ApplicationRef,
		App: r.ApplicationTitle, Criticality: r.Criticality}, nil
}

func (si *serviceInfo) crit() string {
	if si.Criticality != nil && slices.Contains(metrics.FixCriticalities, *si.Criticality) {
		return *si.Criticality
	}
	return "medium"
}

// serviceLocks: i pacchetti delle correzioni in corso del servizio (come FixLocks).
func serviceLocks(ctx context.Context, tx pgx.Tx, serviceIDs []string) ([]devboard.FixLock, error) {
	rows, err := remedysql.New(tx).ServiceFixLocks(ctx, serviceIDs)
	if err != nil {
		return nil, err
	}
	out := make([]devboard.FixLock, 0, len(rows))
	for _, r := range rows {
		out = append(out, devboard.FixLock{Package: r.Package, Service: r.Service, Fix: r.Fix, Status: r.Status, URL: r.Url})
	}
	return out, nil
}

// RepoConfig è il renovate.json letto dal repository.
type RepoConfig struct {
	Path    string    `json:"path"`
	Content string    `json:"content"`
	Source  string    `json:"source"` // ci | connector
	ReadAt  time.Time `json:"read_at"`
}

// OpenUpdates legge gli aggiornamenti aperti dei servizi e li confronta con i blocchi.
func (s *Service) OpenUpdates(ctx context.Context, tx pgx.Tx, serviceIDs []string) ([]devboard.DependencyUpdate, error) {
	locks, err := serviceLocks(ctx, tx, serviceIDs)
	if err != nil {
		return nil, err
	}
	rows, err := remedysql.New(tx).OpenDependencyUpdates(ctx, serviceIDs)
	if err != nil {
		return nil, err
	}
	now := s.NowUTC()
	out := make([]devboard.DependencyUpdate, 0, len(rows))
	for _, r := range rows {
		x := devboard.DependencyUpdate{ID: r.ID, ServiceID: r.ServiceID, Service: r.Service, ApplicationKey: r.ApplicationRef, Application: r.ApplicationTitle, Ref: r.Ref,
			Engine: r.Engine, Title: r.Title, URL: r.Url, UpdateType: r.UpdateType, State: r.State, Override: r.Override, Automerge: r.Automerge,
			OpenedAt: r.OpenedAt, SeenAt: r.SeenAt}
		raw, impactRaw := r.Packages, r.Impact
		x.Packages = []devboard.DepPackage{}
		_ = json.Unmarshal(raw, &x.Packages)
		x.Impact = nil
		if len(impactRaw) > 0 {
			var im devboard.UpdateImpact
			if json.Unmarshal(impactRaw, &im) == nil {
				x.Impact = &im
			}
		}
		x.Days = max(0, int(now.Sub(x.OpenedAt).Hours()/24))
		x.Locked = []devboard.FixLock{}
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
	}
	return out, nil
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
	ServiceID   string             `json:"service_id"`
	Service     string             `json:"service"`
	Repository  *string            `json:"repository"`
	Provider    *string            `json:"provider"`
	AppID       *string            `json:"application_id"`
	AppKey      *string            `json:"application_key"`
	App         *string            `json:"application"`
	Criticality string             `json:"criticality"`
	Class       RenovateClass      `json:"class"`
	Path        string             `json:"path"`
	Config      json.RawMessage    `json:"config"`
	Content     string             `json:"content"`
	Locks       []devboard.FixLock `json:"locks"`
	// Current: il file del repository, l'ultimo letto (nil: non noto o assente).
	Current *RepoConfig `json:"current"`
	// MissingReadAt: l'ultima lettura ha trovato il repository senza file di Renovate (nil: il
	// file c'è o il repository non è mai stato letto).
	MissingReadAt *time.Time `json:"missing_read_at"`
	// Dependabot: dal repository sono arrivate pull request di Dependabot (aperte o chiuse).
	Dependabot bool                        `json:"dependabot"`
	Comparison RenovateComparison          `json:"comparison"`
	Updates    []devboard.DependencyUpdate `json:"updates"`
	Proposals  []RenovateProposal          `json:"proposals"`
	// PullRequestRepo: il repository su cui un connettore può aprire la pull request (nil: si copia il file).
	PullRequestRepo *string `json:"pull_request_repository"`
	// PullRequestVia: il connettore che apre la pull request (github o gitea; vuoto: nessuno).
	PullRequestVia string `json:"pull_request_via"`
	// CanPropose: l'utente può proporre la configurazione (sicurezza o referente del team owner).
	CanPropose bool `json:"can_propose"`
}

// RenovateForService calcola la configurazione di un servizio (id, nome o repository).
func (s *Service) RenovateForService(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*RenovateServiceView, error) {
	if !actor.Has(core.PermRead) && !actor.Has(core.PermWrite) {
		return nil, engine.ErrForbidden
	}
	si, err := resolveService(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if err := core.ServiceReadable(ctx, tx, si.ID); err != nil {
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
	v := &RenovateServiceView{ServiceID: si.ID, Service: si.Name, Repository: si.Repository, Provider: si.Provider, AppID: si.AppID, AppKey: si.AppKey,
		App: si.App, Criticality: si.crit(), Class: pol.Classes[si.crit()], Path: RenovatePath,
		Locks: locks, Updates: []devboard.DependencyUpdate{}, Proposals: []RenovateProposal{}}
	q := remedysql.New(tx)
	if err := v.loadCurrent(ctx, q, si.ID); err != nil {
		return nil, err
	}
	var cur *string
	if v.Current != nil {
		cur = &v.Current.Content
	}
	content := renderRepositoryRenovate(pol, si.crit(), names, cur)
	v.Config = json.RawMessage(bytes.TrimSpace(content))
	v.Content = string(content)
	v.Comparison = CompareRenovate(content, cur, pol, names)
	if v.MissingReadAt != nil {
		v.Comparison.Status = "missing"
	}
	if v.Dependabot, err = q.HasEngineUpdates(ctx, remedysql.HasEngineUpdatesParams{ServiceID: si.ID, Engine: contract.EngineDependabot}); err != nil {
		return nil, err
	}
	if v.Updates, err = s.OpenUpdates(ctx, tx, []string{si.ID}); err != nil {
		return nil, err
	}
	if err := v.loadProposals(ctx, q, si.ID); err != nil {
		return nil, err
	}
	if err := v.loadPullRequestConnector(ctx, q, si); err != nil {
		return nil, err
	}
	if v.CanPropose, err = mayActOnApp(ctx, tx, actor, si.AppID); err != nil {
		return nil, err
	}
	return v, nil
}

// loadCurrent legge il file di Renovate del repository, l'ultimo letto.
func (v *RenovateServiceView) loadCurrent(ctx context.Context, q *remedysql.Queries, serviceID string) error {
	cfg, err := q.RepoConfigOfService(ctx, serviceID)
	rc := RepoConfig{Path: cfg.Path, Content: cfg.Content, Source: cfg.Source, ReadAt: cfg.ReadAt}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return err
	case cfg.Found:
		v.Current = &rc
		v.Path = rc.Path
	default:
		v.MissingReadAt = &rc.ReadAt
	}
	return nil
}

// loadProposals legge le pull request di configurazione già proposte.
func (v *RenovateServiceView) loadProposals(ctx context.Context, q *remedysql.Queries, serviceID string) error {
	props, err := q.RenovateProposals(ctx, serviceID)
	if err != nil {
		return err
	}
	for _, p := range props {
		pr := RenovateProposal{Repository: p.Repository, Path: p.Path, Branch: p.Branch, URL: p.PrUrl, By: p.CreatedByName, At: p.CreatedAt, ClosedAt: p.ClosedAt}
		if p.PrNumber != nil {
			n := int(*p.PrNumber)
			pr.Number = &n
		}
		v.Proposals = append(v.Proposals, pr)
	}
	return nil
}

// loadPullRequestConnector cerca il connettore che può aprire la pull request: un repository GitHub o Gitea attivo con lo
// stesso nome; prima quello del provider del servizio, poi GitHub.
func (v *RenovateServiceView) loadPullRequestConnector(ctx context.Context, q *remedysql.Queries, si *serviceInfo) error {
	if si.Repository == nil || *si.Repository == "" {
		return nil
	}
	provider := ""
	if si.Provider != nil {
		provider = *si.Provider
	}
	conn, err := q.PullRequestConnector(ctx, remedysql.PullRequestConnectorParams{Repository: *si.Repository, Provider: provider})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return err
	default:
		v.PullRequestRepo, v.PullRequestVia = &conn.FullName, conn.Kind
	}
	return nil
}

// mayActOnApp: chi fa sicurezza ovunque; il referente del team owner sulle sue applicazioni.
func mayActOnApp(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID *string) (bool, error) {
	if vulns.CanSecure(actor) {
		return true, nil
	}
	if !vulns.CanAct(actor) || appID == nil {
		return false, nil
	}
	led, err := vulns.LedApps(ctx, tx, actor)
	return slices.Contains(led, *appID), err
}

// SaveRepoConfig registra il renovate.json letto dal repository (dal connettore).
func (s *Service) SaveRepoConfig(ctx context.Context, tx pgx.Tx, serviceID, path, content, source string) error {
	if len(content) > 200000 {
		return engine.InvalidCode("validation.devsecops.renovate_config_too_big", "config", "il file di configurazione è troppo grande")
	}
	path = core.Clip(path, 300)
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
	return remedysql.New(tx).UpsertRepoConfig(ctx, remedysql.UpsertRepoConfigParams{ServiceID: serviceID, Path: path, Content: content, Source: source, ReadAt: s.NowUTC(), Found: found})
}

// RecordRenovateProposal registra la pull request aperta dal connettore.
func (s *Service) RecordRenovateProposal(ctx context.Context, tx pgx.Tx, actor engine.Actor, serviceID, repository, path, branch string, number int, url string) error {
	pr, err := sqlval.Int32(number)
	if err != nil {
		return err
	}
	if err := remedysql.New(tx).InsertRenovateProposal(ctx, remedysql.InsertRenovateProposalParams{ServiceID: serviceID, Repository: repository, Path: path, Branch: branch,
		PrNumber: &pr, PrUrl: core.IngestOptional(url), CreatedBy: sqlval.OptionalString(actor.MemberID), CreatedAt: s.NowUTC()}); err != nil {
		return err
	}
	return remedyAudit(ctx, tx, actor, "devsecops.renovate_pr", "service", serviceID, RenovatePRAudit{Repository: repository, Path: path,
		PullRequest: number, URL: url})
}

// Stati di un aggiornamento: open (pull request aperta) o pending_approval (trovato dal robot,
// la proposta si apre quando qualcuno la chiede dal suo cruscotto).
const (
	UpdateOpen            = "open"
	UpdatePendingApproval = "pending_approval"
)

// RenovatePolicyAudit è il dettaglio scritto nel registro al salvataggio della politica di
// Renovate: classi di aggiornamento, calendario e blocchi.
type RenovatePolicyAudit struct {
	Classes        map[string]string `json:"classes"`
	Schedule       string            `json:"schedule"`
	BlockOverrides bool              `json:"block_overrides"`
	LockFixes      bool              `json:"lock_fixes"`
}

// RenovatePRAudit è il dettaglio scritto nel registro all'apertura della pull request di
// configurazione di Renovate su un repository.
type RenovatePRAudit struct {
	Repository  string `json:"repository"`
	Path        string `json:"path"`
	PullRequest int    `json:"pull_request"`
	URL         string `json:"url"`
}

// DependencyUpdatesAudit è il dettaglio scritto nel registro alla ricezione degli aggiornamenti di
// dipendenze di un servizio: aperti, da approvare e rischiosi.
type DependencyUpdatesAudit struct {
	Service         string `json:"service"`
	Open            int    `json:"open"`
	PendingApproval int    `json:"pending_approval"`
	Risky           int    `json:"risky"`
	Config          bool   `json:"config"`
}
