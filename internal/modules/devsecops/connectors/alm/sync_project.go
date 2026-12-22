package alm

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/modules/devsecops/connectors/alm/internal/almsql"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

// projCtx è la lettura di un progetto.
type projCtx struct {
	s        *Service
	it       *Integration
	cl       *almapi.Client
	p        Project
	pattern  *regexp.Regexp
	st       *Stats
	full     bool
	tenantID string
	prefix   string            // chiave delle righe: <integrazione>/<dominio>/<progetto>/
	cur      map[string]string // cursori del progetto, per collezione

	releases map[string]named // id → release
	cycles   map[string]named // id → ciclo (parent = release)
	folders  map[string]named // id → cartella (parent = cartella madre)
}

type named struct{ name, parent, change string }

func (pc *projCtx) key(kind, id string) string { return pc.prefix + kind + "/" + id }

func (pc *projCtx) since(coll string) string {
	if c := pc.cur[coll]; !pc.full && c != "" {
		return c
	}
	return pc.cl.FormatTime(pc.s.o.Now().AddDate(0, 0, -pc.it.Config.LookbackDays))
}

// changeOf estrae il numero di change da un valore («CHG0045120», «CHG0045120 - note»).
func (pc *projCtx) changeOf(v string) string {
	if v = strings.TrimSpace(v); v == "" {
		return ""
	}
	return strings.ToUpper(clip.Runes(pc.pattern.FindString(v), 120))
}

// read legge una collezione modificata dopo il cursore, in ordine di last-modified.
func (pc *projCtx) read(ctx context.Context, coll string, fields []string) ([]almapi.Entity, string, error) {
	from := pc.since(coll)
	var out []almapi.Entity
	err := pc.cl.Entities(ctx, almapi.Query{Domain: pc.p.Domain, Project: pc.p.Project, Collection: coll,
		Filter: "last-modified[>=" + almapi.Quote(from) + "]", Fields: fields, OrderBy: "last-modified[ASC];id[ASC]", Limit: MaxPerRun},
		func(e almapi.Entity) (bool, error) {
			out = append(out, e)
			return false, nil
		})
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", coll, err)
	}
	if len(out) >= MaxPerRun {
		pc.st.warn(fmt.Sprintf("%s: più di %d %s modificati: letti i primi, il resto alla prossima sincronizzazione", pc.p.key(), MaxPerRun, coll))
	}
	cursor := pc.cur[coll]
	if pc.full {
		cursor = ""
	}
	for _, e := range out {
		if lm := strings.TrimSpace(e["last-modified"]); lm > cursor {
			cursor = lm
		}
	}
	if cursor == "" {
		cursor = from
	}
	return out, cursor, nil
}

// byIDs legge le entità con gli id indicati (a blocchi di 100).
func (pc *projCtx) byIDs(ctx context.Context, coll string, ids []string, fields []string) ([]almapi.Entity, error) {
	var out []almapi.Entity
	for chunk := range slices.Chunk(ids, 100) {
		err := pc.cl.Entities(ctx, almapi.Query{Domain: pc.p.Domain, Project: pc.p.Project, Collection: coll,
			Filter: almapi.IDs("id", chunk), Fields: fields, Limit: len(chunk)}, func(e almapi.Entity) (bool, error) {
			out = append(out, e)
			return false, nil
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", coll, err)
		}
	}
	return out, nil
}

// all legge tutta una collezione piccola (release, cicli, cartelle).
func (pc *projCtx) all(ctx context.Context, coll string, fields []string) (map[string]named, error) {
	m := map[string]named{}
	cf := ""
	if (coll == "releases" && pc.it.Config.ChangeSource == ChangeReleaseField) || (coll == "release-cycles" && pc.it.Config.ChangeSource == ChangeCycleField) {
		cf = pc.it.Config.ChangeField
		fields = append(fields, cf)
	}
	err := pc.cl.Entities(ctx, almapi.Query{Domain: pc.p.Domain, Project: pc.p.Project, Collection: coll, Fields: fields, OrderBy: "id[ASC]", Limit: 20000},
		func(e almapi.Entity) (bool, error) {
			n := named{name: clip.Runes(strings.TrimSpace(e["name"]), 200), parent: e["parent-id"]}
			if cf != "" {
				n.change = pc.changeOf(e[cf])
			}
			m[e["id"]] = n
			return false, nil
		})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", coll, err)
	}
	return m, nil
}

