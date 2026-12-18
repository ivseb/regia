package testmgmt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Test automatici da JUnit XML (il formato comune di Java, JavaScript, Python, .NET…): ogni
// <testcase> diventa un caso di test automatico (identificativo «classname.name», unico per
// applicazione, creato la prima volta) e un'esecuzione nel ciclo automatico dell'applicazione,
// della versione, dell'ambiente e del change. Lo stesso file rimandato non duplica nulla.

const maxJUnitCases = 5000

type junitMsg struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Text    string `xml:",chardata"`
}

type junitCase struct {
	Name      string    `xml:"name,attr"`
	Classname string    `xml:"classname,attr"`
	Time      string    `xml:"time,attr"`
	Failure   *junitMsg `xml:"failure"`
	Error     *junitMsg `xml:"error"`
	Skipped   *junitMsg `xml:"skipped"`
}

type junitSuite struct {
	XMLName   xml.Name
	Name      string       `xml:"name,attr"`
	Timestamp string       `xml:"timestamp,attr"`
	Suites    []junitSuite `xml:"testsuite"`
	Cases     []junitCase  `xml:"testcase"`
}

// JUnitResult è un test letto dal file.
type JUnitResult struct {
	Key      string
	Name     string
	Suite    string
	Status   string // passed, failed, na
	Message  string
	Duration *int
	At       *time.Time
}

// ParseJUnit legge un file JUnit XML (radice <testsuites> o <testsuite>, anche annidate).
func ParseJUnit(raw []byte) ([]JUnitResult, error) {
	var root junitSuite
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = false
	if err := dec.Decode(&root); err != nil {
		return nil, engine.InvalidCode("validation.testing.junit", "body", "il file non è un JUnit XML leggibile: %v", err)
	}
	if root.XMLName.Local != "testsuites" && root.XMLName.Local != "testsuite" {
		return nil, engine.InvalidCode("validation.testing.junit", "body", "la radice deve essere <testsuites> o <testsuite>")
	}
	out := []JUnitResult{}
	var walk func(s junitSuite, ts *time.Time)
	walk = func(s junitSuite, ts *time.Time) {
		if t := parseJUnitTime(s.Timestamp); t != nil {
			ts = t
		}
		for _, c := range s.Cases {
			name := strings.TrimSpace(c.Name)
			if name == "" {
				continue
			}
			cls := strings.TrimSpace(c.Classname)
			if cls == "" {
				cls = strings.TrimSpace(s.Name)
			}
			key := name
			if cls != "" {
				key = cls + "." + name
			}
			r := JUnitResult{Key: truncate(key, 500), Name: truncate(name, 500), Suite: truncate(strings.TrimSpace(s.Name), 200), Status: "passed", At: ts}
			switch {
			case c.Failure != nil:
				r.Status, r.Message = "failed", junitText(c.Failure)
			case c.Error != nil:
				r.Status, r.Message = "failed", junitText(c.Error)
			case c.Skipped != nil:
				r.Status, r.Message = "na", junitText(c.Skipped)
			}
			if f, err := strconv.ParseFloat(strings.TrimSpace(c.Time), 64); err == nil && f >= 0 {
				d := int(f + 0.5)
				r.Duration = &d
			}
			out = append(out, r)
		}
		for _, sub := range s.Suites {
			walk(sub, ts)
		}
	}
	walk(root, nil)
	if len(out) == 0 {
		return nil, engine.InvalidCode("validation.testing.junit_empty", "body", "il file non contiene test")
	}
	if len(out) > maxJUnitCases {
		return nil, engine.InvalidCode("validation.testing.junit_too_many", "body", "al massimo 5000 test per file: dividi il file")
	}
	return out, nil
}

func junitText(m *junitMsg) string {
	parts := []string{}
	for _, s := range []string{m.Type, m.Message, strings.TrimSpace(m.Text)} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	return truncate(strings.Join(parts, "\n"), 4000)
}

func parseJUnitTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, f := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04:05.000"} {
		if t, err := time.Parse(f, s); err == nil {
			return &t
		}
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	for len(string(r)) > n {
		r = r[:len(r)-1]
	}
	return string(r)
}

// JUnitInput dice dove vanno i risultati.
type JUnitInput struct {
	Application string
	Version     string
	Environment string
	Change      string
	Cycle       string // nome del ciclo; predefinito «Automatici · versione · ambiente»
	Space       string // spazio dei casi nuovi
}

// JUnitReport è l'esito dell'import.
type JUnitReport struct {
	Cycle        CycleRef `json:"cycle"`
	Tests        int      `json:"tests"`
	Passed       int      `json:"passed"`
	Failed       int      `json:"failed"`
	Skipped      int      `json:"skipped"`
	CasesCreated int      `json:"cases_created"`
	Duplicate    bool     `json:"duplicate"` // file già ricevuto: nulla di nuovo
}

// CanPushJUnit: la pipeline (devsecops.write) o chi esegue i test.
func CanPushJUnit(a engine.Actor) bool {
	return a.Has(rbac.DevsecopsWrite) || a.Has(PermExecute)
}

