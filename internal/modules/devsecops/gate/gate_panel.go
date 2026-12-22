package gate

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/i18n"
)

// ---------------------------------------------------------------------------
// Pannello dell'applicazione e della richiesta

// GateCell è lo stato di un'applicazione in un ambiente: per la versione che si sta per rilasciare (o che gira),
// adesso. Outcome manca quando non si sa che cosa valutare (NeedsInput): il pannello chiede versione e change.
type GateCell struct {
	NoPolicy    bool         `json:"no_policy,omitempty"`
	Application GateRef      `json:"application"`
	Environment string       `json:"environment"`
	Production  bool         `json:"production"`
	Outcome     *GateOutcome `json:"outcome"`
	// Version e Change: quello che si è valutato; Source dice da dove lo si è saputo (CellPlanned, CellDeployed…).
	Version    string `json:"version,omitempty"`
	Change     string `json:"change,omitempty"`
	Source     string `json:"source"`
	PlannedFor string `json:"planned_for,omitempty"`
	NeedsInput bool   `json:"needs_input,omitempty"`
	// Installed: la versione gira già nell'ambiente (fonte «deployed»): non si valuta «adesso», vale la decisione
	// registrata quando è stata installata (Recorded; assente se la pipeline non ha chiesto il gate).
	Installed bool          `json:"installed,omitempty"`
	Recorded  *GateRecorded `json:"recorded,omitempty"`
	// L'override per questo esito, come per le decisioni: CanOverride a chi può chiederlo; OverrideBy a chi non può,
	// con i nomi di chi può; OverridePending se ce n'è già uno in attesa.
	CanOverride      bool      `json:"can_override,omitempty"`
	OverrideBy       *[]string `json:"override_by,omitempty"`
	OverrideMaxHours int       `json:"override_max_hours,omitempty"`
	// OverrideApprovers: chi approva l'override, per nome. Solo con CanOverride.
	OverrideApprovers []string `json:"override_approvers,omitempty"`
	OverridePending   bool     `json:"override_pending,omitempty"`
}

// GatePanel è la scheda «Gate di rilascio» dell'applicazione, della richiesta e del change.
type GatePanel struct {
	Page         *GatePage         `json:"page,omitempty"`
	OverridePage *core.HistoryPage `json:"override_page,omitempty"`
	Partial      bool              `json:"partial,omitempty"`
	Subject      GateSubject       `json:"subject"`
	Cells        []GateCell        `json:"cells"`
	Decisions    []DecisionView    `json:"decisions"`
	Overrides    []OverrideView    `json:"overrides"`
	Configured   bool              `json:"configured"`
	CanConfigure bool              `json:"can_configure"`
}

// GateSubject è l'elemento di cui si mostra il pannello.
type GateSubject struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

// GatePanel calcola lo stato attuale del gate per ogni ambiente con regole. Per un'applicazione si valuta il
// prossimo rilascio pianificato, altrimenti la versione in esercizio con il suo change (cellSeed); per una richiesta
// le applicazioni sono quelle dei suoi impatti; per un change le versioni collegate, ciascuna nel suo ambiente.
func (s *Service) GatePanel(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*GatePanel, error) {
	return s.GatePanelPage(ctx, tx, actor, ref, nil, nil)
}