// topFolder risale alla cartella di primo livello del Test Lab (figlia della radice, id 0) e
// restituisce id, nome e percorso.
func (pc *projCtx) topFolder(id string) (string, string, string) {
	var path []string
	top, topName := "", ""
	for i := 0; i < 50 && id != "" && id != "0"; i++ {
		f, ok := pc.folders[id]
		if !ok {
			break
		}
		path = append(path, f.name)
		top, topName = id, f.name
		id = f.parent
	}
	slices.Reverse(path)
	return top, topName, strings.Join(path, "/")
}

var setFieldsBase = []string{"id", "name", "parent-id", "status", "last-modified"}

func (pc *projCtx) setFields() []string {
	f := slices.Clone(setFieldsBase)
	if pc.it.Config.ChangeSource == ChangeTestSetField {
		f = append(f, pc.it.Config.ChangeField)
	}
	if pc.it.Config.AppSource == AppTestSetField && pc.it.Config.AppField != pc.it.Config.ChangeField {
		f = append(f, pc.it.Config.AppField)
	}
	return f
}

var (
	instanceFields = []string{"id", "cycle-id", "test-id", "status", "exec-date", "exec-time", "assign-rcyc", "last-modified"}
	runFieldsBase  = []string{"id", "name", "cycle-id", "testcycl-id", "test-id", "status", "execution-date", "execution-time", "duration", "last-modified"}
	defectFields   = []string{"id", "name", "status", "severity", "detected-in-rel", "detected-in-rcyc", "last-modified"}
	linkFields     = []string{"id", "first-endpoint-id", "second-endpoint-id", "second-endpoint-type"}
)

// readBatch è ciò che una lettura di progetto ha raccolto, pronto da scrivere in una transazione.
type readBatch struct {
	sets, insts, runs, defects []almapi.Entity
	testNames                  map[string]string
	links                      map[string][]almapi.Entity
	cursors                    map[string]string // cursore letto per collezione
}

func (pc *projCtx) run(ctx context.Context) error {
	if err := pc.readCatalogs(ctx); err != nil {
		return err
	}
	b := &readBatch{}
	var err error
	var setCur, instCur, runCur, defCur string
	if b.sets, setCur, err = pc.read(ctx, "test-sets", pc.setFields()); err != nil {
		return err
	}
	if b.insts, instCur, err = pc.read(ctx, "test-instances", instanceFields); err != nil {
		return err
	}
	runFields := runFieldsBase
	if pc.it.Config.KeepTester {
		runFields = append(slices.Clone(runFields), "owner")
	}
	if b.runs, runCur, err = pc.read(ctx, "runs", runFields); err != nil {
		return err
	}
	if b.defects, defCur, err = pc.read(ctx, "defects", defectFields); err != nil {
		return err
	}
	b.cursors = map[string]string{"test-sets": setCur, "test-instances": instCur, "runs": runCur, "defects": defCur}
	if err := pc.addCitedSets(ctx, b); err != nil {
		return err
	}
	// Nomi dei test delle istanze (solo quelli che Regia non conosce già).
	if b.testNames, err = pc.testNames(ctx, b.insts); err != nil {
		return err
	}
	if b.links, err = pc.readDefectLinks(ctx, b.defects); err != nil {
		return err
	}
	return pc.saveBatch(ctx, b)
}

// readCatalogs legge release, cicli e cartelle, che servono a unità, percorsi e numeri di change.
func (pc *projCtx) readCatalogs(ctx context.Context) error {
	var err error
	if pc.releases, err = pc.all(ctx, "releases", []string{"id", "name", "parent-id"}); err != nil {
		return err
	}
	if pc.cycles, err = pc.all(ctx, "release-cycles", []string{"id", "name", "parent-id"}); err != nil {
		return err
	}
	// Le cartelle servono all'unità (applicazione dalla cartella) e al percorso del test set.
	if pc.folders, err = pc.all(ctx, "test-set-folders", []string{"id", "name", "parent-id"}); err != nil {
		return err
	}
	return nil
}

