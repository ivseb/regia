package discovery

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	devsecopshttp "regia/internal/api/devsecops"
	guidedhttp "regia/internal/api/guided"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/rbac"
)

// Only link to routes constructed by Regia. Neither retrieved text nor model
// output may supply a URL or select a tool.
type relatedItem struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Kind   string `json:"kind"`
}

func (c *discoveryContext) related(kind, key, title, detail string) {
	item := relatedItem{key, shortEvidence(title, 150), shortEvidence(detail, 450), kind}
	c.Company.Related = append(c.Company.Related, item)
	c.add(item.Kind+" · "+item.Key+" · "+item.Title, item.Detail)
}

func shortEvidence(text string, maxLen int) string {
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) > maxLen {
		return string(r[:maxLen]) + "…"
	}
	return string(r)
}

// Explicit type allowlist. An element becoming searchable should not
// automatically make it eligible for processing by a model.
var discoveryAreas = map[string]string{
	"business_request": "demand", "project": "projects", "work_package": "projects", "milestone": "projects",
	"requirement": "projects", "change_request": "projects", "program": "projects",
	"task": "work", "story": "work", "epic": "work", "bug": "work",
	"risk": "grc", "incident": "grc", "control": "grc", "ict_provider": "grc",
	"test_case": "testing", "bia": "continuity", "resilience_test": "continuity", "change": "devsecops",
}

var discoveryCVE = regexp.MustCompile(`(?i)\bCVE-[0-9]{4}-[0-9]{4,12}\b`)

var discoveryExplicitKey = regexp.MustCompile(`\b[A-Z][A-Z0-9_]{0,19}-[1-9][0-9]{0,12}\b`)

// Nell'anteprima automatica "in collaudo" indica un ambiente. La parola
// rimane disponibile per i gate e per la ricerca esplicita nel catalogo.
var environmentPhrase = regexp.MustCompile(`(?i)\b(?:in|su|nell['’]ambiente|ambiente|ambiente di|in the|to|on)\s+(?:collaudo|produzione|preproduzione|pre-produzione|sviluppo|test|staging|production|preproduction|sandbox|prod|preprod|uat|dev)\b`)

func applicationQuery(text string) string {
	return environmentPhrase.ReplaceAllString(guidedhttp.GuideExclusions.ReplaceAllString(text, " "), " ")
}

// Un richiamo al processo nel corpo di un testo non ne dimostra da solo
// la pertinenza. Un titolo esplicito o un secondo indizio restano sufficienti.
var processWord = regexp.MustCompile(`^(?:rilasci[oi]|collaudo|produzione|release|releases|production|staging|deployment|deployments|approvazione|approvazioni|approval|approvals)$`)

// A single incidental word in the body of a long document is a poor
// reason to send it to a model. Prefer title matches, short identifiers
// or multiple different cues in the excerpt the user can actually review.
func relevantExcerpt(title, body string, topics []string) bool {
	tokens := func(text string) map[string]bool {
		result := map[string]bool{}
		for _, w := range guidedhttp.GuideTerms.FindAllString(strings.ToLower(text), -1) {
			result[w] = true
			if len(w) >= 6 {
				result[strings.TrimRight(w, "aeio")] = true
			}
		}
		return result
	}
	heading, excerpt := tokens(title), tokens(body)
	matches := 0
	first := ""
	for _, topic := range topics {
		stem := topic
		if len(stem) >= 6 {
			stem = strings.TrimRight(stem, "aeio")
		}
		if heading[topic] || heading[stem] {
			return true
		}
		if (excerpt[topic] || excerpt[stem]) && stem != first {
			matches++
			first = stem
			if matches >= 2 || len(topics) == 1 || !processWord.MatchString(topic) && (len(topic) <= 4 || len(topics) <= 2 || topic == topics[0]) {
				return true
			}
		}
	}
	return false
}

