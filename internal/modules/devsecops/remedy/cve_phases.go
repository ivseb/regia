package remedy

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/vulns"
)

// phaseCols legge, per un finding f, gli istanti da cui si ricavano le fasi.
const phaseCols = `f.first_seen, f.stage, f.taken_at, f.closed_at,
	(select min(e.at) from vuln_events e where e.tenant_id = f.tenant_id and e.finding_id = f.id and e.actor_id is not null),
	(select min(e.at) from vuln_events e where e.tenant_id = f.tenant_id and e.finding_id = f.id and e.to_stage = 'resolved'),
	(select max(e.at) from vuln_events e where e.tenant_id = f.tenant_id and e.finding_id = f.id and e.kind = 'closed_auto'),
	coalesce((select sum(extract(epoch from (coalesce(x2.decided_at, $1::timestamptz) - x2.requested_at)))
	  from vuln_exception_findings xf join vuln_exceptions x2 on x2.tenant_id = xf.tenant_id and x2.id = xf.exception_id
	  where xf.tenant_id = f.tenant_id and xf.finding_id = f.id), 0)::float8
	+ coalesce((select sum(extract(epoch from (coalesce(fa.approval_decided_at, $1::timestamptz) - fa.approval_asked_at)))
	  from fix_attempt_findings ff join fix_attempts fa on fa.tenant_id = ff.tenant_id and fa.id = ff.attempt_id
	  where ff.tenant_id = f.tenant_id and ff.finding_id = f.id and fa.approval_asked_at is not null), 0)::float8,
	exists (select 1 from vuln_exception_findings xf join vuln_exceptions x2 on x2.tenant_id = xf.tenant_id and x2.id = xf.exception_id
	  where xf.tenant_id = f.tenant_id and xf.finding_id = f.id and x2.status = 'pending')
	or exists (select 1 from fix_attempt_findings ff join fix_attempts fa on fa.tenant_id = ff.tenant_id and fa.id = ff.attempt_id
	  where ff.tenant_id = f.tenant_id and ff.finding_id = f.id and fa.approval_asked_at is not null and fa.approval_decided_at is null
	    and fa.status not in ('failed','abandoned','withdrawn'))`

type phaseRaw struct {
	firstSeen                      time.Time
	stage                          string
	taken, closed, human, resolved *time.Time
	closedAuto                     *time.Time
	approvalSecs                   float64
	pending                        bool
}

func (p *phaseRaw) dest() []any {
	return []any{&p.firstSeen, &p.stage, &p.taken, &p.closed, &p.human, &p.resolved, &p.closedAuto, &p.approvalSecs, &p.pending}
}

func earliest(ts ...*time.Time) *time.Time {
	var out *time.Time
	for _, t := range ts {
		if t != nil && (out == nil || t.Before(*out)) {
			out = t
		}
	}
	return out
}

func hours(d time.Duration) float64 {
	if d < 0 {
		return 0
	}
	return float64(int64(d.Hours()*10+0.5)) / 10
}

// compute divide il tempo in fasi. Smistamento: dalla scoperta alla prima decisione di una
// persona (presa in carico, assegnazione, triage, eccezione). Correzione: da lì a «risolta»
// (o alla chiusura automatica), tolte le attese di approvazione. Rilascio: da «risolta» a quando
// sparisce dai report della produzione.
func (p phaseRaw) compute(now time.Time) vulns.Phases {
	var ph vulns.Phases
	end := p.endTime(now)
	decided := earliest(p.taken, p.human)
	if decided == nil && (p.stage == "not_affected" || p.stage == "false_positive") {
		decided = p.closed
	}
	if decided == nil && p.stage == "closed" {
		// Sparita da sola prima che qualcuno se ne occupasse: tutto smistamento.
		ph.Triage = hours(end.Sub(p.firstSeen))
		ph.Current = "done"
		return ph
	}
	if decided == nil {
		ph.Triage = hours(end.Sub(p.firstSeen))
		ph.Current = "triage"
		if p.pending {
			ph.Current = "approval"
		}
		return ph
	}
	ph.Triage = hours(decided.Sub(p.firstSeen))
	ph.Approval = hours(time.Duration(p.approvalSecs * float64(time.Second)))
	switch p.stage {
	case "not_affected", "false_positive":
		ph.Current = "done"
		return ph
	}
	fixEnd := end
	if p.resolved != nil {
		fixEnd = *p.resolved
	}
	ph.Fix = max(0, hours(fixEnd.Sub(*decided))-ph.Approval)
	if p.resolved != nil {
		relEnd := now
		if p.stage == "closed" {
			relEnd = end
		}
		ph.Release = hours(relEnd.Sub(*p.resolved))
	}
	ph.Current = p.currentPhase()
	return ph
}

