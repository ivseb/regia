package gate

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/modules/requirements"
)

// cveDescr scrive «1 CVE critica o alta» o «N CVE critiche o alte» (secondo la gravità della
// regola: critical, high o medium), con il suffisso della correzione.
func cveDescr(n int, severity string, fixable bool) string {
	one := n == 1
	sev := map[bool]string{true: "critica o alta", false: "critiche o alte"}[one]
	switch severity {
	case "critical":
		sev = map[bool]string{true: "critica", false: "critiche"}[one]
	case "medium":
		sev = map[bool]string{true: "critica, alta o media", false: "critiche, alte o medie"}[one]
	}
	out := fmt.Sprintf("%d CVE %s", n, sev)
	if fixable {
		out += " con correzione disponibile"
	}
	return out
}

// ---------------------------------------------------------------------------
// Le regole

func (s *Service) ruleRequirements(ctx context.Context, tx pgx.Tx, sys engine.Actor, g *GateCtx, r GateRule) ([]GateReason, error) {
	if s.Req == nil {
		return []GateReason{g.Reason(r, "pass", "Il modulo dei requisiti non è attivo.", "")}, nil
	}
	reqKey := ""
	if g.req != nil {
		reqKey = g.req.Key
	}
	res, err := s.Req.GateCheck(ctx, tx, sys, g.AppID, reqKey)
	if err != nil {
		var ve *engine.ValidationError
		if errors.As(err, &ve) && ve.Field == "request" {
			if out, err := s.unappliedReason(ctx, tx, g, r); out != nil || err != nil {
				return out, err
			}
			return []GateReason{g.Reason(r, "pass", "L'applicazione non ha impatti in "+reqKey+": nessun requisito da verificare.", "")}, nil
		}
		return nil, err
	}
	if res.Allowed {
		msg := "Tutti i requisiti applicabili sono verificati o coperti da una deroga valida."
		if len(res.Impacts) == 0 {
			if out, err := s.unappliedReason(ctx, tx, g, r); out != nil || err != nil {
				return out, err
			}
			msg = "Nessun impatto in corso per l'applicazione: nessun requisito da verificare."
		}
		return []GateReason{g.Reason(r, "pass", msg, "")}, nil
	}
	// Nome e codice insieme: «Portale clienti B2B · DEM-3, impatto
	// «Frontend area riservata» · DEM-8: …», non solo «DEM-3 (DEM-8)».
	open := []requirements.GateImpact{}
	for _, im := range res.Impacts {
		if !im.Summary.Ready {
			open = append(open, im)
		}
	}
	out := []GateReason{}
	for i, im := range open {
		if i == 4 && len(open) > 5 {
			// Le schede dei requisiti stanno sugli impatti e sulla richiesta, non sull'applicazione.
			out = append(out, g.Reason(r, "fail", otherImpacts(len(open)-4), s.requirementsLink(ctx, tx, open[i].Request, open[i].Impact, open[i].Summary.Missing)))
			break
		}
		text := fmt.Sprintf("%s · %s, impatto «%s» · %s: %s", im.RequestTtl, im.Request, im.ImpactTtl, im.Impact, requirements.MissingMessage(im.Summary.Missing))
		out = append(out, g.Reason(r, "fail", core.Clip(text, 300)+ellipsis(text, 300), s.requirementsLink(ctx, tx, im.Request, im.Impact, im.Summary.Missing)))
	}
	if len(out) == 0 { // per sicurezza: i motivi del modulo dei requisiti così come sono
		for _, text := range res.Reasons {
			out = append(out, g.Reason(r, "fail", core.Clip(text, 260)+ellipsis(text, 260), ""))
		}
	}
	return out, nil
}