func (s *Server) relatedWork(tx pgx.Tx, e *discoveryEnv, c *discoveryContext, materials []string, changes bool) error {
	// Use the ordinary engine, including confidential parents, space and type visibility.
	// Never pass free text as the query language.
	terms := discoveryExplicitKey.FindAllString(strings.Join(materials, " "), 3)
	for _, topic := range c.Company.Topics[:min(6, len(c.Company.Topics))] {
		terms = append(terms, `"`+topic+`"`)
	}
	seen := map[string]bool{}
	counts := map[string]int{}
	for _, term := range terms {
		page, err := s.Engine.Search(e.ctx, tx, e.actor, term, 15, "")
		if err != nil {
			return err
		}
		for _, el := range page.Items {
			area, ok := discoveryAreas[el.TypeKey]
			if el.TypeKey == "control" && !e.admin && !e.p.Can(rbac.GRCRead) {
				continue
			}
			if !ok || e.off[area] || el.Key == "" || seen[el.Key] || counts[area] >= 3 || el.TypeKey == "change" && !changes || !engine.CanReadType(e.actor, el.TypeKey) {
				continue
			}
			excerpt := shortEvidence(el.BodyText, 450)
			if !strings.EqualFold(term, el.Key) && !relevantExcerpt(el.Title, excerpt, c.Company.Topics) {
				continue
			}
			seen[el.Key] = true
			counts[area]++
			c.related("element", el.Key, el.Title, el.TypeName+" · "+el.State+" · "+excerpt)
			if len(seen) >= 12 {
				c.Company.PartialWork = true
				return nil
			}
		}
	}
	return nil
}

// relatedVisions porta nella bozza l'obiettivo e l'ultima Vision confermata di altri Discovery sugli stessi
// temi (mai le interviste, mai con l'accesso d'emergenza dell'amministratore). Solo quelli che ogni persona del
// Discovery corrente può già leggere: la bozza la vedono tutti loro, e non deve mostrare il contenuto di uno
// spazio a chi non ne fa parte.
func relatedVisions(tx pgx.Tx, e *discoveryEnv, h discoveryHead, c *discoveryContext) error {
	if len(c.Company.Topics) == 0 {
		return nil
	}
	found, err := dsc.RelatedVisions(e.ctx, tx, h.ID, c.Company.Topics)
	if err != nil {
		return err
	}
	for _, v := range found {
		c.related("discovery", v.ID, v.Title, shortEvidence(v.Goal, 160)+" "+v.Vision)
	}
	return nil
}

func (s *Server) operationalEvidence(tx pgx.Tx, e *discoveryEnv, h discoveryHead, c *discoveryContext, materials []string) ([]string, error) {
	if err := relatedVisions(tx, e, h, c); err != nil {
		return nil, err
	}
	if !e.actor.Has("element.read") {
		return nil, nil
	}
	focused, features, err := shared.CveFocus(e.ctx, tx, e.p)
	if err != nil {
		return nil, err
	}
	visible := func(feature string) bool { return !focused || slices.Contains(features, feature) }
	if !focused {
		if err = s.relatedWork(tx, e, c, materials, visible("changes")); err != nil {
			return nil, err
		}
	}
	if e.off["devsecops"] || s.DevSecOps == nil {
		return nil, nil
	}
	if err = c.settingsEvidence(e, tx, materials, visible("releases")); err != nil {
		return nil, err
	}
	ev := &appEvidence{s: s, tx: tx, e: e, c: c, visible: visible, apps: slices.Clone(c.Company.Applications), known: map[string]bool{}, seen: map[string]bool{}}
	for _, app := range ev.apps {
		ev.known[app.Key] = true
	}
	if err = ev.addCitedCVEApplications(materials); err != nil {
		return nil, err
	}
	var linked []string
	for _, m := range ev.apps[:min(4, len(ev.apps))] {
		repos, err := ev.addApplicationContext(m)
		if err != nil {
			return nil, err
		}
		linked = append(linked, repos...)
	}
	return linked, nil
}

