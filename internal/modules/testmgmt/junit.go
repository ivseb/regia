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
	"regia/internal/modules/testmgmt/internal/testsql"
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

// junitDuration porta la durata letta dal file nel parametro nullo della query.
func junitDuration(d *int) (*int32, error) {
	if d == nil {
		return nil, nil
	}
	v, err := sqlval.Int32(*d)
	if err != nil {
		return nil, err
	}
	return &v, nil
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
	t, err := s.prepareJUnit(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	fileKey := hex.EncodeToString(sum[:16])

	q := testsql.New(tx)
	setID, err := findOrCreateJUnitCycle(ctx, q, t, actor)
	if err != nil {
		return nil, err
	}
	rep := &JUnitReport{Cycle: CycleRef{ID: setID, Name: t.name, Version: t.version, Environment: t.env, ChangeNumber: t.change, Application: t.app.Title}, Tests: len(results)}
	if err := s.recordJUnitResults(ctx, tx, q, t, actor, setID, fileKey, results, rep); err != nil {
		return nil, err
	}
	if rep.Duplicate {
		// Un file già ricevuto non cambia nulla; la risposta lo dice.
		return rep, nil
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.junit", EntityType: "test_cycle", EntityID: setID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			Created int    `json:"created"`
			Failed  int    `json:"failed"`
			File    string `json:"file"`
			Tests   int    `json:"tests"`
		}{rep.CasesCreated, rep.Failed, fileKey, rep.Tests}); err != nil {
		return nil, err
	}
	return rep, nil
}

// junitTarget è la destinazione già validata dei risultati: applicazione, spazio e nomi del ciclo.
type junitTarget struct {
	sys                        engine.Actor
	app                        *engine.Element
	space                      SpaceInfo
	version, env, change, name string
	lang                       string
}

// prepareJUnit controlla applicazione, nomi e spazio. Chi spinge i risultati crea i casi automatici anche
// senza poter scrivere elementi: sono dati della pipeline, non scelte di una persona.
func (s *Service) prepareJUnit(ctx context.Context, tx pgx.Tx, actor engine.Actor, in JUnitInput) (*junitTarget, error) {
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
	return &junitTarget{sys: sys, app: app, space: space, version: version, env: env, change: change, name: name, lang: lang}, nil
}

// findOrCreateJUnitCycle trova il ciclo automatico, con chiave stabile per applicazione, versione, ambiente, change e nome, o lo crea.
func findOrCreateJUnitCycle(ctx context.Context, q *testsql.Queries, t *junitTarget, actor engine.Actor) (string, error) {
	setKey := truncate("junit:"+t.app.ID+":"+t.version+":"+t.env+":"+t.change+":"+t.name, 300)
	setID, err := q.FindAutomaticCycle(ctx, setKey)
	if errors.Is(err, pgx.ErrNoRows) {
		setID, err = q.InsertAutomaticCycle(ctx, testsql.InsertAutomaticCycleParams{SourceKey: setKey, Name: truncate(t.name, 300), Release: t.version,
			Environment: t.env, ChangeNumber: t.change, ApplicationID: t.app.ID, CreatedBy: sqlval.OptionalString(actor.MemberID)})
		if err == nil {
			err = q.SetCycleURL(ctx, setID)
		}
	}
	return setID, err
}

// junitCaseRef è il caso di test a cui si lega un risultato.
type junitCaseRef struct{ id, key, title string }

// recordJUnitResults registra ogni risultato nel ciclo, creando i casi automatici che mancano nell'applicazione.
func (s *Service) recordJUnitResults(ctx context.Context, tx pgx.Tx, q *testsql.Queries, t *junitTarget, actor engine.Actor, setID, fileKey string, results []JUnitResult, rep *JUnitReport) error {
	// Casi esistenti per identificativo, nell'applicazione.
	keys := make([]string, 0, len(results))
	for _, r := range results {
		keys = append(keys, r.Key)
	}
	found, err := q.KnownAutomationCases(ctx, testsql.KnownAutomationCasesParams{ApplicationID: t.app.ID, Keys: keys})
	if err != nil {
		return err
	}
	known := map[string]junitCaseRef{}
	for _, f := range found {
		known[f.AutomationKey] = junitCaseRef{id: f.ID, key: sqlval.Deref(f.Ref), title: f.Title}
	}
	folders := map[string]string{}
	for i, r := range results {
		cr, ok := known[r.Key]
		if !ok {
			if cr, err = s.createAutomatedCase(ctx, tx, q, t, r, folders); err != nil {
				return err
			}
			known[r.Key] = cr
			rep.CasesCreated++
		}
		if err := recordJUnitRun(ctx, q, t, actor, setID, fileKey, i, r, cr, rep); err != nil {
			return err
		}
	}
	return nil
}