func (s *Service) GatePanelPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, page *GatePage, overrides *core.HistoryPage) (*GatePanel, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	p := &GatePanel{Subject: GateSubject{ID: el.ID, Key: el.Key, Title: el.Title, Type: el.TypeKey}, Cells: []GateCell{}, Decisions: []DecisionView{},
		Overrides: []OverrideView{}, CanConfigure: core.CanConfigure(actor)}
	var appIDs []string
	p.Page, p.OverridePage = page, overrides
	f := DecisionFilter{Limit: 15, Page: page}
	changeID, changeNumber := "", ""
	switch el.TypeKey {
	case "application":
		appIDs = []string{el.ID}
		f.Application = el.ID
	case "business_request":
		if appIDs, err = gatesql.New(tx).RequestImpactApplications(ctx, el.ID); err != nil {
			return nil, err
		}
		f.Request = el.ID
		if len(appIDs) > 6 {
			p.Partial = true
			appIDs = appIDs[:6]
		}
	case "change":
		change, err := gatesql.New(tx).ChangeOfElement(ctx, el.ID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return p, nil
			}
			return nil, err
		}
		changeID, changeNumber = change.ID, change.Number
		f.Change = changeNumber
	default:
		return nil, engine.InvalidCode("validation.devsecops.gate_ref_scope", "ref", "il gate vale per applicazioni, richieste e change")
	}
	policies, err := LoadPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	p.Configured = len(policies) > 0
	// Ambienti da mostrare: quelli con regole proprie, e (se c'è "*") gli altri esistenti.
	envs, err := environmentViews(ctx, gatesql.New(tx))
	if err != nil {
		return nil, err
	}
	show := []vulns.EnvView{}
	for _, e := range envs {
		if policyFor(policies, e.Name) != nil {
			show = append(show, e)
		}
	}
	for _, pol := range policies {
		if pol.Environment != GateWildcard && !slices.ContainsFunc(show, func(e vulns.EnvView) bool { return e.Name == pol.Environment }) {
			show = append(show, vulns.EnvView{Name: pol.Environment})
		}
	}
	if len(show) > 8 && el.TypeKey != "change" {
		p.Partial = true
		show = show[:8]
	}
	envProd := map[string]bool{}
	for _, e := range envs {
		envProd[strings.ToLower(e.Name)] = e.Production
	}
	envNames := []string{}
	for _, e := range show {
		envNames = append(envNames, strings.ToLower(e.Name))
	}
	// Che cosa valutare, per applicazione e ambiente (o per versione collegata, sul change).
	seeds := []cellSeed{}
	switch el.TypeKey {
	case "change":
		if seeds, p.Partial, err = changeSeeds(ctx, tx, changeID, changeNumber, envNames, 12); err != nil {
			return nil, err
		}
	case "business_request":
		for _, appID := range appIDs {
			for _, e := range show {
				version, err := gatesql.New(tx).LastDecisionVersion(ctx, gatesql.LastDecisionVersionParams{AppID: appID, Env: e.Name})
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return nil, err
				}
				seeds = append(seeds, cellSeed{appID: appID, env: e.Name, version: version, request: el.Key, source: CellLastDecision})
			}
		}
	default:
		for _, appID := range appIDs {
			for _, e := range show {
				seed, err := appSeed(ctx, tx, appID, e.Name)
				if err != nil {
					return nil, err
				}
				seeds = append(seeds, seed)
			}
		}
	}
	for _, sd := range seeds {
		cell := GateCell{Environment: sd.env, Production: envProd[strings.ToLower(sd.env)], Version: sd.version, Change: sd.change, Source: sd.source, PlannedFor: sd.plannedFor}
		cell.NoPolicy = el.TypeKey == "change" && (sd.env == "" || policyFor(policies, sd.env) == nil)
		if sd.source == CellNone || cell.NoPolicy {
			// Nessuna versione e nessun change noti: la risposta sarebbe «bloccato» per colpa di un dato che manca.
			if cell.Application, err = s.elementRefByID(ctx, tx, sd.appID); err != nil {
				return nil, err
			}
			cell.NeedsInput = sd.source == CellNone
			if sd.source == CellDeployed {
				cell.Installed = true
				if cell.Recorded, err = s.recordedReleaseDecision(ctx, tx, sd.appID, sd.env, ReleaseGateItem{Version: cell.Version, Change: changeNumber}); err != nil {
					return nil, err
				}
			}
			p.Cells = append(p.Cells, cell)
			continue
		}
		out, err := s.Evaluate(ctx, tx, actor, sd.input(), nil)
		if err != nil {
			var ve *engine.ValidationError
			if errors.As(err, &ve) || errors.Is(err, engine.ErrNotFound) {
				p.Partial = true
				continue
			}
			return nil, err
		}
		cell.Application, cell.Outcome = out.Application, out.In(i18n.Lang(ctx))
		if cell.Version == "" {
			cell.Version = out.Version
		}
		if sd.source == CellDeployed {
			cell.Installed = true
			if cell.Recorded, err = s.recordedReleaseDecision(ctx, tx, out.Application.ID, sd.env, ReleaseGateItem{Version: cell.Version, Change: changeNumber}); err != nil {
				return nil, err
			}
		}
		ab, err := s.abilityOf(ctx, tx, actor, policies, sd.appID, out)
		if err != nil {
			return nil, err
		}
		cell.CanOverride, cell.OverrideBy, cell.OverrideMaxHours, cell.OverridePending = ab.can, ab.by, ab.maxHours, ab.pending
		if ab.can {
			if cell.OverrideApprovers, err = overrideApprovers(ctx, tx); err != nil {
				return nil, err
			}
		}
		p.Cells = append(p.Cells, cell)
	}
	if p.Decisions, err = s.Decisions(ctx, tx, actor, f); err != nil {
		return nil, err
	}
	where, arg := "o.application_element_id::text = $1", el.ID
	switch el.TypeKey {
	case "business_request":
		where = "o.request_element_id::text = $1"
	case "change":
		where, arg = "o.decision_id in (select id from gate_decisions where change_number = $1)", changeNumber
	}
	where += ` and exists(select 1 from elements a where a.id=o.application_element_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id)))
 and (o.request_element_id is null or exists(select 1 from elements r where r.id=o.request_element_id and r.deleted_at is null and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id))))`
	if err = overrides.Count(ctx, tx, "from gate_overrides o where "+where, arg); err != nil {
		return nil, err
	}
	if p.Overrides, err = s.loadOverrides(ctx, tx, overrides, where, arg); err != nil {
		return nil, err
	}
	return p, nil
}

// appsByEnvironment: le applicazioni con almeno un'installazione non dismessa, per nome dell'ambiente.
func appsByEnvironment(ctx context.Context, tx pgx.Tx) (map[string][]string, error) {
	rows, err := gatesql.New(tx).ApplicationsByEnvironment(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, r := range rows {
		env := strings.ToLower(r.Name)
		out[env] = append(out[env], r.ApplicationID)
	}
	return out, nil
}
