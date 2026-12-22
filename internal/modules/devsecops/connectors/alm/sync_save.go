package alm

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/modules/devsecops/connectors/alm/internal/almsql"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Salvataggio
// ---------------------------------------------------------------------

// Link all'interfaccia di ALM: il formato «td://» che ALM copia con «Copia URL» e che apre il
// client di ALM (o ALM Client Launcher).
func (pc *projCtx) link(module, entityType, id string) string {
	u, err := url.Parse(pc.it.Config.BaseURL)
	if err != nil {
		return ""
	}
	return "td://" + pc.p.Project + "." + pc.p.Domain + "." + u.Host + u.Path + "/" + module + "?EntityType=" + entityType + "&EntityID=" + id
}

const (
	testLabModule = "TestLabModule-000000004243046514"
	defectsModule = "DefectsModule-000000003649890581"
)

func (pc *projCtx) unitOf(e almapi.Entity) (unitRef, bool) {
	switch pc.it.Config.AppSource {
	case AppProject:
		return projectUnit(pc.p), true
	case AppFolder:
		if id, name, _ := pc.topFolder(e["parent-id"]); id != "" {
			return folderUnit(pc.p, id, name), true
		}
	case AppTestSetField:
		if v := strings.TrimSpace(e[pc.it.Config.AppField]); v != "" {
			return valueUnit(v), true
		}
	}
	return unitRef{}, false
}

func (pc *projCtx) saveSets(ctx context.Context, tx pgx.Tx, sets []almapi.Entity) error {
	var units []unitRef
	unitOf := make([]string, len(sets))
	for i, e := range sets {
		if u, ok := pc.unitOf(e); ok {
			units = append(units, u)
			unitOf[i] = u.external
		}
	}
	if pc.it.Config.AppSource == AppProject {
		units = append(units, projectUnit(pc.p))
	}
	m, created, err := pc.s.ensureUnits(ctx, tx, pc.it.ID, units)
	if err != nil {
		return err
	}
	pc.st.NewUnits += created
	for i, e := range sets {
		id, name := strings.TrimSpace(e["id"]), strings.Join(strings.Fields(e["name"]), " ")
		if id == "" || name == "" {
			continue
		}
		change := ""
		switch pc.it.Config.ChangeSource {
		case ChangeTestSetField:
			if v := e[pc.it.Config.ChangeField]; strings.TrimSpace(v) != "" {
				if change = pc.changeOf(v); change == "" {
					pc.st.warn(fmt.Sprintf("%s: il campo %s di alcuni test set ha un valore senza un numero di change riconoscibile (per esempio «%s»)",
						pc.p.key(), pc.it.Config.ChangeField, clip.Runes(strings.TrimSpace(v), 40)))
				}
			}
		case ChangeTestSetName:
			change = pc.changeOf(name)
		}
		_, _, path := pc.topFolder(e["parent-id"])
		var repo, app *string
		if u, ok := m[unitOf[i]]; ok && unitOf[i] != "" {
			repo = &u.id
			app = u.app
		}
		keepChange := pc.it.Config.ChangeSource == ChangeCycleField || pc.it.Config.ChangeSource == ChangeReleaseField
		inserted, err := almsql.New(tx).UpsertTestSet(ctx, almsql.UpsertTestSetParams{
			ID: db.NewID(), IntegrationID: pc.it.ID, SourceKey: pc.key("set", id), ExternalID: clip.Runes(id, 64), Project: clip.Runes(pc.p.key(), 200),
			Name: clip.Runes(name, 300), Folder: clip.Runes(path, 500), Status: clip.Runes(e["status"], 40), ChangeNumber: change,
			RepositoryID: repo, ApplicationElementID: app, Url: pc.link(testLabModule, "ITestSet", id),
			SourceUpdatedAt: pc.cl.ParseTime(e["last-modified"]), KeepChange: keepChange})
		if err != nil {
			return err
		}
		pc.st.TestSets++
		if inserted {
			pc.st.NewTestSets++
		}
		if change != "" {
			pc.st.Linked++
		}
	}
	return nil
}