// appEvidence tiene lo stato della raccolta di evidenze operative: applicazioni note, vulnerabilità già citate e che cosa può vedere chi legge.
type appEvidence struct {
	s       *Server
	tx      pgx.Tx
	e       *discoveryEnv
	c       *discoveryContext
	visible func(feature string) bool
	apps    []guidedhttp.GuideMatch
	known   map[string]bool
	seen    map[string]bool
}

// finding aggiunge una vulnerabilità al contesto una sola volta.
func (ev *appEvidence) finding(v devsecops.VulnItem, key, title string) {
	if v.CVE == "" || ev.seen[v.ID] {
		return
	}
	ev.seen[v.ID] = true
	detail := v.CVE + " · " + v.Severity + " · " + v.Stage
	if v.Package != nil {
		detail += " · " + *v.Package
	}
	if v.Version != nil {
		detail += " " + *v.Version
	}
	ev.c.related("vulnerability", key, title, detail)
}

// addCitedCVEApplications aggiunge le applicazioni riconosciute da una CVE citata, anche se nessuno ne ha detto il nome.
func (ev *appEvidence) addCitedCVEApplications(materials []string) error {
	e, tx, s := ev.e, ev.tx, ev.s
	for _, id := range discoveryCVE.FindAllString(strings.Join(materials, " "), 2) {
		list, x := s.DevSecOps.ListVulns(e.ctx, tx, e.actor, devsecops.VulnFilter{CVE: id, Stage: "open", Limit: 3, Followed: !devsecopshttp.SeesVulns(e.p)})
		if x != nil {
			return x
		}
		for _, v := range list.Items {
			if v.AppID == nil {
				continue
			}
			app, x := s.Engine.Get(e.ctx, tx, e.actor, *v.AppID)
			if errors.Is(x, engine.ErrNotFound) || errors.Is(x, engine.ErrForbidden) {
				continue
			}
			if x != nil {
				return x
			}
			if app.TypeKey != "application" || app.Key == "" {
				continue
			}
			ev.finding(v, app.Key, app.Title)
			if !ev.known[app.Key] {
				ev.known[app.Key] = true
				ev.apps = append(ev.apps, guidedhttp.GuideMatch{Key: app.Key, App: app.Title})
			}
		}
	}
	return nil
}

// addApplicationContext aggiunge rilascio, produzione e vulnerabilità aperte di un'applicazione e restituisce i suoi repository GitHub attivi.
func (ev *appEvidence) addApplicationContext(m guidedhttp.GuideMatch) ([]string, error) {
	e, tx := ev.e, ev.tx
	var linked []string
	// Catalog was filtered with eng.Get before resolving each reference.
	info, x := ev.s.DevSecOps.ApplicationContext(e.ctx, tx, e.actor, m.Key)
	if x != nil {
		return nil, x
	}
	for _, r := range info.Repositories {
		if r.Provider == "github" && !r.Archived {
			linked = append(linked, r.FullName)
		}
	}
	if r := info.LastRelease; r != nil && ev.visible("releases") {
		ev.c.related("release", m.Key, m.App, fmt.Sprintf("%s · %s · %s · %s", r.Service, r.Version, r.Environment, r.At.UTC().Format("2006-01-02")))
	}
	if ev.visible("inventory") {
		for _, p := range info.Production[:min(2, len(info.Production))] {
			ev.c.related("production", m.Key, m.App, p.Service+" · "+p.Version+" · "+p.Environment)
		}
	}
	list, x := ev.s.DevSecOps.ListVulns(e.ctx, tx, e.actor, devsecops.VulnFilter{Application: m.Key, Stage: "open", Limit: 3, Followed: !devsecopshttp.SeesVulns(e.p)})
	if x != nil {
		return nil, x
	}
	for _, v := range list.Items {
		ev.finding(v, m.Key, m.App)
	}
	return linked, nil
}
