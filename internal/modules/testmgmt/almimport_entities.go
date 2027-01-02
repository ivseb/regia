package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/alm"
	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/sqlval"
)

func (j *job) importFolders(ctx context.Context) error {
	list, err := j.all(ctx, "test-folders", "", []string{"id", "name", "parent-id"})
	if err != nil {
		return err
	}
	byID := map[string]almapi.Entity{}
	for _, e := range list {
		byID[e["id"]] = e
	}
	// La radice «Subject» (e le cartelle senza genitore) non diventano cartelle: i loro figli
	// stanno al primo livello del piano.
	isRoot := func(e almapi.Entity) bool {
		p := e["parent-id"]
		_, hasParent := byID[p]
		return !hasParent && (p == "" || p == "0" || p == "1" || strings.EqualFold(e["name"], "Subject"))
	}
	depth := func(e almapi.Entity) int {
		d := 0
		for cur := e; d < 50; d++ {
			p, ok := byID[cur["parent-id"]]
			if !ok {
				break
			}
			cur = p
		}
		return d
	}
	sort.SliceStable(list, func(a, b int) bool { return depth(list[a]) < depth(list[b]) })
	return j.batches(ctx, "folders", list, func(tx pgx.Tx, e almapi.Entity) error {
		if isRoot(e) {
			return nil
		}
		var parent *string
		if pid, ok := j.folders[e["parent-id"]]; ok {
			parent = &pid
		}
		name := strings.ReplaceAll(strings.TrimSpace(e["name"]), "/", "-")
		if name == "" {
			name = "ALM " + e["id"]
		}
		name = truncate(name, maxFolderLen)
		key := j.key("test-folders", e["id"])
		q := testsql.New(tx)
		id, err := q.ImportedFolderByKey(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) {
			// Una cartella di Regia con lo stesso nome nello stesso punto si adotta.
			id, err = q.FolderByNameAt(ctx, testsql.FolderByNameAtParams{SpaceID: j.space.ID, ParentID: parent, Name: name})
			if err == nil {
				err = q.AdoptFolder(ctx, testsql.AdoptFolderParams{ID: id, SourceKey: key})
			} else if errors.Is(err, pgx.ErrNoRows) {
				id, err = q.InsertImportedFolder(ctx, testsql.InsertImportedFolderParams{SpaceID: j.space.ID, ParentID: parent, Name: name, SourceKey: key})
				j.counts["folders"]++
			}
		}
		if err != nil {
			return err
		}
		j.folders[e["id"]] = id
		return nil
	})
}

// ---- Casi di test -------------------------------------------------------------------------