// setIDs restituisce source_key → id dei test set del progetto citati.
func (pc *projCtx) setIDs(ctx context.Context, tx pgx.Tx, almIDs []string) (map[string]string, error) {
	keys := make([]string, 0, len(almIDs))
	for _, id := range almIDs {
		keys = append(keys, pc.key("set", id))
	}
	list, err := almsql.New(tx).SetIDsByKeys(ctx, keys)
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, r := range list {
		m[r.SourceKey] = r.ID
	}
	return m, nil
}

// NormStatus porta lo stato di ALM a quello di Regia: passed, failed, blocked, not_completed,
// no_run, na. Gli stati personalizzati che non si riconoscono valgono na.
func NormStatus(s string) string {
	v := strings.ToLower(strings.Join(strings.Fields(s), " "))
	switch v {
	case "passed", "pass", "superato", "passato":
		return "passed"
	case "failed", "fail", "fallito":
		return "failed"
	case "blocked", "bloccato":
		return "blocked"
	case "not completed", "non completato", "in progress":
		return "not_completed"
	case "no run", "", "non eseguito":
		return "no_run"
	case "n/a", "na", "not applicable":
		return "na"
	}
	switch {
	case strings.Contains(v, "pass"):
		return "passed"
	case strings.Contains(v, "fail"):
		return "failed"
	case strings.Contains(v, "block"):
		return "blocked"
	}
	return "na"
}

// NormSeverity porta la gravità di ALM (di solito «1-Low» … «5-Urgent») a critical, high,
// medium o low; "" se non si riconosce.
func NormSeverity(s string) string {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return ""
	}
	if n, err := strconv.Atoi(strings.SplitN(v, "-", 2)[0]); err == nil {
		switch {
		case n >= 5:
			return "critical"
		case n >= 3:
			return "high"
		case n == 2:
			return "medium"
		default:
			return "low"
		}
	}
	switch {
	case strings.Contains(v, "urgent") || strings.Contains(v, "critic") || strings.Contains(v, "blocc") || strings.Contains(v, "block"):
		return "critical"
	case strings.Contains(v, "high") || strings.Contains(v, "alta") || strings.Contains(v, "major"):
		return "high"
	case strings.Contains(v, "medi"):
		return "medium"
	case strings.Contains(v, "low") || strings.Contains(v, "bass") || strings.Contains(v, "minor"):
		return "low"
	}
	return ""
}

func (pc *projCtx) execTime(date, clock string) *time.Time {
	if strings.TrimSpace(date) == "" {
		return nil
	}
	if clock = strings.TrimSpace(clock); clock != "" {
		if t := pc.cl.ParseTime(strings.TrimSpace(date) + " " + clock); t != nil {
			return t
		}
	}
	return pc.cl.ParseTime(date)
}