// createAutomatedCase crea il caso automatico di un risultato sconosciuto, nella cartella della sua suite.
func (s *Service) createAutomatedCase(ctx context.Context, tx pgx.Tx, q *testsql.Queries, t *junitTarget, r JUnitResult, folders map[string]string) (junitCaseRef, error) {
	folder, err := s.junitFolder(ctx, tx, t.space, i18n.T(t.lang, "testing.junit.folder", nil), r.Suite, folders)
	if err != nil {
		return junitCaseRef{}, err
	}
	el, err := s.eng.Create(ctx, tx, t.sys, engine.CreateInput{SpaceKey: t.space.Key, TypeKey: CaseType, Title: r.Name, DeferStart: true})
	if err != nil {
		return junitCaseRef{}, err
	}
	if err := q.InsertAutomatedCase(ctx, testsql.InsertAutomatedCaseParams{ElementID: el.ID, FolderID: folder, ApplicationID: t.app.ID, AutomationKey: r.Key}); err != nil {
		return junitCaseRef{}, err
	}
	if err := saveVersion(ctx, tx, el.ID, 1, "", []byte("[]"), ""); err != nil {
		return junitCaseRef{}, err
	}
	if _, err := s.eng.StartProcess(ctx, tx, t.sys, el); err != nil {
		return junitCaseRef{}, err
	}
	return junitCaseRef{id: el.ID, key: el.Key, title: el.Title}, nil
}

// recordJUnitRun pianifica il caso nel ciclo, dove l'esito è quello dell'esecuzione più recente, e ne registra l'esecuzione.
func recordJUnitRun(ctx context.Context, q *testsql.Queries, t *junitTarget, actor engine.Actor, setID, fileKey string, i int, r JUnitResult, cr junitCaseRef, rep *JUnitReport) error {
	at := time.Now()
	if r.At != nil {
		at = *r.At
	}
	itemID, err := q.UpsertJunitItem(ctx, testsql.UpsertJunitItemParams{CycleID: setID, CaseID: cr.id, TestKey: cr.key, TestName: cr.title,
		Status: r.Status, At: at, Position: int32(i + 1)})
	if err != nil {
		return err
	}
	dur, err := junitDuration(r.Duration)
	if err != nil {
		return err
	}
	inserted, err := q.InsertJunitRun(ctx, testsql.InsertJunitRunParams{SourceKey: fmt.Sprintf("junit:%s:%d", fileKey, i), CycleID: setID, ItemID: itemID,
		CaseID: cr.id, TestKey: cr.key, TestName: cr.title, Status: r.Status, At: at, Duration: dur, Environment: t.env,
		MemberID: sqlval.OptionalString(actor.MemberID), Notes: r.Message})
	if err != nil {
		return err
	}
	if inserted == 0 {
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
	return nil
}

// junitSpace sceglie lo spazio dei casi nuovi: quello indicato, poi quello delle impostazioni,
// poi quello dei casi già esistenti dell'applicazione, poi il primo spazio di lavoro con le story.
func (s *Service) junitSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, appID string) (SpaceInfo, error) {
	if strings.TrimSpace(ref) == "" {
		id, err := testsql.New(tx).DefaultJunitSpace(ctx, appID)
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
func (s *Service) junitFolder(ctx context.Context, tx pgx.Tx, space SpaceInfo, rootName, suite string, cache map[string]string) (string, error) {
	q := testsql.New(tx)
	ensure := func(parent *string, name string) (string, error) {
		id, err := q.FindFolderByName(ctx, testsql.FindFolderByNameParams{SpaceID: space.ID, ParentID: parent, Name: name})
		if errors.Is(err, pgx.ErrNoRows) {
			id, err = q.InsertFolderLast(ctx, testsql.InsertFolderLastParams{SpaceID: space.ID, ParentID: parent, Name: name})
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
			return "", err
		}
		cache["\x00"] = root
	}
	if suite == "" {
		return root, nil
	}
	id, err := ensure(&root, truncate(suite, maxFolderLen))
	if err != nil {
		return "", err
	}
	cache[ck] = id
	return id, nil
}
