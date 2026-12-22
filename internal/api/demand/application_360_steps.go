package demand

import (
	"context"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/platform/rbac"
)

// app360 raccoglie ciò che serve ai passi che compongono la vista 360 di un'applicazione; con l'applicazione riunita in un'altra
// le voci «da fare» sui suoi servizi non si aggiungono (stanno là).
type app360 struct {
	s      *Server
	ctx    context.Context
	tx     pgx.Tx
	actor  engine.Actor
	el     *engine.Element
	out    *a360Out
	joined bool
}

// add aggiunge una voce «da fare», tranne quelle sui servizi se l'applicazione è riunita in un'altra.
func (b *app360) add(a SummaryAction) {
	if b.joined && slices.Contains([]string{"no_owner", "no_service", "gate_fail", "gate_override", "pipeline_gap"}, a.Kind) {
		return
	}
	b.out.Actions = append(b.out.Actions, a)
}

// owners riempie i responsabili (titolari dei ruoli sull'elemento) e il team con il suo responsabile; senza nessuno dei due segna «no_owner».
func (b *app360) owners() {
	ctx, tx, el, out, s := b.ctx, b.tx, b.el, b.out, b.s
	if sh, err := engine.Stakeholders(ctx, tx, el.ID); err == nil {
		for _, x := range sh {
			out.Owners = append(out.Owners, a360Owner{Role: x.RoleName, Name: x.Name})
		}
	}
	if app, err := s.Architecture.Application(ctx, tx, el.ID); err == nil && app != nil {
		out.Team = app.Team
		if app.TeamID != nil {
			if lead, err := architecture.TeamLeadName(ctx, tx, *app.TeamID); err == nil {
				out.TeamLead = lead
			}
		}
	}
	if out.Team == nil && len(out.Owners) == 0 {
		b.add(SummaryAction{Kind: "no_owner", Tab: "details"})
	}
}

// dependencies riempie la mappa piccola delle dipendenze: un livello in ciascun verso.
func (b *app360) dependencies() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	deps := &a360Deps{Dependencies: []a360Node{}, Dependents: []a360Node{}}
	for _, dir := range []string{"dependencies", "dependents"} {
		res, err := s.Architecture.Impact(ctx, tx, actor, el.ID, dir, 1)
		if ok, e := soft(err); e != nil {
			return e
		} else if !ok {
			continue
		}
		for _, it := range res.Items {
			if it.Level != 1 || it.Type != architecture.AppType {
				continue
			}
			n := a360Node{Key: it.Key, Code: it.Code, Name: it.Name, Criticality: it.Criticality, Via: it.Via}
			if dir == "dependencies" {
				deps.Dependencies = append(deps.Dependencies, n)
			} else {
				deps.Dependents = append(deps.Dependents, n)
			}
		}
	}
	out.Deps, out.HasArchitecture = deps, true
	return nil
}

// openImpacts conta le richieste e gli impatti aperti sull'applicazione che chi guarda può leggere e ne tiene i primi cinque.
func (b *app360) openImpacts() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	imps, err := architecture.OpenImpactsOfApplication(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	for _, ir := range imps {
		if ok, err := s.Engine.CanRead(ctx, tx, actor, ir.ID); err != nil {
			return err
		} else if !ok {
			continue
		}
		out.RequestsOpen++
		if len(out.Requests) < 5 {
			out.Requests = append(out.Requests, ir.Impact)
		}
	}
	return nil
}

// devsecops riempie, nell'ordine, vulnerabilità, rilasci, cancello e pipeline dell'applicazione.
func (b *app360) devsecops() error {
	b.out.HasDevsecops = true
	for _, step := range []func() error{b.vulns, b.releases, b.gate, b.pipeline} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// vulns riempie i numeri delle vulnerabilità e, per chi le può leggere, le prime cinque; segnala scadute e, secondo l'origine del software, critiche o sfruttate nel mondo.
func (b *app360) vulns() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	kpi, err := s.DevSecOps.ApplicationKPIs(ctx, tx, actor, el.ID)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		v := &a360Vulns{Open: kpi.Open, Overdue: kpi.Overdue, Soon: kpi.Soon, CriticalOpen: kpi.CriticalOpen,
			CriticalProd: kpi.CriticalProd, KEVOpen: kpi.KEVOpen, Exceptions: kpi.Exceptions, Items: []a360Vuln{}}
		// I numeri restano a tutti; l'elenco con CVE e pacchetto è di chi legge le vulnerabilità.
		list := &devsecops.VulnList{}
		if actor.Has(rbac.VulnRead) || actor.Has(rbac.TenantAdmin) {
			if list, err = s.DevSecOps.ListVulns(ctx, tx, actor, devsecops.VulnFilter{Application: el.ID, Stage: "open", Limit: 5}); err != nil {
				return err
			}
		}
		for _, it := range list.Items {
			v.Items = append(v.Items, a360Vuln{ID: it.ID, CVE: it.CVE, Severity: it.Severity, Package: it.Package, DueAt: it.DueAt, DaysLeft: it.DaysLeft, Overdue: it.Overdue})
		}
		out.Vulns = v
		if v.Overdue > 0 {
			b.add(SummaryAction{Kind: "vuln_overdue", Count: v.Overdue, Tab: "production"})
		}
		// Il software di terze parti non si corregge da noi: il numero delle critiche è rumore
		// (la scheda dell'applicazione dice cosa fare); conta solo ciò che è usato in attacchi nel mondo.
		origin, err := architecture.ApplicationOrigin(ctx, tx, el.ID)
		if err != nil {
			return err
		}
		switch {
		case origin == "third_party":
			if v.KEVOpen > 0 {
				b.add(SummaryAction{Kind: "vuln_kev", Count: v.KEVOpen, Tab: "production"})
			}
		case v.CriticalOpen > 0:
			b.add(SummaryAction{Kind: "vuln_critical", Count: v.CriticalOpen, Tab: "production"})
		}
	}
	return nil
}