// ImportJUnit registra i risultati di un file JUnit XML.
func (s *Service) ImportJUnit(ctx context.Context, tx pgx.Tx, actor engine.Actor, in JUnitInput, raw []byte) (*JUnitReport, error) {
	if !CanPushJUnit(actor) {
		return nil, engine.ErrForbidden
	}
	if err := requireReady(ctx, tx); err != nil {
		return nil, err
	}
	results, err := ParseJUnit(raw)
	if err != nil {
		return nil, err
	}
	// Chi spinge i risultati crea i casi automatici anche senza poter scrivere elementi: sono
	// dati della pipeline, non scelte di una persona.
	sys := engine.Actor{AccountID: actor.AccountID, MemberID: actor.MemberID, IP: actor.IP,
		Permissions: []string{rbac.ElementRead, rbac.ElementWrite, PermWrite, PermExecute}}
	if strings.TrimSpace(in.Application) == "" {
		return nil, engine.Required("application", "indica l'applicazione (codice, chiave o id)")
	}
	app, err := s.appOf(ctx, tx, sys, in.Application)
	if err != nil {
		return nil, err
	}
	version, env := strings.TrimSpace(in.Version), strings.TrimSpace(in.Environment)
	change := strings.ToUpper(strings.TrimSpace(in.Change))
	name := strings.TrimSpace(in.Cycle)
	lang := i18n.Lang(ctx)
	if name == "" {
		parts := []string{i18n.T(lang, "testing.junit.cycle", nil)}
		for _, p := range []string{version, env} {
			if p != "" {
				parts = append(parts, p)
			}
		}
		name = strings.Join(parts, " · ")
	}
	for f, v := range map[string]string{"version": version, "environment": env, "change": change} {
		if len(v) > 120 {
			return nil, engine.TooLong(f, 120, "valore troppo lungo")
		}
	}
	if len(name) > 300 {
		return nil, engine.TooLong("cycle", 300, "nome del ciclo troppo lungo")
	}
	space, err := s.junitSpace(ctx, tx, sys, in.Space, app.ID)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	fileKey := hex.EncodeToString(sum[:16])

	// Ciclo automatico: chiave stabile per applicazione, versione, ambiente, change e nome.
	setKey := truncate("junit:"+app.ID+":"+version+":"+env+":"+change+":"+name, 300)
	var setID string
	err = tx.QueryRow(ctx, `select id from test_sets where origin = 'native' and source_key = $1`, setKey).Scan(&setID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `insert into test_sets (tenant_id, id, origin, source_key, name, status, release, environment, change_number,
				application_element_id, automated, created_by, starts_on)
			values (app_tenant(), gen_random_uuid(), 'native', $1, $2, 'open', $3, $4, $5, $6, true, $7, current_date) returning id`,
			setKey, truncate(name, 300), version, env, change, app.ID, sqlval.Nullable(actor.MemberID)).Scan(&setID)
		if err == nil {
			_, err = tx.Exec(ctx, `update test_sets set url = '/test/cycles/' || id where id = $1`, setID)
		}
	}
	if err != nil {
		return nil, err
	}
	rep := &JUnitReport{Cycle: CycleRef{ID: setID, Name: name, Version: version, Environment: env, ChangeNumber: change, Application: app.Title}, Tests: len(results)}

	// Casi esistenti per identificativo, nell'applicazione.
	keys := make([]string, 0, len(results))
	for _, r := range results {
		keys = append(keys, r.Key)
	}
	rows, err := tx.Query(ctx, `select x.automation_key, e.id, e.ref, e.title from ext_test_case x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where x.application_id = $1 and x.automation_key = any($2)`, app.ID, keys)
	if err != nil {
		return nil, err
	}
	type caseRef struct{ id, key, title string }
	known := map[string]caseRef{}
	var k string
	var c caseRef
	if _, err := pgx.ForEachRow(rows, []any{&k, &c.id, &c.key, &c.title}, func() error { known[k] = c; return nil }); err != nil {
		return nil, err
	}
	folders := map[string]string{}
	for i, r := range results {
		cr, ok := known[r.Key]
		if !ok {
			folder, err := s.junitFolder(ctx, tx, space, i18n.T(lang, "testing.junit.folder", nil), r.Suite, folders)
			if err != nil {
				return nil, err
			}
			el, err := s.eng.Create(ctx, tx, sys, engine.CreateInput{SpaceKey: space.Key, TypeKey: CaseType, Title: r.Name, DeferStart: true})
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `insert into ext_test_case (tenant_id, element_id, folder_id, application_id, kind, automation_key)
				values (app_tenant(), $1, $2, $3, 'automated', $4)`, el.ID, folder, app.ID, r.Key); err != nil {
				return nil, err
			}
			if err := saveVersion(ctx, tx, el.ID, 1, "", []byte("[]"), ""); err != nil {
				return nil, err
			}
			if _, err := s.eng.StartProcess(ctx, tx, sys, el); err != nil {
				return nil, err
			}
			cr = caseRef{id: el.ID, key: el.Key, title: el.Title}
			known[r.Key] = cr
			rep.CasesCreated++
		}
		at := time.Now()
		if r.At != nil {
			at = *r.At
		}
		// Caso pianificato nel ciclo: l'esito è quello dell'esecuzione più recente.
		var itemID string
		if err := tx.QueryRow(ctx, `insert into test_set_items (tenant_id, id, test_set_id, source_key, test_case_id, test_key, test_name, status, raw_status, last_run_at, position)
			values (app_tenant(), gen_random_uuid(), $1, $2::text, $2::uuid, $3, left($4, 300), $5, $5, $6, $7)
			on conflict (tenant_id, test_set_id, source_key) do update set
				status = case when test_set_items.last_run_at is null or excluded.last_run_at >= test_set_items.last_run_at then excluded.status else test_set_items.status end,
				raw_status = case when test_set_items.last_run_at is null or excluded.last_run_at >= test_set_items.last_run_at then excluded.raw_status else test_set_items.raw_status end,
				last_run_at = greatest(test_set_items.last_run_at, excluded.last_run_at), updated_at = now()
			returning id`, setID, cr.id, cr.key, cr.title, r.Status, at, i+1).Scan(&itemID); err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `insert into test_runs (tenant_id, id, origin, source_key, test_set_id, item_id, test_case_id, case_version, test_key, name,
				status, raw_status, executed_at, started_at, completed_at, duration_seconds, environment, tester_member_id, notes)
			values (app_tenant(), gen_random_uuid(), 'native', $1, $2, $3, $4, 1, $5, left($6, 300), $7, $7, $8, $8, now(), $9, $10, $11, $12)
			on conflict (tenant_id, origin, source_key) do nothing`,
			fmt.Sprintf("junit:%s:%d", fileKey, i), setID, itemID, cr.id, cr.key, cr.title, r.Status, at, r.Duration, env, sqlval.Nullable(actor.MemberID), r.Message)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			rep.Duplicate = true
		}
		switch r.Status {
		case "passed":
			rep.Passed++
		case "failed":
			rep.Failed++
		default:
			rep.Skipped++
		}
	}
	if rep.Duplicate {
		// Un file già ricevuto non cambia nulla; la risposta lo dice.
		return rep, nil
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.junit", EntityType: "test_cycle", EntityID: setID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"tests": rep.Tests, "failed": rep.Failed, "created": rep.CasesCreated, "file": fileKey}}); err != nil {
		return nil, err
	}
	return rep, nil
}

