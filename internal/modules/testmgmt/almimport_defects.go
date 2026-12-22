package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/alm"
	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/sqlval"
)

var priorityOf = map[string]string{"critical": "Bloccante", "high": "Alta", "medium": "Normale", "low": "Bassa"}

func (j *job) importDefects(ctx context.Context) error {
	links := j.defectLinks(ctx)
	closed := closedDefectStatuses(j.cfg.DefectClosed)
	list, err := j.all(ctx, "defects", "", []string{"id", "name", "status", "severity", "description"})
	if err != nil {
		return err
	}
	priorities := map[string]bool{}
	if err := j.tx(ctx, func(tx pgx.Tx) error {
		names, err := bugPriorities(ctx, tx)
		for _, n := range names {
			priorities[n] = true
		}
		return err
	}); err != nil {
		return err
	}
	return j.batches(ctx, "defects", list, func(tx pgx.Tx, e almapi.Entity) error {
		return j.importDefect(ctx, tx, e, links, closed, priorities)
	})
}

// defectLinks legge i legami dei difetti e li porta ai test set di Regia (difetto → test set).
func (j *job) defectLinks(ctx context.Context) map[string][]string {
	links := map[string][]string{}
	_ = j.read(ctx, "defect-links", "", []string{"id", "first-endpoint-id", "second-endpoint-id", "second-endpoint-type"}, func(e almapi.Entity) error {
		var set string
		switch e["second-endpoint-type"] {
		case "run":
			set = j.runSet[e["second-endpoint-id"]]
		case "test-set", "cycle":
			set = j.sets[e["second-endpoint-id"]].id
		case "test-instance", "testcycl":
			set = j.itemSet[e["second-endpoint-id"]] // l'istanza porta al suo test set
		}
		if set != "" {
			links[e["first-endpoint-id"]] = append(links[e["first-endpoint-id"]], set)
		}
		return nil
	})
	return links
}

// closedDefectStatuses elenca gli stati che chiudono un difetto; senza configurazione sono «closed» e «rejected».
func closedDefectStatuses(cfg []string) map[string]bool {
	closed := map[string]bool{}
	for _, c := range cfg {
		closed[strings.ToLower(strings.TrimSpace(c))] = true
	}
	if len(closed) == 0 {
		closed["closed"], closed["rejected"] = true, true
	}
	return closed
}

// importDefect registra un difetto di ALM: se è ancora aperto e nuovo continua in Regia come bug.
func (j *job) importDefect(ctx context.Context, tx pgx.Tx, e almapi.Entity, links map[string][]string, closed, priorities map[string]bool) error {
	sets := links[e["id"]]
	changes := []string{}
	for _, sid := range sets {
		for _, s := range j.sets {
			if s.id == sid && s.change != "" && !containsS(changes, s.change) {
				changes = append(changes, s.change)
			}
		}
	}
	open := !closed[strings.ToLower(strings.TrimSpace(e["status"]))]
	sev := alm.NormSeverity(e["severity"])
	key := j.key("defects", e["id"])
	q := testsql.New(tx)
	var elementID *string
	// Senza riga già importata (o senza errore leggibile) il difetto si tratta come nuovo.
	existing, _ := q.ImportedDefectElement(ctx, key)
	if open && existing == nil {
		bugID, err := j.createDefectBug(ctx, tx, e, sev, priorities)
		if err != nil {
			return err
		}
		elementID = bugID
	} else if existing != nil {
		elementID = existing
	}
	if err := q.UpsertImportedDefect(ctx, testsql.UpsertImportedDefectParams{SourceKey: key, ExternalID: e["id"], Project: j.dom + "/" + j.proj, Summary: e["name"],
		Status: e["status"], Open: open, Severity: sev, RawSeverity: e["severity"], TestSetIds: uuids(sets), ChangeNumbers: changes, ElementID: elementID,
		Url: j.link("DefectsModule-000000003649890581", "defect", e["id"])}); err != nil {
		return err
	}
	if elementID != nil && len(sets) > 0 {
		// Il bug è verificato dai casi delle esecuzioni che l'hanno trovato.
		if err := q.LinkDefectToFailedCases(ctx, testsql.LinkDefectToFailedCasesParams{Relation: RelVerifies, BugID: *elementID,
			MemberID: sqlval.OptionalString(j.member), TestSetIds: uuids(sets)}); err != nil {
			return err
		}
	}
	j.counts["defects"]++
	return nil
}