// unappliedReason: senza impatti il gate non ha celle da guardare, ma la richiesta può avere
// requisiti che non sono collegati a nulla. Non si passa a vuoto: il motivo li conta e segue il
// livello della regola (avvisa o blocca). Nil se non ce ne sono.
func (s *Service) unappliedReason(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	if g.req == nil {
		return nil, nil
	}
	n, err := s.Req.UnappliedCount(ctx, tx, g.req.ID)
	if err != nil || n == 0 {
		return nil, err
	}
	msg := fmt.Sprintf("%s: %d requisiti senza applicazione, cioè non collegati a nessun impatto: il gate non li può verificare.", g.req.Key, n)
	if n == 1 {
		msg = fmt.Sprintf("%s: 1 requisito senza applicazione, cioè non collegato a nessun impatto: il gate non lo può verificare.", g.req.Key)
	}
	return []GateReason{g.Reason(r, "fail", msg, s.elementLinkOf("business_request", g.req.Key, "requirements"))}, nil
}

func otherImpacts(n int) string {
	if n == 1 {
		return "… e un altro impatto con requisiti da completare."
	}
	return fmt.Sprintf("… e altri %d impatti con requisiti da completare.", n)
}

func (s *Service) ruleVulnerabilities(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p vulnParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	what := "critica o alta"
	switch p.Severity {
	case "critical":
		what = "critica"
	case "medium":
		what = "critica, alta o media"
	}
	if p.OnlyFixable {
		what += " con correzione disponibile"
	}
	link := s.elementLinkOf("application", g.app.Key, "production")
	if early := vulnPrerequisites(g, r, p, link); early != nil {
		return early, nil
	}
	versions, err := vulnVersions(ctx, tx, g)
	if err != nil {
		return nil, err
	}
	// Le versioni senza nome non hanno report: cveCounts non le trova e il servizio risulta senza scansione.
	counts, err := vulns.CveCounts(ctx, tx, g.svcIDs, versions, g.now.Add(time.Minute), false, vulns.NotDecided)
	if err != nil {
		return nil, err
	}
	issues, err := g.reportIssues(ctx, tx, p, versions)
	if err != nil {
		return nil, err
	}
	// Correzioni di queste versioni gialle o rosse senza firma (o respinte): la versione aspetta.
	pending, err := pendingFixesFor(ctx, tx, g.svcIDs, versions)
	if err != nil {
		return nil, err
	}
	run := &vulnRuleRun{g: g, r: r, p: p, link: link, what: what, versions: versions, counts: counts, issues: issues, pending: pending}
	out := []GateReason{}
	for i, id := range g.svcIDs {
		out = append(out, run.serviceReasons(i, id)...)
	}
	if len(out) == 0 {
		out = append(out, g.Reason(r, "pass", "Nessuna scansione da valutare.", link))
	}
	return collapse(g, r, out), nil
}

// vulnPrerequisites boccia (o assolve) la regola prima di leggere i report: prove
// non verificabili, impronta mancante, nessun servizio sulla pipeline. nil se si prosegue.
func vulnPrerequisites(g *GateCtx, r GateRule, p vulnParams, link string) []GateReason {
	if (p.RequireDigest || p.MaxAgeDays > 0 || len(p.Sources) > 0) && (g.in.Version == "" || len(g.svcIDs) != 1) {
		return []GateReason{g.Reason(r, "fail", "Per verificare le prove indica un singolo servizio e la versione da installare.", link)}
	}
	if p.RequireDigest && g.in.Digest == "" {
		return []GateReason{g.Reason(r, "fail", "Manca l’impronta SHA-256 dell’artefatto da installare.", link)}
	}
	if len(g.svcIDs) == 0 {
		if p.RequireReport {
			return []GateReason{g.Reason(r, "fail", "Nessun servizio dell'applicazione è sulla pipeline: non c'è una scansione delle vulnerabilità.", link)}
		}
		return []GateReason{g.Reason(r, "pass", "Nessun servizio sulla pipeline: nessuna vulnerabilità nota.", link)}
	}
	return nil
}

