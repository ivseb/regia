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
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// L'esito di una valutazione diventa un dato dell'elemento: la valutazione «Dimensione» a punteggio
// scrive da sola il campo dimensione della richiesta, una regola «review:dimensione» apre la
// valutazione della Design Authority solo se la richiesta è grande, e scegliere un esito diverso da
// quello proposto dal punteggio richiede la motivazione (audit con proposto e forzato).
func TestAssessmentOutputs(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("usc-"+time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Uscite", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision,
	}); err != nil {
		t.Fatal(err)
	}
	add := func(name string, in tenant.MemberInput) {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	add("arch", tenant.MemberInput{Roles: []string{"assessor"}, Groups: []string{"Architetture"}, Units: []string{"architecture"}})

	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Reviews: rev,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	arch := login(t, srv.URL, "arch@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// --- Il campo dimensione della richiesta e un modello a punteggio con le fasce.
	admin.do("POST", "/api/v1/fields", map[string]any{"key": "dimensione", "name": "Dimensione", "data_type": "enum",
		"options": []map[string]any{{"name": "Piccolo"}, {"name": "Medio"}, {"name": "Grande"}}}, http.StatusCreated)
	admin.do("PUT", "/api/v1/fields/dimensione/types/business_request", map[string]any{}, http.StatusOK)
	admin.do("POST", "/api/v1/fields", map[string]any{"key": "punti_dim", "name": "Punti dimensione", "data_type": "decimal"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/fields/punti_dim/types/business_request", map[string]any{}, http.StatusOK)
	// Un campo calcolato che dipende da un campo di uscita: la scrittura da valutazione lo ricalcola.
	admin.do("POST", "/api/v1/fields", map[string]any{"key": "quota_dim", "name": "Metà dei punti", "data_type": "computed",
		"settings": map[string]any{"formula": map[string]any{"kind": "percent", "of": "punti_dim", "rate": 50}}}, http.StatusCreated)
	admin.do("PUT", "/api/v1/fields/quota_dim/types/business_request", map[string]any{}, http.StatusOK)
	admin.do("PUT", "/api/v1/review-config/templates/quest_dim/draft", map[string]any{"definition": map[string]any{
		"name": "Dimensione",
		"sections": []any{map[string]any{"key": "g", "title": "Generale", "questions": []any{
			map[string]any{"key": "users", "label": "Quanti utenti?", "type": "scale", "min": 1, "max": 5, "required": true},
		}}},
		"scoring": map[string]any{"thresholds": []any{
			map[string]any{"min": 0, "outcome": "small"}, map[string]any{"min": 40, "outcome": "medium"}, map[string]any{"min": 75, "outcome": "large"},
		}},
	}}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/templates/quest_dim/publish", map[string]any{}, http.StatusOK)

	outcomes := []any{
		map[string]any{"key": "small", "label": "Piccolo", "polarity": "positive"},
		map[string]any{"key": "medium", "label": "Medio", "polarity": "positive"},
		map[string]any{"key": "large", "label": "Grande", "polarity": "positive"},
	}
	typ := func(extra map[string]any, status int) map[string]any {
		in := map[string]any{"key": "dimensione", "name": "Dimensione", "team": "Architetture", "scope": "request", "template_key": "quest_dim", "outcomes": outcomes}
		for k, v := range extra {
			in[k] = v
		}
		return admin.do("POST", "/api/v1/review-config/types", in, status)
	}
	uscita := func(field string, m map[string]string) map[string]any {
		return map[string]any{"source": "outcome", "field": field, "map": m}
	}
	mapDim := map[string]string{"small": "Piccolo", "medium": "Medio", "large": "Grande"}
	// Validazione: il campo deve esistere sul tipo d'elemento e le opzioni mappate devono essere valide.
	for want, outs := range map[string][]any{
		"validation.reviews.output_field_unknown":   {uscita("inventato", mapDim)},
		"validation.reviews.output_option_unknown":  {uscita("dimensione", map[string]string{"small": "Enorme"})},
		"validation.reviews.output_map_required":    {uscita("dimensione", nil)},
		"validation.reviews.output_outcome_unknown": {uscita("dimensione", map[string]string{"boh": "Grande"})},
	} {
		if got := jsonString(typ(map[string]any{"output_fields": outs}, http.StatusUnprocessableEntity)); !strings.Contains(got, want) {
			t.Errorf("%s: %s", want, got)
		}
	}
	created := typ(map[string]any{"output_fields": []any{
		uscita("dimensione", mapDim),
		map[string]any{"source": "percent", "field": "punti_dim"},
	}}, http.StatusCreated)
	if len(list(created["output_fields"])) != 2 {
		t.Fatalf("campi di uscita salvati: %v", created["output_fields"])
	}
	// Esportazione e importazione della configurazione portano anche i campi di uscita.
	typeOf := func(pkg map[string]any) map[string]any {
		for _, x := range list(pkg["types"]) {
			if obj(x)["key"] == "dimensione" {
				return obj(x)
			}
		}
		return nil
	}
	pkg := admin.do("GET", "/api/v1/review-config/export", nil, http.StatusOK)
	if tp := typeOf(pkg); tp == nil || len(list(tp["output_fields"])) != 2 {
		t.Fatalf("esportazione senza i campi di uscita: %v", tp)
	}
	typeOf(pkg)["output_fields"] = list(typeOf(pkg)["output_fields"])[:1]
	admin.do("POST", "/api/v1/review-config/import", pkg, http.StatusOK)
	if tp := typeOf(admin.do("GET", "/api/v1/review-config/export", nil, http.StatusOK)); len(list(tp["output_fields"])) != 1 {
		t.Fatalf("importazione: campi di uscita non aggiornati: %v", tp["output_fields"])
	}
	typeOf(pkg)["output_fields"] = list(created["output_fields"])
	admin.do("POST", "/api/v1/review-config/import", pkg, http.StatusOK)
	// Il tipo della Design Authority si apre dalla regola «review:dimensione», solo per le richieste grandi.
	admin.do("POST", "/api/v1/review-config/types", map[string]any{"key": "design_authority", "name": "Design Authority", "team": "Architetture",
		"scope": "request", "template_key": "quest_dim"}, http.StatusCreated)

	proc := admin.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)
	def := obj(proc["current"])
	rule := func(key, on string) map[string]any {
		return map[string]any{"key": key, "name": key, "on": on, "when": "dimensione: Grande",
			"actions": []any{map[string]any{"kind": "open_review", "ref": "design_authority"}}}
	}
	probs := func(on string) string {
		dd := map[string]any{}
		for k, v := range def {
			dd[k] = v
		}
		dd["rules"] = append(append([]any{}, list(def["rules"])...), rule("da_check", on))
		return jsonString(admin.do("POST", "/api/v1/processes/demand_standard/check", map[string]any{"definition": dd}, http.StatusOK)["problems"])
	}
	if p := probs("review:inesistente"); !strings.Contains(p, "validation.rule.review_unknown") {
		t.Errorf("tipo di valutazione inesistente non segnalato: %s", p)
	}
	if p := probs("review:dimensione"); strings.Contains(p, `"error"`) {
		t.Errorf("evento review:dimensione rifiutato: %s", p)
	}
	def["rules"] = append(list(def["rules"]), rule("da_se_grande", "review:dimensione"))
	admin.do("PUT", "/api/v1/processes/demand_standard/draft", map[string]any{"definition": def, "notes": "Design Authority"}, http.StatusOK)
	admin.do("POST", "/api/v1/processes/demand_standard/publish", map[string]any{"notes": "Design Authority"}, http.StatusOK)

	// --- Il giro: apre la valutazione, risponde, la porta all'esame e decide.
	conclude := func(title string, scale float64, outcome, note string, decisionStatus int) (map[string]any, string) {
		t.Helper()
		br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "driver": "regulatory"}, http.StatusCreated)
		brKey, brID := br["key"].(string), br["id"].(string)
		rv := admin.do("POST", "/api/v1/elements/"+brKey+"/reviews", map[string]any{"type": "dimensione"}, http.StatusCreated)
		key := obj(rv["review"])["key"].(string)
		id := obj(rv["element"])["id"].(string)
		admin.do("PUT", "/api/v1/reviews/"+key+"/answers", map[string]any{"answers": map[string]any{"users": scale}}, http.StatusOK)
		admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata al team"}, http.StatusOK)
		arch.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "In esame"}, http.StatusOK)
		out := arch.do("POST", "/api/v1/reviews/"+key+"/decision", map[string]any{"outcome": outcome, "note": note}, decisionStatus)
		_ = out
		return admin.do("GET", "/api/v1/elements/"+brID, nil, http.StatusOK), brKey
	}
	fieldOf := func(v map[string]any, key string) any { return obj(obj(v["element"])["fields"])[key] }
	opened := func(brKey string) []string {
		var out []string
		for _, it := range list(admin.do("GET", "/api/v1/elements/"+brKey+"/reviews", nil, http.StatusOK)["items"]) {
			out = append(out, obj(it)["type_key"].(string))
		}
		return out
	}

	// Punteggio pieno (5 su 5 = 100%): esito proposto «grande», nessuna nota necessaria.
	el, brKey := conclude("Portale clienti", 5, "large", "", http.StatusOK)
	if got := jsonString(fieldOf(el, "dimensione")); got == "null" || got == `""` {
		t.Fatalf("il campo dimensione non è stato scritto: %v", obj(el["element"])["fields"])
	}
	if got := fieldOf(el, "punti_dim"); got != 100.0 {
		t.Fatalf("percentuale nel campo numerico: %v", got)
	}
	if got := fieldOf(el, "quota_dim"); got != 50.0 {
		t.Fatalf("il campo calcolato dal campo di uscita non è stato ricalcolato: %v", got)
	}
	if got := strings.Join(opened(brKey), ","); !strings.Contains(got, "design_authority") {
		t.Fatalf("la regola review:dimensione doveva aprire la Design Authority: %s", got)
	}
	var written int
	if err := d.Owner.QueryRow(ctx, `select count(*) from activities a join elements e on e.id = a.element_id
		where e.ref = $1 and a.kind = 'review' and a.field_key = 'fields_written'`, brKey).Scan(&written); err != nil || written != 1 {
		t.Fatalf("la storia della richiesta deve dire quali campi ha scritto la valutazione: %d %v", written, err)
	}
	var origin int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log a join tenants t on t.id = a.tenant_id
		where t.slug = $1 and a.action = 'element.update' and a.payload->>'origin' like 'valutazione %'`, slug).Scan(&origin); err != nil || origin == 0 {
		t.Fatalf("l'audit deve dire da quale valutazione: %d %v", origin, err)
	}

	// Punteggio basso (1 su 5 = 0%): «piccolo», la Design Authority non si apre.
	el, brKey = conclude("Pagina di servizio", 1, "small", "", http.StatusOK)
	if got := fieldOf(el, "punti_dim"); got != 0.0 {
		t.Fatalf("percentuale: %v", got)
	}
	if got := strings.Join(opened(brKey), ","); strings.Contains(got, "design_authority") {
		t.Fatalf("Design Authority aperta per una richiesta piccola: %s", got)
	}

	// Forzatura: il punteggio propone «grande», il team sceglie «medio»: serve la nota.
	br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Integrazione", "driver": "regulatory"}, http.StatusCreated)
	rv := admin.do("POST", "/api/v1/elements/"+br["key"].(string)+"/reviews", map[string]any{"type": "dimensione"}, http.StatusCreated)
	key, id := obj(rv["review"])["key"].(string), obj(rv["element"])["id"].(string)
	admin.do("PUT", "/api/v1/reviews/"+key+"/answers", map[string]any{"answers": map[string]any{"users": 5.0}}, http.StatusOK)
	admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata al team"}, http.StatusOK)
	arch.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "In esame"}, http.StatusOK)
	decide := func(note string, status int) map[string]any {
		return arch.do("POST", "/api/v1/reviews/"+key+"/decision", map[string]any{"outcome": "medium", "note": note}, status)
	}
	if got := jsonString(decide("", http.StatusUnprocessableEntity)); !strings.Contains(got, "validation.reviews.outcome_override_reason") {
		t.Fatalf("forzatura senza nota: %s", got)
	}
	decide("Il progetto parte con un solo reparto", http.StatusOK)
	var proposed, overridden string
	if err := d.Owner.QueryRow(ctx, `select a.payload->>'proposed', a.payload->>'overridden' from audit_log a join tenants t on t.id = a.tenant_id
		where t.slug = $1 and a.action = 'review.decide' and a.entity_id::text = $2`, slug, id).Scan(&proposed, &overridden); err != nil {
		t.Fatal(err)
	}
	if proposed != "large" || overridden != "true" {
		t.Fatalf("audit della forzatura: proposto %q forzato %q", proposed, overridden)
	}
	got := admin.do("GET", "/api/v1/elements/"+br["id"].(string), nil, http.StatusOK)
	if v := fieldOf(got, "dimensione"); v == nil {
		t.Fatalf("dimensione non scritta dopo la forzatura")
	}
}