func (j *job) importCases(ctx context.Context) error {
	list, err := j.all(ctx, "tests", "", []string{"id", "name", "parent-id", "subtype-id", "status", "description"})
	if err != nil {
		return err
	}
	return j.batches(ctx, "cases", list, func(tx pgx.Tx, e almapi.Entity) error {
		key := j.key("tests", e["id"])
		q := testsql.New(tx)
		row, err := q.ImportedCaseByKey(ctx, key)
		if err == nil {
			// Già importato: dopo la migrazione il caso si cura in Regia, non si sovrascrive.
			j.cases[e["id"]] = caseRow{id: row.ID, key: sqlval.Deref(row.Ref), title: row.Title}
			j.counts["cases_existing"]++
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		title := truncate(strings.TrimSpace(e["name"]), 500)
		if title == "" {
			title = "ALM " + e["id"]
		}
		el, err := j.s.eng.Create(ctx, tx, j.actor, engine.CreateInput{SpaceKey: j.space.Key, TypeKey: CaseType, Title: title, BodyText: htmlText(e["description"]), DeferStart: true})
		if err != nil {
			return err
		}
		kind := KindManual
		if sub := strings.ToUpper(strings.TrimSpace(e["subtype-id"])); sub != "" && sub != "MANUAL" {
			kind = KindAutomated
		}
		var folder *string
		if f, ok := j.folders[e["parent-id"]]; ok {
			folder = &f
		}
		if err := q.InsertImportedCaseExt(ctx, testsql.InsertImportedCaseExtParams{ID: el.ID, FolderID: folder, ApplicationID: j.app, Kind: kind, SourceKey: key}); err != nil {
			return err
		}
		if _, err := j.s.eng.StartProcess(ctx, tx, j.actor, el); err != nil {
			return err
		}
		// Lo stato di ALM diventa la fase: Ready = pronto, Repair/Review = in revisione.
		to := ""
		switch strings.ToLower(strings.TrimSpace(e["status"])) {
		case "ready", "pronto":
			to = "Pronto"
		case "repair", "review", "in revisione":
			to = "In revisione"
		}
		if to != "" {
			if err := q.SavepointPhase(ctx); err != nil {
				return err
			}
			if _, err := j.s.eng.Transition(ctx, tx, j.actor, el.ID, to, "", engine.TransitionOpts{System: true}); err != nil {
				if err := q.RollbackToPhase(ctx); err != nil {
					return err
				}
			} else if err := q.ReleasePhase(ctx); err != nil {
				return err
			}
		}
		j.cases[e["id"]] = caseRow{id: el.ID, key: el.Key, title: el.Title}
		j.counts["cases"]++
		return nil
	})
}

// ---- Passi dei casi -------------------------------------------------------------------------

func (j *job) importDesignSteps(ctx context.Context) error {
	byTest := map[string][]almapi.Entity{}
	if err := j.read(ctx, "design-steps", "", []string{"id", "parent-id", "step-order", "description", "expected"}, func(e almapi.Entity) error {
		if _, ok := j.cases[e["parent-id"]]; ok {
			byTest[e["parent-id"]] = append(byTest[e["parent-id"]], e)
		}
		return nil
	}); err != nil {
		return err
	}
	tests := make([]almapi.Entity, 0, len(byTest))
	for id := range byTest {
		tests = append(tests, almapi.Entity{"id": id})
	}
	sort.Slice(tests, func(a, b int) bool { return tests[a]["id"] < tests[b]["id"] })
	return j.batches(ctx, "steps", tests, func(tx pgx.Tx, t almapi.Entity) error {
		c := j.cases[t["id"]]
		q := testsql.New(tx)
		state, err := q.CaseStepsState(ctx, c.id)
		if err != nil {
			return err
		}
		cur, version := state.Steps, state.StepsVersion
		if string(cur) != "[]" && version > 1 {
			return nil // già scritti o cambiati in Regia: non si toccano
		}
		ds := byTest[t["id"]]
		sort.SliceStable(ds, func(a, b int) bool { return atoi(ds[a]["step-order"]) < atoi(ds[b]["step-order"]) })
		steps := []Step{}
		for _, d := range ds {
			act := truncate(htmlText(d["description"]), maxStepText)
			if act == "" {
				act = "—"
			}
			steps = append(steps, Step{Action: act, Expected: truncate(htmlText(d["expected"]), maxStepText)})
		}
		if len(steps) > maxSteps {
			steps = steps[:maxSteps]
			j.counts["steps_truncated"]++
		}
		raw, err := json.Marshal(steps)
		if err != nil {
			return err
		}
		if string(raw) == string(cur) {
			return nil
		}
		if err := q.SetCaseStepsRaw(ctx, testsql.SetCaseStepsRawParams{ID: c.id, Steps: raw}); err != nil {
			return err
		}
		if err := q.UpsertCaseVersionSteps(ctx, testsql.UpsertCaseVersionStepsParams{CaseID: c.id, Version: version, Steps: raw, CreatedBy: sqlval.OptionalString(j.member)}); err != nil {
			return err
		}
		j.counts["steps"] += len(steps)
		return nil
	})
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

// ---- Test set e test pianificati -----------------------------------------------------------

func (j *job) importSets(ctx context.Context) error {
	folders := map[string]almapi.Entity{}
	if err := j.read(ctx, "test-set-folders", "", []string{"id", "name", "parent-id"}, func(e almapi.Entity) error { folders[e["id"]] = e; return nil }); err != nil {
		return err
	}
	path := func(id string) string {
		parts := []string{}
		for cur, n := folders[id], 0; cur != nil && n < 50; cur, n = folders[cur["parent-id"]], n+1 {
			if cur["name"] != "" && cur["name"] != "Root" {
				parts = append([]string{cur["name"]}, parts...)
			}
		}
		return strings.Join(parts, " / ")
	}
	fields := []string{"id", "name", "parent-id", "status"}
	changeField := ""
	if j.cfg.ChangeSource == "" || j.cfg.ChangeSource == alm.ChangeTestSetField {
		changeField = j.cfg.ChangeField
		if changeField == "" {
			changeField = alm.DefaultChangeField
		}
		fields = append(fields, changeField)
	}
	list, err := j.all(ctx, "test-sets", "", fields)
	if err != nil && changeField != "" {
		// Il campo del change potrebbe non esistere nel progetto: si riprova senza.
		changeField = ""
		list, err = j.all(ctx, "test-sets", "", fields[:4])
	}
	if err != nil {
		return err
	}
	return j.batches(ctx, "sets", list, func(tx pgx.Tx, e almapi.Entity) error {
		change := ""
		switch {
		case changeField != "":
			change = strings.ToUpper(j.pattern.FindString(e[changeField]))
		case j.cfg.ChangeSource == alm.ChangeTestSetName:
			change = strings.ToUpper(j.pattern.FindString(e["name"]))
		}
		name := truncate(strings.TrimSpace(e["name"]), 300)
		if name == "" {
			name = "ALM " + e["id"]
		}
		set, err := testsql.New(tx).UpsertImportedSet(ctx, testsql.UpsertImportedSetParams{SourceKey: j.key("test-sets", e["id"]), ExternalID: e["id"],
			Project: j.dom + "/" + j.proj, Name: name, Folder: path(e["parent-id"]), ChangeNumber: change, ApplicationID: j.app,
			Url: j.link("TestLabModule-000000004243046514", "test-set", e["id"])})
		if err != nil {
			return err
		}
		j.sets[e["id"]] = setRow{id: set.ID, change: change, accepted: set.Accepted}
		j.counts["sets"]++
		return nil
	})
}

func (j *job) importItems(ctx context.Context) error {
	cycles := map[string]string{}   // id ciclo → nome
	cycleRel := map[string]string{} // id ciclo → id release
	releases := map[string]string{}
	_ = j.read(ctx, "releases", "", []string{"id", "name"}, func(e almapi.Entity) error { releases[e["id"]] = e["name"]; return nil })
	_ = j.read(ctx, "release-cycles", "", []string{"id", "name", "parent-id"}, func(e almapi.Entity) error {
		cycles[e["id"]], cycleRel[e["id"]] = e["name"], e["parent-id"]
		return nil
	})
	list, err := j.all(ctx, "test-instances", "", []string{"id", "cycle-id", "test-id", "status", "exec-date", "exec-time", "assign-rcyc"})
	if err != nil {
		return err
	}
	setCycle := map[string]string{}
	return j.batches(ctx, "items", list, func(tx pgx.Tx, e almapi.Entity) error {
		set, ok := j.sets[e["cycle-id"]]
		if !ok {
			return nil
		}
		c, hasCase := j.cases[e["test-id"]]
		var caseID *string
		testKey, testName := "ALM "+e["test-id"], ""
		if hasCase {
			caseID, testKey, testName = &c.id, c.key, c.title
		}
		var last *time.Time
		if e["exec-date"] != "" {
			last = j.cl.ParseTime(strings.TrimSpace(e["exec-date"] + " " + e["exec-time"]))
		}
		q := testsql.New(tx)
		if set.accepted {
			if err := j.decayImported(ctx, tx, e, set.id, testKey); err != nil {
				return err
			}
		}
		id, err := q.UpsertImportedItem(ctx, testsql.UpsertImportedItemParams{TestSetID: set.id, SourceKey: j.key("test-instances", e["id"]), TestCaseID: caseID,
			TestKey: testKey, TestName: testName, Status: alm.NormStatus(e["status"]), RawStatus: e["status"], LastRunAt: last, Position: int32(atoi(e["id"]))})
		if err != nil {
			return err
		}
		j.items[e["id"]] = id
		j.itemSet[e["id"]] = set.id
		j.counts["items"]++
		if rc := e["assign-rcyc"]; rc != "" && setCycle[set.id] == "" {
			setCycle[set.id] = rc
			if err := q.SetSetCycle(ctx, testsql.SetSetCycleParams{ID: set.id, Cycle: cycles[rc], Release: releases[cycleRel[rc]]}); err != nil {
				return err
			}
		}
		return nil
	})
}

// decayImported fa decadere la firma del ciclo se il caso arriva con un esito diverso da quello firmato, o è nuovo.
func (j *job) decayImported(ctx context.Context, tx pgx.Tx, e almapi.Entity, setID, caseKey string) error {
	same, err := testsql.New(tx).ImportedItemUnchanged(ctx, testsql.ImportedItemUnchangedParams{TestSetID: setID,
		SourceKey: j.key("test-instances", e["id"]), Status: alm.NormStatus(e["status"])})
	if err != nil || same {
		return err
	}
	return j.s.decayAcceptance(ctx, tx, j.actor, setID, caseKey)
}

// ---- Esecuzioni ----------------------------------------------------------------------------

func (j *job) importRuns(ctx context.Context) error {
	list, err := j.all(ctx, "runs", runsFilter(j.cl, j.opts.HistoryFrom),
		[]string{"id", "name", "cycle-id", "testcycl-id", "test-id", "status", "execution-date", "execution-time", "duration", "owner"})
	if err != nil {
		return err
	}
	return j.batches(ctx, "runs", list, func(tx pgx.Tx, e almapi.Entity) error {
		var setID, itemID, caseID *string
		if s, ok := j.sets[e["cycle-id"]]; ok {
			setID = &s.id
			j.runSet[e["id"]] = s.id
		}
		if it, ok := j.items[e["testcycl-id"]]; ok {
			itemID = &it
		}
		testKey, name := "ALM "+e["test-id"], e["name"]
		if c, ok := j.cases[e["test-id"]]; ok {
			caseID, testKey, name = &c.id, c.key, c.title
		}
		at := j.cl.ParseTime(strings.TrimSpace(e["execution-date"] + " " + e["execution-time"]))
		var dur *int32
		if d, err := strconv.Atoi(strings.TrimSpace(e["duration"])); err == nil && d >= 0 {
			d32, err := sqlval.Int32(d)
			if err != nil {
				return err
			}
			dur = &d32
		}
		owner := strings.TrimSpace(e["owner"])
		var member, tester *string
		if m, ok := j.opts.Users[owner]; ok && m != "" {
			member = &m
		} else if owner != "" {
			t := truncate(owner, 120)
			tester = &t
		}
		if err := testsql.New(tx).UpsertImportedRun(ctx, testsql.UpsertImportedRunParams{SourceKey: j.key("runs", e["id"]), TestSetID: setID, ItemID: itemID,
			TestCaseID: caseID, TestKey: testKey, Name: name, Status: alm.NormStatus(e["status"]), RawStatus: e["status"], At: at, Duration: dur, Tester: tester,
			MemberID: member, Url: j.link("TestLabModule-000000004243046514", "run", e["id"])}); err != nil {
			return err
		}
		j.counts["runs"]++
		return nil
	})
}

func (j *job) importRunSteps(ctx context.Context) error {
	// I passi si leggono per gruppi di esecuzioni importate: tutti i passi del progetto
	// potrebbero essere milioni.
	var ids []string
	if err := j.tx(ctx, func(tx pgx.Tx) (err error) {
		ids, err = testsql.New(tx).ImportedRunIDs(ctx, j.prefix)
		return err
	}); err != nil {
		return err
	}
	sort.Slice(ids, func(a, b int) bool { return atoi(ids[a]) < atoi(ids[b]) })
	for start := 0; start < len(ids); start += 100 {
		group := ids[start:min(start+100, len(ids))]
		var steps []almapi.Entity
		if err := j.read(ctx, "run-steps", almapi.IDs("parent-id", group),
			[]string{"id", "parent-id", "step-order", "description", "expected", "actual", "status", "execution-date", "execution-time"},
			func(e almapi.Entity) error { steps = append(steps, e); return nil }); err != nil {
			return err
		}
		byRun := map[string][]almapi.Entity{}
		for _, st := range steps {
			byRun[st["parent-id"]] = append(byRun[st["parent-id"]], st)
		}
		if err := j.tx(ctx, func(tx pgx.Tx) error {
			for runID, list := range byRun {
				q := testsql.New(tx)
				rid, err := q.ImportedRunByKey(ctx, j.key("runs", runID))
				if errors.Is(err, pgx.ErrNoRows) {
					continue
				}
				if err != nil {
					return err
				}
				if err := q.DeleteRunSteps(ctx, rid); err != nil {
					return err
				}
				sort.SliceStable(list, func(a, b int) bool { return atoi(list[a]["step-order"]) < atoi(list[b]["step-order"]) })
				for n, st := range list {
					status := stepStatusOf(st["status"])
					at := j.cl.ParseTime(strings.TrimSpace(st["execution-date"] + " " + st["execution-time"]))
					if err := q.InsertImportedRunStep(ctx, testsql.InsertImportedRunStepParams{RunID: rid, Position: int32(n + 1), Action: truncate(htmlText(st["description"]), maxStepText),
						Expected: truncate(htmlText(st["expected"]), maxStepText), Status: status, Actual: truncate(htmlText(st["actual"]), 20000), At: at}); err != nil {
						return err
					}
					j.counts["run_steps"]++
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if err := j.progress(ctx, "run_steps"); err != nil {
			return err
		}
	}
	return nil
}

// stepStatusOf traduce l'esito di un passo di ALM.
func stepStatusOf(s string) string {
	switch alm.NormStatus(s) {
	case "passed":
		return "passed"
	case "failed":
		return "failed"
	case "blocked":
		return "blocked"
	case "na":
		return "na"
	}
	return "no_run"
}

// ---- Difetti -------------------------------------------------------------------------------