// addCitedSets aggiunge ai test set letti quelli citati da istanze ed esecuzioni che Regia non ha.
func (pc *projCtx) addCitedSets(ctx context.Context, b *readBatch) error {
	have := map[string]bool{}
	for _, e := range b.sets {
		have[e["id"]] = true
	}
	var cited []string
	for _, list := range [][]almapi.Entity{b.insts, b.runs} {
		for _, e := range list {
			if id := e["cycle-id"]; id != "" && !have[id] {
				have[id] = true
				cited = append(cited, id)
			}
		}
	}
	if len(cited) == 0 {
		return nil
	}
	known := map[string]bool{}
	keys := make([]string, len(cited))
	for i, id := range cited {
		keys[i] = pc.key("set", id)
	}
	if err := pc.s.o.DB.InTenant(ctx, pc.tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		list, err := almsql.New(tx).KnownSetKeys(ctx, keys)
		for _, k := range list {
			known[k] = true
		}
		return err
	}); err != nil {
		return err
	}
	var missing []string
	for _, id := range cited {
		if !known[pc.key("set", id)] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		more, err := pc.byIDs(ctx, "test-sets", missing, pc.setFields())
		if err != nil {
			return err
		}
		b.sets = append(b.sets, more...)
	}
	return nil
}

// readDefectLinks legge i link dei difetti; se ALM non li concede segnala un avviso e va avanti.
func (pc *projCtx) readDefectLinks(ctx context.Context, defects []almapi.Entity) (map[string][]almapi.Entity, error) {
	links := map[string][]almapi.Entity{}
	if len(defects) == 0 {
		return links, nil
	}
	ids := make([]string, len(defects))
	for i, d := range defects {
		ids[i] = d["id"]
	}
	for chunk := range slices.Chunk(ids, 100) {
		err := pc.cl.Entities(ctx, almapi.Query{Domain: pc.p.Domain, Project: pc.p.Project, Collection: "defect-links",
			Filter: almapi.IDs("first-endpoint-id", chunk), Fields: linkFields, Limit: 5000}, func(e almapi.Entity) (bool, error) {
			links[e["first-endpoint-id"]] = append(links[e["first-endpoint-id"]], e)
			return false, nil
		})
		if err != nil {
			if s := almapi.StatusOf(err); s == 400 || s == 403 || s == 404 {
				pc.st.warn(pc.p.key() + ": i link dei difetti non si leggono (" + err.Error() + "): i difetti contano solo dal ciclo o dalla release di rilevazione")
				break
			}
			return links, err
		}
	}
	return links, nil
}

// saveBatch scrive in una sola transazione ciò che è stato letto e avanza i cursori.
func (pc *projCtx) saveBatch(ctx context.Context, b *readBatch) error {
	return pc.s.o.DB.InTenant(ctx, pc.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if err := pc.saveSets(ctx, tx, b.sets); err != nil {
			return err
		}
		if err := pc.saveItems(ctx, tx, b.insts, b.testNames); err != nil {
			return err
		}
		if err := pc.deriveSets(ctx, tx); err != nil {
			return err
		}
		if err := pc.saveRuns(ctx, tx, b.runs); err != nil {
			return err
		}
		if err := pc.saveDefects(ctx, tx, b.defects, b.links); err != nil {
			return err
		}
		cur, _ := json.Marshal(b.cursors)
		q := almsql.New(tx)
		if err := q.SaveCursors(ctx, almsql.SaveCursorsParams{IntegrationID: pc.it.ID, Project: pc.p.key(), Cursor: cur}); err != nil {
			return err
		}
		return q.MarkUnitsSynced(ctx, pc.it.ID)
	})
}

func (pc *projCtx) testNames(ctx context.Context, insts []almapi.Entity) (map[string]string, error) {
	names := map[string]string{}
	var ids []string
	seen := map[string]bool{}
	for _, e := range insts {
		if id := e["test-id"]; id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return names, nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = pc.key("test", id)
	}
	if err := pc.s.o.DB.InTenant(ctx, pc.tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		list, err := almsql.New(tx).KnownTestNames(ctx, keys)
		for _, r := range list {
			names[r.TestKey] = r.TestName
		}
		return err
	}); err != nil {
		return nil, err
	}
	var missing []string
	for _, id := range ids {
		if names[pc.key("test", id)] == "" {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		list, err := pc.byIDs(ctx, "tests", missing, []string{"id", "name"})
		if err != nil {
			if s := almapi.StatusOf(err); s == 403 {
				pc.st.warn(pc.p.key() + ": il Test Plan non si legge (403): i test compaiono con il loro id")
				return names, nil
			}
			return nil, err
		}
		for _, e := range list {
			names[pc.key("test", e["id"])] = clip.Runes(strings.TrimSpace(e["name"]), 300)
		}
	}
	return names, nil
}