// releases riempie il numero di servizi e gli ultimi quattro rilasci; senza servizi segna «no_service».
func (b *app360) releases() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	panel, err := s.DevSecOps.Panel(ctx, tx, actor, el.ID)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		rl := &a360Releases{Services: panel.KPIs.Services, OnPipeline: panel.KPIs.OnPipeline, Stale: panel.KPIs.Stale.Now, Unscanned: panel.KPIs.Unscanned, Latest: []a360Release{}}
		for _, g := range panel.Changes {
			for _, x := range g.Releases {
				a := a360Release{Service: x.Service, Environment: x.Environment, Production: x.Production, Version: x.Version, At: x.At, Status: x.ChecksStatus}
				if x.Change != nil {
					a.Request = x.Change.RequestKey
				}
				rl.Latest = append(rl.Latest, a)
			}
		}
		slices.SortFunc(rl.Latest, func(a, b a360Release) int { return b.At.Compare(a.At) })
		if len(rl.Latest) > 4 {
			rl.Latest = rl.Latest[:4]
		}
		out.Releases = rl
		if rl.Services == 0 {
			b.add(SummaryAction{Kind: "no_service", Tab: "production"})
		}
	}
	return nil
}

// gate riempie lo stato del cancello per ambiente, con i blocchi e le deroghe in attesa.
func (b *app360) gate() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	gp, err := s.DevSecOps.GatePanel(ctx, tx, actor, el.ID)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		g := &a360Gate{Configured: gp.Configured, Cells: []a360GateCell{}}
		for _, c := range gp.Cells {
			cell := a360GateCell{Environment: c.Environment, Production: c.Production}
			if c.Outcome != nil {
				cell.Result, cell.Mode, cell.Version = c.Outcome.Result, c.Outcome.Mode, c.Outcome.Version
				for _, rs := range c.Outcome.Reasons {
					if rs.Status == "fail" {
						cell.Reasons++
					}
				}
			}
			if c.Installed && cell.Result == "fail" {
				// La versione gira già: non è «bloccata adesso», e non c'è niente da sbloccare.
				cell.Result, cell.Reasons = "installed", 0
			}
			if cell.Result == "fail" {
				g.Failing++
			}
			g.Cells = append(g.Cells, cell)
		}
		for _, o := range gp.Overrides {
			if o.Status == "pending" {
				g.Overrides++
			}
		}
		out.Gate = g
		if g.Failing > 0 {
			b.add(SummaryAction{Kind: "gate_fail", Count: g.Failing, Tab: "gate"})
		}
		if g.Overrides > 0 {
			b.add(SummaryAction{Kind: "gate_override", Count: g.Overrides, Tab: "gate"})
		}
	}
	return nil
}

// pipeline riempie lo stato della pipeline dell'applicazione e segna le lacune se la pipeline è configurata.
func (b *app360) pipeline() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	pv, err := s.DevSecOps.PipelineOf(ctx, tx, actor, el.ID)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok && len(pv.Applications) > 0 {
		a := pv.Applications[0].Application
		pl := &a360Pipeline{Configured: pv.Configured, Status: a.Status, Class: a.Class, Missing: []string{}, Services: len(a.Services)}
		for _, c := range a.Required {
			if c.Status == "missing" || c.Status == "weaker" {
				pl.Missing = append(pl.Missing, c.Name)
			}
		}
		out.Pipeline = pl
		if pl.Configured && (a.Status == devsecops.StOff || a.Status == devsecops.StPartial) {
			b.add(SummaryAction{Kind: "pipeline_gap", Count: len(pl.Missing), Detail: strings.Join(pl.Missing, ", "), Tab: "production"})
		}
	}
	return nil
}