// endTime è l'istante fino a cui contare il tempo: adesso, salvo per i finding già chiusi o
// esclusi, che si fermano alla chiusura (per quelli chiusi da soli, alla chiusura automatica).
func (p phaseRaw) endTime(now time.Time) time.Time {
	open := slices.Contains([]string{"open", "taken", "in_progress"}, p.stage)
	end := now
	if !open && p.stage != "exception" && p.stage != "resolved" && p.closed != nil {
		end = *p.closed
		if p.stage == "closed" && p.closedAuto != nil {
			end = *p.closedAuto
		}
	}
	return end
}

// currentPhase dice in che fase si trova un finding già preso in carico.
func (p phaseRaw) currentPhase() string {
	switch {
	case p.stage == "closed":
		return "done"
	case p.stage == "resolved":
		return "release"
	case p.stage == "exception":
		return "exception"
	case p.pending:
		return "approval"
	default:
		return "fix"
	}
}

// FindingPhases calcola le fasi di un finding.
func (s *Service) FindingPhases(ctx context.Context, tx pgx.Tx, id string) (vulns.Phases, error) {
	now := s.NowUTC()
	r, err := remedysql.New(tx).FindingPhaseInstants(ctx, remedysql.FindingPhaseInstantsParams{Now: now, ID: id})
	if err != nil {
		return vulns.Phases{}, err
	}
	p := phaseRaw{firstSeen: r.FirstSeen, stage: r.Stage, taken: r.TakenAt, closed: r.ClosedAt, human: r.HumanAt, resolved: r.ResolvedAt, closedAuto: r.ClosedAutoAt,
		approvalSecs: r.ApprovalSecs, pending: r.Pending}
	return p.compute(now), nil
}

func medianHours(v []float64) *float64 {
	if len(v) == 0 {
		return nil
	}
	sort.Float64s(v)
	m := v[len(v)/2]
	if len(v)%2 == 0 {
		m = (v[len(v)/2-1] + v[len(v)/2]) / 2
	}
	m = float64(int64(m*10+0.5)) / 10
	return &m
}

// PhaseStats calcola le mediane, in tutto e per team, sulle vulnerabilità risolte o chiuse
// negli ultimi PhaseDays giorni (con i filtri del cruscotto).
func (s *Service) PhaseStats(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl vulns.VulnFilter) (vulns.PhaseStats, []vulns.PhaseStats, error) {
	now := s.NowUTC()
	where, args := fl.Where(2, actor.MemberID, true, now, 0)
	// Testuale: i filtri del cruscotto sono composti a runtime da VulnFilter.where.
	rows, err := tx.Query(ctx, "select "+phaseCols+`, f.team_id::text, coalesce(t.name, ''), f.severity `+vulns.VulnFrom+` where `+where+`
		and f.stage in ('resolved','closed') and f.closed_at >= $1::timestamptz - interval '`+strconv.Itoa(vulns.PhaseDays)+` days'
		order by f.closed_at desc,f.id`, append([]any{now}, args...)...)
	if err != nil {
		return vulns.PhaseStats{}, nil, err
	}
	type acc struct {
		name                       string
		tri, fix, appr, rel        []float64
		count, critical, critical2 int
	}
	all := &acc{}
	byTeam := map[string]*acc{}
	var order []string
	add := func(a *acc, ph vulns.Phases, sev string, total float64) {
		a.count++
		a.tri = append(a.tri, ph.Triage)
		a.fix = append(a.fix, ph.Fix)
		if ph.Approval > 0 {
			a.appr = append(a.appr, ph.Approval)
		}
		if ph.Release > 0 {
			a.rel = append(a.rel, ph.Release)
		}
		if sev == "critical" {
			a.critical++
			if total <= 48 {
				a.critical2++
			}
		}
	}
	for rows.Next() {
		var p phaseRaw
		var team *string
		var name, sev string
		if err := rows.Scan(append(p.dest(), &team, &name, &sev)...); err != nil {
			rows.Close()
			return vulns.PhaseStats{}, nil, err
		}
		ph := p.compute(now)
		// Il confronto usa gli istanti reali. La somma delle fasi arrotondate
		// classificherebbe una chiusura a 48 ore e 1 minuto come puntuale.
		total := p.closed.Sub(p.firstSeen).Hours()
		add(all, ph, sev, total)
		key := ""
		if team != nil {
			key = *team
		}
		a, ok := byTeam[key]
		if !ok {
			a = &acc{name: name}
			byTeam[key] = a
			order = append(order, key)
		}
		add(a, ph, sev, total)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return vulns.PhaseStats{}, nil, err
	}
	stats := func(id string, a *acc) vulns.PhaseStats {
		return vulns.PhaseStats{ID: id, Name: a.name, Count: a.count, Triage: medianHours(a.tri), Fix: medianHours(a.fix), Approval: medianHours(a.appr),
			Release: medianHours(a.rel), Critical: a.critical, CriticalWithin48: a.critical2}
	}
	teams := []vulns.PhaseStats{}
	for _, k := range order {
		teams = append(teams, stats(k, byTeam[k]))
	}
	sort.SliceStable(teams, func(i, j int) bool { return teams[i].Count > teams[j].Count })
	return stats("", all), teams, nil
}