// vulnVersions sceglie la versione di ogni servizio: quella indicata, o l'ultima con un report.
func vulnVersions(ctx context.Context, tx pgx.Tx, g *GateCtx) ([]string, error) {
	versions := make([]string, len(g.svcIDs))
	if g.in.Version != "" && len(g.svcIDs) == 1 {
		versions[0] = g.in.Version
		return versions, nil
	}
	rows, err := gatesql.New(tx).LatestReportVersions(ctx, g.svcIDs)
	if err != nil {
		return nil, err
	}
	latest := map[string]string{}
	for _, r := range rows {
		latest[r.ServiceID] = r.Version
	}
	for i, id := range g.svcIDs {
		versions[i] = latest[id]
	}
	return versions, nil
}

// vulnRuleRun tiene i dati già letti per valutare le vulnerabilità di ogni servizio.
type vulnRuleRun struct {
	g        *GateCtx
	r        GateRule
	p        vulnParams
	link     string
	what     string
	versions []string
	counts   map[string]*vulns.CVECounts
	issues   map[string][]string
	pending  map[string][]string
}

// serviceReasons dà i motivi di un servizio (zero, uno o due).
func (v *vulnRuleRun) serviceReasons(i int, id string) []GateReason {
	g, r, p, link := v.g, v.r, v.p, v.link
	out := []GateReason{}
	name := g.svcName[id] + " " + v.versions[i]
	if len(v.issues[id]) > 0 {
		return append(out, g.Reason(r, "fail", name+" · "+strings.Join(v.issues[id], ", "), link))
	}
	if p := v.pending[id]; len(p) > 0 {
		out = append(out, g.Reason(r, "fail", fmt.Sprintf("%s: la correzione %s.", strings.TrimSpace(name), strings.Join(p, ", ")), link))
	}
	c := v.counts[id]
	if c == nil {
		if p.RequireReport {
			msg := "Nessun report delle vulnerabilità per " + strings.TrimSpace(name) + "."
			if v.versions[i] == "" {
				msg = "Nessun report delle vulnerabilità per " + g.svcName[id] + "."
			}
			out = append(out, g.Reason(r, "fail", msg, link))
		}
		return out
	}
	n := vulnCountOver(p, c)
	if n > p.Max {
		msg := fmt.Sprintf("%s: %s", name, cveDescr(n, p.Severity, p.OnlyFixable))
		if p.Max > 0 {
			msg += fmt.Sprintf(" (se ne tollerano %d)", p.Max)
		}
		return append(out, g.Reason(r, "fail", msg+".", link))
	}
	return append(out, g.Reason(r, "pass", fmt.Sprintf("%s: nessuna CVE %s oltre la soglia.", name, v.what), link))
}

// vulnCountOver somma le CVE che contano per la gravità scelta.
func vulnCountOver(p vulnParams, c *vulns.CVECounts) int {
	n := c.Critical
	if p.Severity != "critical" {
		n += c.High
	}
	if p.Severity == "medium" {
		n += c.Medium
	}
	if p.OnlyFixable {
		n = c.FixableCritical
		if p.Severity != "critical" {
			n += c.FixableHigh
		}
		if p.Severity == "medium" {
			n += c.FixableMedium
		}
	}
	return n
}

// collapse riunisce i motivi positivi di più servizi in uno, per non riempire l'elenco.
func collapse(g *GateCtx, r GateRule, rs []GateReason) []GateReason {
	passes, out := []GateReason{}, []GateReason{}
	for _, x := range rs {
		if x.Status == "pass" {
			passes = append(passes, x)
		} else {
			out = append(out, x)
		}
	}
	switch {
	case len(passes) == 0:
	case len(out) == 0 && len(passes) > 1:
		out = append(out, g.Reason(r, "pass", fmt.Sprintf("%d servizi senza CVE oltre la soglia.", len(passes)), passes[0].URL))
	default:
		out = append(out, passes...)
	}
	return out
}
