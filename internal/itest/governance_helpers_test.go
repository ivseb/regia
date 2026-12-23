//go:build devtools

// Ambienti e aiuti per le prove di comitati, agenda e scorecard di governance.

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/governance"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

type comitatiEnv struct {
	e                        *sgEnv
	admin, dm, pmo, spo, seg *user
	mem                      *user
	bodyID, chair            string
	list                     func(v any) []any
	obj                      func(v any) map[string]any
	toApproval               func(title string, highK int64) (string, string)
	steps                    func(key string) []any
	auditCount               func(action string) int
}

func newComitatiEnv(t *testing.T, prefix string) *comitatiEnv {
	c := &comitatiEnv{e: newSGEnv(t, prefix)}
	e := c.e
	c.admin = login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	c.dm = e.member("demandmanager", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Demand management"}})
	c.pmo = e.member("pmo", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"PMO"}})
	c.spo = e.member("sponsor", tenant.MemberInput{Roles: []string{"viewer"}})
	c.seg = e.member("segretario", tenant.MemberInput{Roles: []string{"viewer"}})
	c.mem = e.member("consigliere", tenant.MemberInput{Roles: []string{"viewer"}})
	c.list = func(v any) []any { l, _ := v.([]any); return l }
	c.obj = func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	body := c.obj(c.list(c.admin.do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"])[0])
	c.bodyID, c.chair = body["id"].(string), body["chair_id"].(string)
	c.admin.do("PATCH", "/api/v1/governance/bodies/"+c.bodyID, map[string]any{"name": "Comitato investimenti", "kind": "investment_committee",
		"chair_id": c.chair, "secretary_id": c.seg.member, "quorum": 1,
		"members": []any{map[string]any{"member_id": c.mem.member}, map[string]any{"member_id": c.seg.member, "voting": false}}}, http.StatusOK)
	c.toApproval = func(title string, highK int64) (string, string) {
		r := c.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": c.spo.member,
			"estimate_low_cents": highK * 80_000, "estimate_high_cents": highK * 100_000}, http.StatusCreated)
		id := r["id"].(string)
		c.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
		budgetApprovato(t, id)
		for _, to := range []string{"Triage", "Valutazione", "Prioritizzazione", "Approvazione"} {
			c.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
		}
		return id, r["key"].(string)
	}
	c.steps = func(key string) []any {
		return c.obj(c.list(c.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"])[0])["steps"].([]any)
	}
	c.auditCount = func(action string) int {
		var n int
		if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = $2`, e.tenantID, action).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	return c
}

// toCommittee: sponsor e PMO approvano, la richiesta aspetta il comitato.
func (c *comitatiEnv) toCommittee(key string) {
	sp := c.steps(key)
	c.spo.do("POST", "/api/v1/approvals/steps/"+c.obj(sp[0])["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	c.pmo.do("POST", "/api/v1/approvals/steps/"+c.obj(sp[1])["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
}

// heldMeeting: una seduta del comitato con la richiesta all'ordine del giorno, svolta e con il quorum.
func (c *comitatiEnv) heldMeeting(t *testing.T, when string) string {
	mt := c.seg.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": c.bodyID, "scheduled_at": when}, http.StatusCreated)
	mid := mt["id"].(string)
	c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/status", map[string]any{"status": "held"}, http.StatusOK)
	c.seg.do("PUT", "/api/v1/governance/meetings/"+mid+"/attendance", map[string]any{"attendance": []any{
		map[string]any{"member_id": c.mem.member, "present": true}}}, http.StatusOK)
	return mid
}

// agendaEnv: il comitato del banco di prova reso prenotabile.
type agendaEnv struct {
	*comitatiEnv
}

func newAgendaEnv(t *testing.T, prefix string) *agendaEnv {
	a := &agendaEnv{comitatiEnv: newComitatiEnv(t, prefix)}
	a.admin.do("PATCH", "/api/v1/governance/bodies/"+a.bodyID, map[string]any{"name": "Design Authority", "kind": "architecture_board",
		"chair_id": a.chair, "secretary_id": a.seg.member, "quorum": 1, "bookable": true, "slot_minutes": 20, "outcome_days": 7,
		"members": []any{map[string]any{"member_id": a.mem.member}, map[string]any{"member_id": a.seg.member, "voting": false}}}, http.StatusOK)
	return a
}

func (a *agendaEnv) setBookable(on bool) {
	a.admin.do("PATCH", "/api/v1/governance/bodies/"+a.bodyID, map[string]any{"name": "Design Authority", "kind": "architecture_board",
		"chair_id": a.chair, "secretary_id": a.seg.member, "quorum": 1, "bookable": on,
		"members": []any{map[string]any{"member_id": a.mem.member}, map[string]any{"member_id": a.seg.member, "voting": false}}}, http.StatusOK)
}

func (a *agendaEnv) body() map[string]any {
	for _, b := range a.list(a.admin.do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"]) {
		if a.obj(b)["id"] == a.bodyID {
			return a.obj(b)
		}
	}
	return nil
}

// request apre una richiesta di demand (chi la apre ne è il segnalatore e la può portare all'organo).
func (a *agendaEnv) request(title string) (id, key string) {
	r := a.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": a.spo.member,
		"estimate_low_cents": 8_000_000, "estimate_high_cents": 10_000_000}, http.StatusCreated)
	return r["id"].(string), r["key"].(string)
}

func (a *agendaEnv) publish() []string {
	res := a.seg.do("POST", "/api/v1/governance/bodies/"+a.bodyID+"/slots", map[string]any{"from": "2027-01-01", "weeks": 3, "weekday": 2,
		"time": "10:00", "duration": 120, "capacity": 2, "location": "Sala Torino"}, http.StatusCreated)
	var ids []string
	for _, s := range a.list(res["created"]) {
		ids = append(ids, a.obj(s)["meeting_id"].(string))
	}
	return ids
}

// uploadAttachment scrive direttamente la riga di un allegato dell'elemento: il banco di prova non ha l'archivio
// dei file; la prenotazione ne usa solo l'identificativo.
func (a *agendaEnv) uploadAttachment(elementID, name, _ string) string {
	var id string
	if err := testDB.Owner.QueryRow(context.Background(), `insert into attachments (tenant_id, element_id, name, mime_type, size_bytes, sha256, storage_key)
		values ($1, $2, $3, 'text/plain', 21, '\x00'::bytea, 'prova/'||gen_random_uuid()) returning id::text`, a.e.tenantID, elementID, name).Scan(&id); err != nil {
		a.e.t.Fatal(err)
	}
	return id
}

func (a *agendaEnv) today() string {
	var d string
	if err := testDB.Owner.QueryRow(context.Background(), `select to_char((now() at time zone 'Europe/Rome')::date + 10, 'YYYY-MM-DD')`).Scan(&d); err != nil {
		a.e.t.Fatal(err)
	}
	return d
}

func (a *agendaEnv) events(event string) int {
	var n int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from notifications where tenant_id = $1 and kind = 'meeting' and payload->>'event' = $2`,
		a.e.tenantID, event).Scan(&n); err != nil {
		a.e.t.Fatal(err)
	}
	return n
}

func (a *agendaEnv) itemKeys(mid string) []string {
	var keys []string
	for _, it := range a.list(a.seg.do("GET", "/api/v1/governance/meetings/"+mid, nil, http.StatusOK)["items"]) {
		keys = append(keys, a.obj(it)["key"].(string))
	}
	return keys
}

// windowAt: l'id della n-esima finestra (0 = la prima) dell'organo.
func (a *agendaEnv) windowAt(n int) string {
	var id string
	if err := testDB.Owner.QueryRow(context.Background(), `select id::text from meetings where tenant_id = $1 and body_id = $2 and capacity is not null
		order by scheduled_at offset $3 limit 1`, a.e.tenantID, a.bodyID, n).Scan(&id); err != nil {
		a.e.t.Fatal(err)
	}
	return id
}

// assertFacts legge i fatti dell'elemento come le regole: la data promessa (vuota = nessuna) e il ritardo.
func (a *agendaEnv) assertFacts(t *testing.T, elementID, due string, late bool) {
	t.Helper()
	eng := engine.New()
	governance.New(eng, nil)
	var facts engine.Facts
	err := testDB.InTenant(context.Background(), a.e.tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		el, err := eng.Get(context.Background(), tx, engine.Actor{Permissions: []string{"*"}}, elementID)
		if err != nil {
			return err
		}
		facts, err = eng.ElementFacts(context.Background(), tx, el)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	gotLate, _ := facts[governance.FactOutcomeLate]
	if len(gotLate) != 1 || gotLate[0] != late {
		t.Fatalf("fatto %s: %v (atteso %v)", governance.FactOutcomeLate, gotLate, late)
	}
	gotDue := facts[governance.FactOutcomeDue]
	if due != "" && (len(gotDue) != 1 || gotDue[0] != due) {
		t.Fatalf("fatto %s: %v (atteso %s)", governance.FactOutcomeDue, gotDue, due)
	}
	if due == "" && !late && len(gotDue) != 0 {
		t.Fatalf("fatto %s dopo la consegna: %v", governance.FactOutcomeDue, gotDue)
	}
}

// sgEnv è un tenant con demand, architettura e portafoglio, servito via HTTP.
type sgEnv struct {
	t        *testing.T
	slug     string
	tenantID string
	srv      *httptest.Server
}

func newSGEnv(t *testing.T, prefix string) *sgEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Portafoglio " + prefix, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, portfolio.Provision},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Il provisioning è idempotente: ripeterlo non crea una seconda scorecard.
	if err := tenant.Provision(ctx, d, slug, []tenant.Provisioner{demand.Provision, architecture.Provision, portfolio.Provision}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Report: report.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	return &sgEnv{t: t, slug: slug, tenantID: ten.TenantID, srv: srv}
}

func (e *sgEnv) member(name string, in tenant.MemberInput) *user {
	e.t.Helper()
	in.TenantSlug, in.Email, in.Name, in.Password = e.slug, name+"@"+e.slug+".test", name, testPassword
	if _, err := tenant.AddMember(context.Background(), testDB, in); err != nil {
		e.t.Fatal(err)
	}
	return login(e.t, e.srv.URL, in.Email, testPassword)
}
