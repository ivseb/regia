//go:build devtools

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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Ambiente di prova e blocchi per fase dei dati: la prova copia i blocchi
// dei dati della richiesta (type_data_locks) e il modo dei predefiniti (type_lock_settings); il confronto
// li mostra dato per dato; la promozione del tipo li porta nel principale, non solo il «modificabile fino
// a» dei campi personalizzati.
// sandboxLocksEnv: un'organizzazione con il modulo della domanda, l'amministratore e le letture dei blocchi.
type sandboxLocksEnv struct {
	tenantID string
	adm      *user
	locks    func(tenantID string) map[string]string
	mode     func(tenantID string) string
}

func newTestLocksEnv(t *testing.T, prefix string) *sandboxLocksEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000"), ".", "")
	cr, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Prova blocchi", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	t.Cleanup(srv.Close)
	adm := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	locks := func(tenantID string) map[string]string {
		rows, err := d.Owner.Query(ctx, `select l.data_key, l.editable_until from type_data_locks l
			join element_types t on t.tenant_id = l.tenant_id and t.id = l.type_id and t.key = 'business_request' where l.tenant_id = $1`, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]string{}
		for rows.Next() {
			var k, u string
			if err := rows.Scan(&k, &u); err != nil {
				t.Fatal(err)
			}
			out[k] = u
		}
		return out
	}
	mode := func(tenantID string) string {
		var m string
		_ = d.Owner.QueryRow(ctx, `select s.mode from type_lock_settings s join element_types t on t.tenant_id = s.tenant_id and t.id = s.type_id
			and t.key = 'business_request' where s.tenant_id = $1`, tenantID).Scan(&m)
		return m
	}
	return &sandboxLocksEnv{tenantID: cr.TenantID, adm: adm, locks: locks, mode: mode}
}

func TestDataBlocksSandbox(t *testing.T) {
	pe := newTestLocksEnv(t, "provab")
	adm, locks, mode := pe.adm, pe.locks, pe.mode
	cr := struct{ TenantID string }{pe.tenantID}
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// Nel principale i blocchi sono configurati (il primo cambiamento fissa anche i predefiniti del modulo):
	// la stima massima fino a Valutazione, il driver fino a Prioritizzazione.
	adm.do("PUT", "/api/v1/types/business_request/locks/estimate_max", map[string]any{"until": "Valutazione"}, http.StatusOK)
	adm.do("PUT", "/api/v1/types/business_request/locks/driver", map[string]any{"until": "Prioritizzazione"}, http.StatusOK)
	// Chi corregge un dato bloccato fa parte della configurazione come il blocco.
	correct := func(k string, roles ...string) {
		adm.do("PUT", "/api/v1/types/business_request/locks/"+k+"/correction", map[string]any{"roles": roles}, http.StatusOK)
	}
	correct("estimate_max", "pmo")
	main0 := locks(cr.TenantID)
	if mode(cr.TenantID) != "configured" || main0["estimate_max"] != "Valutazione" || main0["driver"] != "Prioritizzazione" {
		t.Fatalf("blocchi del principale: %s %v", mode(cr.TenantID), main0)
	}

	// La prova li copia, e il confronto parte vuoto.
	adm.do("POST", "/api/v1/sandbox", nil, http.StatusCreated)
	sbxID := obj(adm.do("GET", "/api/v1/sandbox", nil, http.StatusOK)["linked"])["tenant_id"].(string)
	if l := locks(sbxID); mode(sbxID) != "configured" || len(l) != len(main0) || l["estimate_max"] != "Valutazione" || l["driver"] != "Prioritizzazione" {
		t.Fatalf("blocchi copiati nella prova: %s %v", mode(sbxID), l)
	}
	if diff := adm.do("GET", "/api/v1/sandbox/diff", nil, http.StatusOK); len(list(diff["items"])) != 0 {
		t.Fatalf("differenze iniziali: %v", diff["items"])
	}

	// Nella prova: la stima massima si blocca prima, il driver non si blocca più, l'obbligo normativo sì.
	adm.do("POST", "/api/v1/me/tenant", map[string]any{"tenant_id": sbxID}, http.StatusOK)
	adm.do("PUT", "/api/v1/types/business_request/locks/estimate_max", map[string]any{"until": "Triage"}, http.StatusOK)
	adm.do("PUT", "/api/v1/types/business_request/locks/driver", map[string]any{"until": ""}, http.StatusOK)
	adm.do("PUT", "/api/v1/types/business_request/locks/mandatory", map[string]any{"until": "Valutazione"}, http.StatusOK)
	correct("estimate_max", "pmo", "demand_manager")
	adm.do("POST", "/api/v1/me/tenant", map[string]any{"tenant_id": cr.TenantID}, http.StatusOK)
	if l := locks(cr.TenantID); len(l) != len(main0) || l["estimate_max"] != "Valutazione" || l["mandatory"] != main0["mandatory"] {
		t.Fatalf("il principale non deve cambiare prima della promozione: %v", l)
	}

	// Il confronto mostra il tipo cambiato, un dato per riga.
	diff := adm.do("GET", "/api/v1/sandbox/diff", nil, http.StatusOK)
	items := list(diff["items"])
	if len(items) != 1 || obj(items[0])["kind"] != "type" || obj(items[0])["key"] != "business_request" {
		t.Fatalf("differenze: %v", items)
	}
	got := map[string][2]any{}
	fix := map[string][2]any{}
	for _, c := range list(obj(items[0])["changes"]) {
		if o := obj(c); o["attr"] == "data_locks" {
			got[o["sub"].(string)] = [2]any{o["before"], o["after"]}
		} else if o["attr"] == "lock_corrections" {
			fix[o["sub"].(string)] = [2]any{o["before"], o["after"]}
		}
	}
	if len(got) != 3 || got["estimate_max"] != [2]any{"Valutazione", "Triage"} || got["driver"] != [2]any{"Prioritizzazione", nil} ||
		got["mandatory"] != [2]any{main0["mandatory"], "Valutazione"} {
		t.Fatalf("righe dei blocchi nel confronto: %v", got)
	}
	if len(fix) != 1 || fix["estimate_max"] != [2]any{"pmo", "demand_manager,pmo"} {
		t.Fatalf("righe delle correzioni nel confronto: %v", fix)
	}

	// La promozione del tipo porta i blocchi nel principale.
	adm.do("POST", "/api/v1/sandbox/promote", map[string]any{"items": []any{map[string]any{"kind": "type", "key": "business_request"}}}, http.StatusOK)
	if l := locks(cr.TenantID); mode(cr.TenantID) != "configured" || len(l) != len(main0)-1 || l["estimate_max"] != "Triage" || l["mandatory"] != "Valutazione" || l["driver"] != "" {
		t.Fatalf("blocchi promossi: %s %v", mode(cr.TenantID), l)
	}
	// Valgono davvero: la scheda di una richiesta li vede.
	tl := adm.do("GET", "/api/v1/types/business_request/locks", nil, http.StatusOK)
	until := map[string]any{}
	for _, it := range list(tl["items"]) {
		until[obj(it)["key"].(string)] = obj(it)["until"]
	}
	for _, it := range list(tl["items"]) {
		if m := obj(it); m["key"] == "estimate_max" && len(list(m["correct_by"])) != 2 {
			t.Fatalf("correzione promossa: %v", m)
		}
	}
	if until["estimate_max"] != "Triage" || until["driver"] != "" || until["mandatory"] != "Valutazione" {
		t.Fatalf("blocchi in vigore nel principale: %v", until)
	}
	if diff := adm.do("GET", "/api/v1/sandbox/diff", nil, http.StatusOK); len(list(diff["items"])) != 0 {
		t.Fatalf("dopo la promozione non resta niente: %v", diff["items"])
	}
}