func (pc *projCtx) saveItems(ctx context.Context, tx pgx.Tx, insts []almapi.Entity, names map[string]string) error {
	if len(insts) == 0 {
		return nil
	}
	var setRefs []string
	for _, e := range insts {
		setRefs = append(setRefs, e["cycle-id"])
	}
	sets, err := pc.setIDs(ctx, tx, setRefs)
	if err != nil {
		return err
	}
	q := almsql.New(tx)
	for _, e := range insts {
		setID := sets[pc.key("set", e["cycle-id"])]
		if setID == "" || e["id"] == "" {
			continue
		}
		testKey := ""
		if e["test-id"] != "" {
			testKey = pc.key("test", e["test-id"])
		}
		name := names[testKey]
		if name == "" && e["test-id"] != "" {
			name = "Test " + e["test-id"]
		}
		if err := q.UpsertTestItem(ctx, almsql.UpsertTestItemParams{ID: db.NewID(), TestSetID: setID, SourceKey: pc.key("inst", e["id"]),
			TestKey: testKey, TestName: clip.Runes(name, 300), Status: NormStatus(e["status"]), RawStatus: clip.Runes(e["status"], 60),
			LastRunAt: pc.execTime(e["exec-date"], e["exec-time"]), SourceUpdatedAt: pc.cl.ParseTime(e["last-modified"])}); err != nil {
			return err
		}
		pc.st.Items++
		// Il ciclo del test set è quello delle sue istanze.
		if c := e["assign-rcyc"]; c != "" {
			if err := q.SetCycleKey(ctx, almsql.SetCycleKeyParams{ID: setID, CycleKey: pc.key("cycle", c)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// deriveSets aggiorna nomi di ciclo e release dei test set del progetto e, se il numero di
// change sta nel ciclo o nella release, il numero.
func (pc *projCtx) deriveSets(ctx context.Context, tx pgx.Tx) error {
	q := almsql.New(tx)
	list, err := q.DerivableSets(ctx, almsql.DerivableSetsParams{IntegrationID: pc.it.ID, Project: pc.p.key()})
	if err != nil {
		return err
	}
	cycPrefix, relPrefix := pc.key("cycle", ""), pc.key("release", "")
	for _, x := range list {
		cyc, rel := "", ""
		var c named
		if id, ok := strings.CutPrefix(x.CycleKey, cycPrefix); ok {
			c = pc.cycles[id]
			cyc = c.name
			if c.parent != "" {
				rel = c.parent
			}
		}
		relKey, relName := "", ""
		var r named
		if rel != "" {
			r = pc.releases[rel]
			relKey, relName = pc.key("release", rel), r.name
		} else if id, ok := strings.CutPrefix(x.ReleaseKey, relPrefix); ok {
			r = pc.releases[id]
			relKey, relName = x.ReleaseKey, r.name
		}
		change := x.ChangeNumber
		switch pc.it.Config.ChangeSource {
		case ChangeCycleField:
			change = c.change
		case ChangeReleaseField:
			change = r.change
		}
		if cyc == x.Cycle && relKey == x.ReleaseKey && relName == x.Release && change == x.ChangeNumber {
			continue
		}
		if err := q.UpdateDerivedSet(ctx, almsql.UpdateDerivedSetParams{ID: x.ID, Cycle: clip.Runes(cyc, 200), ReleaseKey: relKey,
			Release: clip.Runes(relName, 200), ChangeNumber: change}); err != nil {
			return err
		}
		if change != "" && x.ChangeNumber == "" && (pc.it.Config.ChangeSource == ChangeCycleField || pc.it.Config.ChangeSource == ChangeReleaseField) {
			pc.st.Linked++
		}
	}
	return nil
}

func (pc *projCtx) saveRuns(ctx context.Context, tx pgx.Tx, runs []almapi.Entity) error {
	if len(runs) == 0 {
		return nil
	}
	var setRefs, instKeys []string
	for _, e := range runs {
		setRefs = append(setRefs, e["cycle-id"])
		if e["testcycl-id"] != "" {
			instKeys = append(instKeys, pc.key("inst", e["testcycl-id"]))
		}
	}
	sets, err := pc.setIDs(ctx, tx, setRefs)
	if err != nil {
		return err
	}
	q := almsql.New(tx)
	items := map[string]string{}
	itemRows, err := q.ItemIDsByKeys(ctx, instKeys)
	if err != nil {
		return err
	}
	for _, r := range itemRows {
		items[r.SourceKey] = r.ID
	}
	for _, e := range runs {
		if e["id"] == "" {
			continue
		}
		var tester *string
		if pc.it.Config.KeepTester {
			if t := strings.TrimSpace(e["owner"]); t != "" {
				tester = sqlval.OptionalString(clip.Runes(t, 120))
			}
		}
		var dur *int32
		if d, err := strconv.Atoi(strings.TrimSpace(e["duration"])); err == nil && d >= 0 {
			v, err := sqlval.Int32(d)
			if err != nil {
				return err
			}
			dur = &v
		}
		testKey := ""
		if e["test-id"] != "" {
			testKey = pc.key("test", e["test-id"])
		}
		inserted, err := q.UpsertTestRun(ctx, almsql.UpsertTestRunParams{
			ID: db.NewID(), IntegrationID: pc.it.ID, SourceKey: pc.key("run", e["id"]),
			TestSetID: sqlval.OptionalString(sets[pc.key("set", e["cycle-id"])]), ItemID: sqlval.OptionalString(items[pc.key("inst", e["testcycl-id"])]),
			TestKey: testKey, Name: clip.Runes(strings.TrimSpace(e["name"]), 300), Status: NormStatus(e["status"]), RawStatus: clip.Runes(e["status"], 60),
			ExecutedAt: pc.execTime(e["execution-date"], e["execution-time"]), DurationSeconds: dur, Tester: tester,
			Url: pc.link(testLabModule, "IRun", e["id"]), SourceUpdatedAt: pc.cl.ParseTime(e["last-modified"])})
		if err != nil {
			return err
		}
		pc.st.Runs++
		if inserted {
			pc.st.NewRuns++
		}
	}
	return nil
}

func lowerAll(v []string) []string {
	out := make([]string, len(v))
	for i, s := range v {
		out[i] = strings.ToLower(strings.TrimSpace(s))
	}
	return out
}

func (pc *projCtx) saveDefects(ctx context.Context, tx pgx.Tx, defects []almapi.Entity, links map[string][]almapi.Entity) error {
	closed := lowerAll(pc.it.Config.DefectClosed)
	q := almsql.New(tx)
	for _, e := range defects {
		id := strings.TrimSpace(e["id"])
		if id == "" {
			continue
		}
		// Test set collegati: direttamente, da un'istanza o da un'esecuzione.
		var setKeys, instKeys, runKeys []string
		for _, l := range links[id] {
			other := l["second-endpoint-id"]
			switch strings.ToLower(strings.ReplaceAll(l["second-endpoint-type"], "_", "-")) {
			case "test-set", "cycle":
				setKeys = append(setKeys, pc.key("set", other))
			case "test-instance", "testcycl":
				instKeys = append(instKeys, pc.key("inst", other))
			case "run":
				runKeys = append(runKeys, pc.key("run", other))
			}
		}
		var setIDs []string
		if len(setKeys)+len(instKeys)+len(runKeys) > 0 {
			var err error
			if setIDs, err = q.LinkedSetIDs(ctx, almsql.LinkedSetIDsParams{SetKeys: setKeys, ItemKeys: instKeys, RunKeys: runKeys}); err != nil {
				return err
			}
		}
		if setIDs == nil {
			setIDs = []string{}
		}
		status := strings.TrimSpace(e["status"])
		cyc, rel := "", ""
		if v := e["detected-in-rcyc"]; v != "" {
			cyc = pc.key("cycle", v)
		}
		if v := e["detected-in-rel"]; v != "" {
			rel = pc.key("release", v)
		}
		if err := q.UpsertDefect(ctx, almsql.UpsertDefectParams{
			ID: db.NewID(), IntegrationID: pc.it.ID, SourceKey: pc.key("defect", id), ExternalID: clip.Runes(id, 64), Project: clip.Runes(pc.p.key(), 200),
			Summary: clip.Runes(strings.Join(strings.Fields(e["name"]), " "), 300), Status: clip.Runes(status, 60),
			Open: !slices.Contains(closed, strings.ToLower(status)), Severity: NormSeverity(e["severity"]), RawSeverity: clip.Runes(e["severity"], 60),
			DetectedCycleKey: cyc, DetectedReleaseKey: rel, TestSetIds: setIDs, Url: pc.link(defectsModule, "IBug", id),
			SourceUpdatedAt: pc.cl.ParseTime(e["last-modified"])}); err != nil {
			return err
		}
		pc.st.Defects++
	}
	return nil
}

// linkDefects ricalcola i change dei difetti dell'integrazione: quelli dei test set collegati
// e, se il numero di change sta nel ciclo o nella release, quelli dei test set del ciclo o
// della release di rilevazione.
func linkDefects(ctx context.Context, tx pgx.Tx, it *Integration) error {
	byCycle := it.Config.ChangeSource == ChangeCycleField
	byRelease := it.Config.ChangeSource == ChangeReleaseField
	return almsql.New(tx).LinkDefects(ctx, almsql.LinkDefectsParams{IntegrationID: it.ID, ByCycle: byCycle, ByRelease: byRelease})
}