// compliance riempie i controlli e le normative del perimetro: copertura, lacune e i sei controlli più scoperti.
func (b *app360) compliance() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	sc, err := s.GRC.ScopeCompliance(ctx, tx, actor, "application", el.Key)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		c := &a360Compliance{Applicable: sc.Counts.Applicable, Covered: sc.Counts.Covered, Percent: sc.Counts.Percent,
			Gaps: sc.Counts.NoControl + sc.Counts.NoEvidence + sc.Counts.Partial, Frameworks: []a360Framework{}, Controls: []a360Control{}}
		seen := map[string]int{}
		for _, f := range sc.Frameworks {
			c.Frameworks = append(c.Frameworks, a360Framework{Key: f.Key, Name: f.Name, Worst: f.Worst, Percent: f.Percent, Gaps: f.NoControl + f.NoEvidence + f.Partial})
			for _, it := range f.Items {
				for _, ct := range it.Controls {
					valid := false
					for _, ev := range ct.Evidence {
						if ev.Status == "valid" || ev.Status == "expiring" {
							valid = true
						}
					}
					if i, dup := seen[ct.Key]; dup {
						c.Controls[i].Valid = c.Controls[i].Valid || valid
						continue
					}
					seen[ct.Key] = len(c.Controls)
					c.Controls = append(c.Controls, a360Control{Key: ct.Key, Title: ct.Title, Effectiveness: ct.Effectiveness, Valid: valid})
				}
			}
		}
		for _, ct := range c.Controls {
			if !ct.Valid {
				c.Invalid++
			}
		}
		slices.SortStableFunc(c.Controls, func(a, b a360Control) int {
			if a.Valid != b.Valid {
				if !a.Valid {
					return -1
				}
				return 1
			}
			return 0
		})
		if len(c.Controls) > 6 {
			c.Controls = c.Controls[:6]
		}
		out.Compliance = c
		if c.Invalid > 0 {
			b.add(SummaryAction{Kind: "controls_invalid", Count: c.Invalid, Tab: "details"})
		}
		if c.Gaps > 0 && c.Invalid == 0 {
			b.add(SummaryAction{Kind: "compliance_gap", Count: c.Gaps, Tab: "details"})
		}
	}
	return nil
}

// openRisks riempie i rischi aperti legati all'applicazione (i primi cinque, prima quelli oltre soglia) e segna «risk_over» se ce n'è uno.
func (b *app360) openRisks() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	reg, err := s.Risk.Risks(ctx, tx, actor, risk.RiskFilter{Target: el.Key, Linked: true})
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		for _, it := range reg.Items {
			if !isOpenCat(it.PhaseCategory) {
				continue
			}
			out.RisksOpen++
			x := sumRisk{Key: it.Key, Title: it.Title, Phase: it.Phase, Via: el.Key}
			if x.NoAccess, err = s.briefOnly(ctx, tx, actor, risk.RiskType, it.ID); err != nil {
				return err
			}
			sc := it.Residual
			if sc == nil {
				sc = it.Inherent
			}
			if sc != nil {
				x.Band, x.Tone, x.Over = sc.BandName, sc.Tone, sc.Over
			}
			out.Risks = append(out.Risks, x)
		}
		slices.SortStableFunc(out.Risks, func(a, b sumRisk) int {
			if a.Over != b.Over {
				if a.Over {
					return -1
				}
				return 1
			}
			return 0
		})
		if len(out.Risks) > 5 {
			out.Risks = out.Risks[:5]
		}
		for _, x := range out.Risks {
			if x.Over {
				b.add(SummaryAction{Kind: "risk_over", Detail: x.Key + " " + x.Title})
				break
			}
		}
	}
	return nil
}

// openIncidents conta gli incidenti aperti dell'applicazione che chi guarda può leggere almeno in breve e ne tiene i primi quattro.
func (b *app360) openIncidents() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	incs, err := risk.IncidentsOnApplication(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	for _, ir := range incs {
		if !isOpenCat(ir.Incident.StateCategory) {
			continue
		}
		// Gli incidenti dell'applicazione si vedono in breve anche senza leggere gli incidenti.
		if ok, err := s.Engine.CanRead(ctx, tx, actor.Brief(), ir.ID); err != nil {
			return err
		} else if !ok {
			continue
		}
		out.IncidentsOpen++
		if len(out.Incidents) < 4 {
			if ir.Incident.NoAccess, err = s.briefOnly(ctx, tx, actor, risk.IncidentType, ir.ID); err != nil {
				return err
			}
			out.Incidents = append(out.Incidents, ir.Incident)
		}
	}
	if out.IncidentsOpen > 0 {
		b.add(SummaryAction{Kind: "incident_open", Count: out.IncidentsOpen, Detail: out.Incidents[0].Key + " " + out.Incidents[0].Title})
	}
	return nil
}

// documents riempie i primi cinque documenti collegati all'applicazione.
func (b *app360) documents() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	docs, err := s.Knowledge.Documents(ctx, tx, actor, el.ID)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		for _, d := range docs {
			if len(out.Documents) < 5 {
				out.Documents = append(out.Documents, a360Doc{Key: d.Key, Title: d.Title, Space: d.SpaceName, Controlled: d.Controlled})
			}
		}
	}
	return nil
}
