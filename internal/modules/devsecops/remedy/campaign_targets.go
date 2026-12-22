package remedy

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/vulns"
)

// I finding della campagna, dal più grave. Contano quelli ancora aperti o esclusi, e quelli chiusi da un
// mese prima dell'apertura in poi (chi ha già corretto conta).
type campaignFinding struct {
	id, service, stage, severity, pkg string
	first                             time.Time
	due                               *time.Time
}

func loadCampaignFindings(ctx context.Context, tx pgx.Tx, cve, pkg string, since time.Time) ([]campaignFinding, error) {
	rows, err := remedysql.New(tx).CampaignFindings(ctx, remedysql.CampaignFindingsParams{Cve: cve, Package: pkg, Since: since})
	if err != nil {
		return nil, err
	}
	out := make([]campaignFinding, 0, len(rows))
	for _, r := range rows {
		out = append(out, campaignFinding{id: r.ID, service: r.ServiceID, stage: r.Stage, severity: r.Severity, pkg: r.Package, first: r.FirstSeen, due: r.DueAt})
	}
	return out, nil
}

var fixStatusRank = map[string]int{"proposed": 1, "ready": 2, "merged": 3, "released": 4}

// computeTargets calcola i bersagli e il riepilogo di una campagna.
func (s *Service) computeTargets(ctx context.Context, tx pgx.Tx, actor engine.Actor, c *CampaignItem, recipe *Recipe) ([]CampaignTarget, *UpstreamView, error) {
	now := s.NowUTC()
	finds, err := loadCampaignFindings(ctx, tx, c.CVE, c.Package, c.CreatedAt)
	if err != nil {
		return nil, nil, err
	}
	bySvc, svcIDs, findIDs := groupCampaignFindings(c, finds)
	svcs, err := loadCampaignServices(ctx, tx, svcIDs)
	if err != nil {
		return nil, nil, err
	}
	fixRows, err := loadCampaignFixes(ctx, tx, svcIDs, findIDs, c.CVE)
	if err != nil {
		return nil, nil, err
	}
	fixes := latestFixPerService(fixRows, recipe)
	up, uses, err := loadCampaignUpstream(ctx, tx, c, svcIDs, fixes)
	if err != nil {
		return nil, nil, err
	}
	led, err := vulns.LedApps(ctx, tx, actor)
	if err != nil {
		return nil, nil, err
	}
	targets := []CampaignTarget{}
	for _, id := range svcIDs {
		fs := bySvc[id]
		isUp := c.UpstreamID != nil && *c.UpstreamID == id
		if len(fs) == 0 && !isUp {
			continue
		}
		sv := svcs[id]
		t := CampaignTarget{ServiceID: id, Service: sv.name, AppID: sv.appID, AppKey: sv.appKey, App: sv.app, AppOrigin: sv.origin, Team: sv.team, Findings: len(fs),
			Upstream: isUp, UsesUpstream: uses[id]}
		t.CanAct = vulns.CanSecure(actor) || (vulns.CanAct(actor) && sv.appID != nil && slices.Contains(led, *sv.appID))
		counts := tallyTargetFindings(&t, fs)
		t.Open = counts.active
		if f, ok := fixes[id]; ok {
			x := f.TargetFix
			t.Fix = &x
		}
		t.Phase = targetPhase(&t, counts, len(fs), isUp, up)
		t.State = t.Phase
		switch t.Phase {
		case TargetTodo, TargetInProgress, TargetReady, TargetUpstream:
			if now.After(c.DueAt) || (t.DueAt != nil && now.After(*t.DueAt)) {
				t.State = TargetLate
			}
		}
		targets = append(targets, t)
	}
	sortCampaignTargets(targets)
	return targets, up, nil
}