// Un'organizzazione senza configurazione dei blocchi usa i predefiniti del modulo: il confronto parte da
// quelli (non da «sempre modificabile») e mostra solo il dato cambiato nella prova e il modo.
func TestDefaultBlocksSandbox(t *testing.T) {
	pe := newTestLocksEnv(t, "provad")
	adm := pe.adm
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	if pe.mode(pe.tenantID) != "" || len(pe.locks(pe.tenantID)) != 0 {
		t.Fatal("l'organizzazione nuova non ha blocchi configurati")
	}
	adm.do("POST", "/api/v1/sandbox", nil, http.StatusCreated)
	sbxID := obj(adm.do("GET", "/api/v1/sandbox", nil, http.StatusOK)["linked"])["tenant_id"].(string)
	if diff := adm.do("GET", "/api/v1/sandbox/diff", nil, http.StatusOK); len(list(diff["items"])) != 0 {
		t.Fatalf("differenze iniziali: %v", diff["items"])
	}
	adm.do("POST", "/api/v1/me/tenant", map[string]any{"tenant_id": sbxID}, http.StatusOK)
	adm.do("PUT", "/api/v1/types/business_request/locks/estimate_max", map[string]any{"until": "Triage"}, http.StatusOK)
	adm.do("POST", "/api/v1/me/tenant", map[string]any{"tenant_id": pe.tenantID}, http.StatusOK)

	items := list(adm.do("GET", "/api/v1/sandbox/diff", nil, http.StatusOK)["items"])
	if len(items) != 1 {
		t.Fatalf("differenze: %v", items)
	}
	var lines []string
	for _, c := range list(obj(items[0])["changes"]) {
		o := obj(c)
		switch o["attr"] {
		case "data_locks":
			lines = append(lines, o["sub"].(string)+":"+o["before"].(string)+">"+o["after"].(string)+":"+o["sub_name"].(string))
		case "lock_mode":
			lines = append(lines, "mode:"+o["after"].(string))
			if o["before"] != nil {
				t.Fatalf("il principale non ha il modo: %v", o)
			}
		default:
			t.Fatalf("differenza inattesa: %v", o)
		}
	}
	if len(lines) != 2 || lines[0] != "estimate_max:Prioritizzazione>Triage:Stima massima" || lines[1] != "mode:configured" {
		t.Fatalf("righe del confronto: %v", lines)
	}
	adm.do("POST", "/api/v1/sandbox/promote", map[string]any{"items": []any{map[string]any{"kind": "type", "key": "business_request"}}}, http.StatusOK)
	if l := pe.locks(pe.tenantID); pe.mode(pe.tenantID) != "configured" || l["estimate_max"] != "Triage" || l["estimate_min"] != "Prioritizzazione" {
		t.Fatalf("blocchi promossi: %s %v", pe.mode(pe.tenantID), l)
	}
}