// createDefectBug apre il bug di un difetto ancora aperto; se la validazione lo rifiuta lo salta e lo conta, e restituisce nil.
func (j *job) createDefectBug(ctx context.Context, tx pgx.Tx, e almapi.Entity, sev string, priorities map[string]bool) (*string, error) {
	fields := map[string]any{}
	if p := priorityOf[sev]; priorities[p] {
		fields["priorita"] = p
	}
	title := truncate(strings.TrimSpace(e["name"]), 500)
	if title == "" {
		title = "ALM " + e["id"]
	}
	body := htmlText(e["description"])
	if body != "" {
		body += "\n\n"
	}
	body += "ALM: " + j.dom + "/" + j.proj + " #" + e["id"]
	bug, err := j.s.eng.Create(ctx, tx, j.actor, engine.CreateInput{SpaceKey: j.space.Key, TypeKey: "bug", Title: title, BodyText: body, Fields: fields})
	if err != nil {
		var ve *engine.ValidationError
		if !errors.As(err, &ve) {
			return nil, err
		}
		j.counts["bugs_skipped"]++
		return nil, nil
	}
	j.counts["bugs"]++
	return &bug.ID, nil
}

func containsS(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func uuids(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// ---- Allegati --------------------------------------------------------------------------------

// Link è un allegato rimasto in ALM.
type Link struct {
	Name string `json:"name"`
	Size int    `json:"size"`
	URL  string `json:"url"`
}

func (j *job) importAttachments(ctx context.Context) error {
	list, err := j.all(ctx, "attachments", `parent-type["test" or "run"]`, []string{"id", "name", "parent-id", "parent-type", "file-size"})
	if err != nil {
		// Gli allegati sono un di più: una collezione negata non ferma la migrazione.
		j.counts["attachments_unreadable"] = 1
		return nil
	}
	byParent := map[string][]Link{}
	for _, e := range list {
		l := Link{Name: e["name"], Size: atoi(e["file-size"]), URL: j.cl.BaseURL() + "/rest/domains/" + url.PathEscape(j.dom) + "/projects/" + url.PathEscape(j.proj) +
			"/" + e["parent-type"] + "s/" + url.PathEscape(e["parent-id"]) + "/attachments/" + url.PathEscape(e["name"])}
		byParent[e["parent-type"]+"/"+e["parent-id"]] = append(byParent[e["parent-type"]+"/"+e["parent-id"]], l)
	}
	keys := make([]almapi.Entity, 0, len(byParent))
	for k := range byParent {
		keys = append(keys, almapi.Entity{"k": k})
	}
	sort.Slice(keys, func(a, b int) bool { return keys[a]["k"] < keys[b]["k"] })
	return j.batches(ctx, "attachments", keys, func(tx pgx.Tx, e almapi.Entity) error {
		typ, id, _ := strings.Cut(e["k"], "/")
		raw, err := json.Marshal(byParent[e["k"]])
		if err != nil {
			return err
		}
		var n int64
		q := testsql.New(tx)
		switch typ {
		case "test":
			c, ok := j.cases[id]
			if !ok {
				return nil
			}
			n, err = q.SetCaseLinks(ctx, testsql.SetCaseLinksParams{ID: c.id, Links: raw})
		case "run":
			n, err = q.SetRunLinks(ctx, testsql.SetRunLinksParams{SourceKey: j.key("runs", id), Links: raw})
		default:
			return nil
		}
		if err != nil {
			return err
		}
		if n > 0 {
			j.counts["attachments"] += len(byParent[e["k"]])
		}
		return nil
	})
}

// link è il collegamento «td://» all'interfaccia di ALM.
func (j *job) link(module, entityType, id string) string {
	u, err := url.Parse(j.cfg.BaseURL)
	if err != nil {
		return ""
	}
	return "td://" + j.proj + "." + j.dom + "." + u.Host + u.Path + "/" + module + "?EntityType=" + entityType + "&EntityID=" + id
}

// ---- Testo dall'HTML di ALM -------------------------------------------------------------------

var (
	reBreak = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/tr|/h[1-6])\s*/?>`)
	reItem  = regexp.MustCompile(`(?i)<\s*li[^>]*>`)
	reTag   = regexp.MustCompile(`<[^>]*>`)
	reSpace = regexp.MustCompile(`[ \t\x{00a0}]+`)
	reLines = regexp.MustCompile(`\n{3,}`)
)

// htmlText toglie l'HTML dei campi di ALM (descrizioni, passi) e tiene gli a capo.
func htmlText(s string) string {
	if s == "" {
		return ""
	}
	s = reBreak.ReplaceAllString(s, "\n")
	s = reItem.ReplaceAllString(s, "\n- ")
	s = reTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = reSpace.ReplaceAllString(s, " ")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	s = strings.Join(lines, "\n")
	s = reLines.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}