// junitSpace sceglie lo spazio dei casi nuovi: quello indicato, poi quello delle impostazioni,
// poi quello dei casi già esistenti dell'applicazione, poi il primo spazio di lavoro con le story.
func (s *Service) junitSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, appID string) (SpaceInfo, error) {
	if strings.TrimSpace(ref) == "" {
		var id *string
		err := tx.QueryRow(ctx, `select coalesce(
				(select junit_space_id from testing_settings),
				(select e.space_id from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
				 where x.application_id = $1 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) group by e.space_id order by count(*) desc limit 1),
				(select sp.id from spaces sp join space_types st on st.tenant_id = sp.tenant_id and st.space_id = sp.id
				 join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
				 where t.key = 'story' and sp.kind = 'project' and not sp.archived order by sp.created_at limit 1))::text`, appID).Scan(&id)
		if err != nil {
			return SpaceInfo{}, err
		}
		if id == nil {
			return SpaceInfo{}, engine.InvalidCode("validation.testing.junit_space", "space", "non c'è uno spazio di lavoro per i casi automatici: indicalo")
		}
		ref = *id
	}
	sp, _, err := s.spaceOf(ctx, tx, actor, ref)
	if err != nil {
		return sp, err
	}
	return sp, ensureCaseType(ctx, tx, sp.ID)
}

// junitFolder: «Automatici / <suite>» nello spazio, creata se manca.
func (s *Service) junitFolder(ctx context.Context, tx pgx.Tx, space SpaceInfo, rootName, suite string, cache map[string]string) (any, error) {
	ensure := func(parent *string, name string) (string, error) {
		var id string
		err := tx.QueryRow(ctx, `select id from test_folders where space_id = $1 and parent_id is not distinct from $2 and lower(name) = lower($3)`,
			space.ID, parent, name).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `insert into test_folders (tenant_id, space_id, parent_id, name, position) values (app_tenant(), $1, $2, $3,
				(select coalesce(max(position) + 1, 0) from test_folders where space_id = $1 and parent_id is not distinct from $2)) returning id`,
				space.ID, parent, name).Scan(&id)
		}
		return id, err
	}
	suite = strings.ReplaceAll(strings.TrimSpace(suite), "/", "-")
	ck := "\x00" + suite
	if id, ok := cache[ck]; ok {
		return id, nil
	}
	root, ok := cache["\x00"]
	if !ok {
		var err error
		if root, err = ensure(nil, rootName); err != nil {
			return nil, err
		}
		cache["\x00"] = root
	}
	if suite == "" {
		return root, nil
	}
	id, err := ensure(&root, truncate(suite, maxFolderLen))
	if err != nil {
		return nil, err
	}
	cache[ck] = id
	return id, nil
}