// groupCampaignFindings raggruppa i finding per servizio e fissa la gravità della campagna
// alla più alta trovata; il servizio a monte entra nell'elenco anche senza finding.
func groupCampaignFindings(c *CampaignItem, finds []campaignFinding) (map[string][]campaignFinding, []string, []string) {
	bySvc := map[string][]campaignFinding{}
	var svcIDs, findIDs []string
	c.Severity = ""
	for _, f := range finds {
		if _, ok := bySvc[f.service]; !ok {
			svcIDs = append(svcIDs, f.service)
		}
		bySvc[f.service] = append(bySvc[f.service], f)
		findIDs = append(findIDs, f.id)
		if vulns.SevRank[f.severity] > vulns.SevRank[c.Severity] {
			c.Severity = f.severity
		}
	}
	if c.UpstreamID != nil && !slices.Contains(svcIDs, *c.UpstreamID) {
		svcIDs = append(svcIDs, *c.UpstreamID)
	}
	if svcIDs == nil {
		svcIDs = []string{}
	}
	if findIDs == nil {
		findIDs = []string{}
	}
	return bySvc, svcIDs, findIDs
}

// latestFixPerService tiene per ogni servizio la correzione più avanti, con la strategia più
// invasiva tra quelle proposte e il segno di «peggiore» rispetto alla ricetta.
func latestFixPerService(fixRows []campaignFixRow, recipe *Recipe) map[string]campaignFixRow {
	fixes := map[string]campaignFixRow{}
	for _, x := range fixRows {
		for _, st := range x.strategies {
			if strategyRank(st) > strategyRank(x.Strategy) {
				x.Strategy = st
			}
		}
		if recipe != nil && x.Strategy != "" && strategyRank(x.Strategy) > strategyRank(recipe.Strategy) {
			x.Worse = true
		}
		// Conta la più avanti; a pari stato la più recente.
		if prev, ok := fixes[x.service]; !ok || fixStatusRank[x.Status] >= fixStatusRank[prev.Status] {
			fixes[x.service] = x
		}
	}
	return fixes
}

type targetFindingCounts struct {
	active, closed, notAffected, exception int
}

// tallyTargetFindings conta i finding del servizio per stadio e fissa su t il finding da mostrare
// e la scadenza più vicina.
func tallyTargetFindings(t *CampaignTarget, fs []campaignFinding) targetFindingCounts {
	var n targetFindingCounts
	for _, f := range fs {
		switch f.stage {
		case "open", "taken", "in_progress", "resolved":
			n.active++
			if t.FindingID == "" {
				t.FindingID = f.id
			}
			if f.due != nil && (t.DueAt == nil || f.due.Before(*t.DueAt)) {
				d := *f.due
				t.DueAt = &d
				t.FindingID = f.id
			}
		case "closed":
			n.closed++
		case "exception":
			n.exception++
		default: // not_affected, false_positive
			n.notAffected++
		}
	}
	return n
}

func targetPhase(t *CampaignTarget, n targetFindingCounts, findings int, isUp bool, up *UpstreamView) string {
	switch {
	case n.active == 0 && n.closed > 0:
		return TargetReleased
	case n.active == 0 && n.exception > 0 && n.notAffected == 0:
		return TargetException
	case n.active == 0 && findings > 0:
		return TargetNotAffected
	case t.Fix != nil && t.Fix.Status != "proposed":
		return TargetReady
	case t.Fix != nil:
		return TargetInProgress
	case up != nil && t.UsesUpstream && !up.Released:
		return TargetUpstream
	case isUp && findings == 0 && up != nil && up.Released:
		return TargetReleased
	default:
		return TargetTodo
	}
}

func sortCampaignTargets(targets []CampaignTarget) {
	sort.SliceStable(targets, func(i, j int) bool {
		a, b := slices.Index(CampaignStates, targets[i].State), slices.Index(CampaignStates, targets[j].State)
		if a != b {
			return a < b
		}
		return strings.ToLower(targets[i].Service) < strings.ToLower(targets[j].Service)
	})
}

func summarizeTargets(targets []CampaignTarget) CampaignSummary {
	sm := CampaignSummary{Counts: map[string]int{}}
	for _, st := range CampaignStates {
		sm.Counts[st] = 0
	}
	for _, t := range targets {
		sm.Total++
		sm.Counts[t.State]++
		switch t.State {
		case TargetReleased, TargetNotAffected, TargetException:
			sm.Done++
		case TargetLate:
			sm.Late++
		}
		if t.Fix != nil && t.Fix.Worse && t.Phase != TargetReleased {
			sm.Worse++
		}
	}
	if sm.Total > 0 {
		sm.Percent = sm.Done * 100 / sm.Total
		sm.Complete = sm.Done == sm.Total
	}
	return sm
}
