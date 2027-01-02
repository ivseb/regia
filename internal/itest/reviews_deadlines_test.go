//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// slaEvents conta gli avvisi di scadenza di una persona su un elemento, per evento.
func slaEvents(u *user, key string) map[string]int {
	out := map[string]int{}
	items, _ := u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any)
	for _, i := range items {
		n := i.(map[string]any)
		if p, _ := n["payload"].(map[string]any); n["kind"] == "sla" && n["element_key"] == key {
			ev, _ := p["event"].(string)
			out[ev]++
		}
	}
	return out
}

// Chi compila una valutazione ha un suo termine, diverso da quello del team: il promemoria, l'avviso di ritardo a chi
// compila e, dopo qualche giorno, quello ai ruoli scelti partono una volta sola. Un chiarimento fa ripartire il termine.
func TestReviewCompileDeadline(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("rvd-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Termini", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"dm":      {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"sponsor": {Roles: []string{"viewer"}},
		"arch":    {Roles: []string{"assessor"}, Units: []string{"architecture"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm, arc, rev := demand.Register(eng, ap), architecture.Register(eng), reviews.Register(eng)
	var clock atomic.Int64
	setDay := func(s string) {
		day, _ := time.Parse(time.DateOnly, s)
		clock.Store(day.Add(9 * time.Hour).Unix())
	}
	rev.Now = func() time.Time { return time.Unix(clock.Load(), 0).UTC() }
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Reviews: rev,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, man, sponsor, arch := u("admin"), u("dm"), u("sponsor"), u("arch")
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	sla := func(day string) reviews.SLAReport {
		t.Helper()
		setDay(day)
		var rep reviews.SLAReport
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			var err error
			rep, err = rev.CheckSLATenant(ctx, tx)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return rep
	}

	// Lunedì 1 febbraio 2027: cinque giorni a chi compila, due di ritardo prima di avvisare lo sponsor.
	setDay("2027-02-01")
	typ := "/api/v1/review-config/types/"
	admin.do("PUT", "/api/v1/review-config/templates/q_short/draft", map[string]any{"definition": map[string]any{"name": "Breve",
		"sections": []any{map[string]any{"key": "g", "title": "Generale", "questions": []any{
			map[string]any{"key": "why", "label": "Perché?", "type": "text", "required": true}}}}}}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/templates/q_short/publish", map[string]any{}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/types", map[string]any{"key": "short", "name": "Breve", "team": "Architetture",
		"scope": "request", "template_key": "q_short", "sla_days": 3, "compile_days": 400}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/review-config/types", map[string]any{"key": "short", "name": "Breve", "team": "Architetture",
		"scope": "request", "template_key": "q_short", "sla_days": 3, "compile_days": 5, "watch_days": 2, "watch_roles": []any{"sponsor"}}, http.StatusCreated)
	admin.do("PATCH", typ+"short", map[string]any{"watch_roles": []any{"nessuno_cosi"}}, http.StatusUnprocessableEntity)
	br := man.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Con un termine", "sponsor_id": sponsor.member}, http.StatusCreated)
	rv := man.do("POST", "/api/v1/elements/"+br["key"].(string)+"/reviews", map[string]any{"type": "short"}, http.StatusCreated)
	id, key := obj(rv["element"])["id"].(string), obj(rv["element"])["key"].(string)
	info := func() map[string]any { return obj(man.do("GET", "/api/v1/reviews/"+key, nil, http.StatusOK)["review"]) }
	if got := info()["due_on"]; got != "2027-02-08" {
		t.Fatalf("termine di chi compila: %v", got)
	}

	if r := sla("2027-02-04"); r.Reminders != 0 {
		t.Fatalf("sollecito troppo presto: %+v", r)
	}
	if r := sla("2027-02-05"); r.Reminders != 1 || slaEvents(man, key)["compile_reminder"] != 1 {
		t.Fatalf("sollecito il giorno lavorativo prima: %+v %v", r, slaEvents(man, key))
	}
	if r := sla("2027-02-09"); r.Overdue != 1 || r.Escalations != 0 || slaEvents(man, key)["compile_overdue"] != 1 {
		t.Fatalf("ritardo di chi compila: %+v %v", r, slaEvents(man, key))
	}
	if info()["late_days"] != 1.0 {
		t.Fatalf("giorni di ritardo di chi compila: %v", info())
	}
	if r := sla("2027-02-10"); r.Escalations != 1 || slaEvents(sponsor, key)["watch"] != 1 {
		t.Fatalf("avviso a chi è stato scelto: %+v %v", r, slaEvents(sponsor, key))
	}
	if r := sla("2027-02-12"); r != (reviews.SLAReport{}) {
		t.Fatalf("avvisi ripetuti: %+v", r)
	}

	// Inviata: da qui corre il termine del team, tre giorni. Il chiarimento rimette la palla a chi compila.
	man.do("PUT", "/api/v1/reviews/"+key+"/answers", map[string]any{"answers": map[string]any{"why": "Serve"}}, http.StatusOK)
	move := func(u *user, to string) {
		t.Helper()
		u.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to, "comment": "Manca un dato"}, http.StatusOK)
	}
	move(man, "Inviata al team")
	if got := info()["due_on"]; got != "2027-02-17" {
		t.Fatalf("termine del team: %v", got)
	}
	move(arch, "In esame")
	move(arch, "Chiarimenti")
	if got := info(); got["due_on"] != "2027-02-19" || got["paused"] == true {
		t.Fatalf("il chiarimento dà un termine nuovo a chi compila: %v", got)
	}
	if r := sla("2027-02-22"); r.Overdue != 1 {
		t.Fatalf("il secondo giro ha i suoi avvisi: %+v", r)
	}

	// Tolto il termine, le valutazioni nuove non ne hanno.
	admin.do("PATCH", typ+"short", map[string]any{"compile_days": 0, "watch_days": 0}, http.StatusOK)
	other := man.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Senza termine", "sponsor_id": sponsor.member}, http.StatusCreated)
	rv = man.do("POST", "/api/v1/elements/"+other["key"].(string)+"/reviews", map[string]any{"type": "short"}, http.StatusCreated)
	if got := obj(rv["review"])["due_on"]; got != nil {
		t.Fatalf("senza termine non c'è scadenza: %v", got)
	}
}
