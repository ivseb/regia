package requirements

import (
	"slices"
	"strings"
	"testing"

	"regia/internal/engine"
)

// validItem è una voce senza problemi, da cui partire per romperla in un punto solo.
func validItem(key string) Item {
	return Item{Key: key, Title: "Cifrare i dati a riposo", Verification: Verification{Method: "manual", Team: "security"}}
}

// paths elenca i percorsi dei problemi, ordinati, per confrontarli con quelli attesi.
func paths(ps []engine.Problem) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Path)
	}
	slices.Sort(out)
	return out
}

func TestDecodeDefinition(t *testing.T) {
	d, err := DecodeDefinition([]byte(`{"name":"Sicurezza","items":[{"key":"A1","title":"t","verification":{"method":"manual","role":"owner"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "Sicurezza" || len(d.Items) != 1 || d.Items[0].Verification.Role != "owner" {
		t.Errorf("definizione letta male: %+v", d)
	}
	for name, raw := range map[string]string{
		"JSON rotto":        `{"name":`,
		"campo sconosciuto": `{"name":"x","extra":1}`,
		"campo annidato":    `{"name":"x","items":[{"key":"A","colore":"rosso"}]}`,
		"tipo sbagliato":    `{"name":1}`,
	} {
		_, err := DecodeDefinition([]byte(raw))
		if err == nil {
			t.Errorf("%s: senza errore", name)
			continue
		}
		if ve := validationOf(t, err); ve.Field != "definition" || ve.Code != "validation.invalid_value" {
			t.Errorf("%s: campo %q, codice %q", name, ve.Field, ve.Code)
		}
	}
}

func TestVerificationValidate(t *testing.T) {
	cases := []struct {
		name string
		v    Verification
		want []string
	}{
		{"manuale con team", Verification{Method: "manual", Team: "sec"}, nil},
		{"manuale con ruolo", Verification{Method: "manual", Role: "owner"}, nil},
		{"evidenza con controllo", Verification{Method: "evidence", Check: "sca_block", Role: "owner"}, nil},
		{"pentest e audit ammessi", Verification{Method: "pentest", Team: "sec"}, nil},
		{"metodo sconosciuto", Verification{Method: "magia", Team: "sec"}, []string{"v.method"}},
		{"metodo vuoto", Verification{Team: "sec"}, []string{"v.method"}},
		{"evidenza senza controllo", Verification{Method: "evidence", Team: "sec"}, []string{"v.check"}},
		{"controllo non valido", Verification{Method: "evidence", Check: "SCA Block", Team: "sec"}, []string{"v.check"}},
		{"controllo con metodo manuale", Verification{Method: "manual", Check: "sca_block", Team: "sec"}, []string{"v.check"}},
		{"né team né ruolo", Verification{Method: "manual"}, []string{"v"}},
		{"sia team sia ruolo", Verification{Method: "manual", Team: "sec", Role: "owner"}, []string{"v"}},
		{"criterio troppo lungo", Verification{Method: "manual", Team: "sec", Criterion: strings.Repeat("x", 2001)}, []string{"v.criterion"}},
		{"criterio al limite", Verification{Method: "manual", Team: "sec", Criterion: strings.Repeat("x", 2000)}, nil},
	}
	for _, c := range cases {
		var got []string
		c.v.validate("v", func(path, _ string) { got = append(got, path) })
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: problemi %v; attesi %v", c.name, got, c.want)
		}
	}
}

func TestDefinitionValidate(t *testing.T) {
	with := func(mod func(d *Definition)) *Definition {
		d := &Definition{Name: "Sicurezza", Items: []Item{validItem("A1"), validItem("B-2.x")}}
		mod(d)
		return d
	}
	cases := []struct {
		name string
		d    *Definition
		want []string
	}{
		{"valida", with(func(*Definition) {}), nil},
		{"baseline valida", with(func(d *Definition) {
			d.Baselines = []Baseline{{Key: "alta", Name: "Alta", Scope: "application", When: "criticita: alta, critica", Items: []string{"a1", "B-2.X"}}}
		}), nil},
		{"baseline sempre attiva", with(func(d *Definition) {
			d.Baselines = []Baseline{{Key: "base", Name: "Base", Scope: "project", Items: []string{"A1"}}}
		}), nil},
		{"nome vuoto", with(func(d *Definition) { d.Name = "  " }), []string{"name"}},
		{"nessuna voce", with(func(d *Definition) { d.Items = nil }), []string{"items"}},
		{"chiave voce non valida", with(func(d *Definition) { d.Items[0].Key = "_x" }), []string{"items[0].key"}},
		{"chiave voce troppo lunga", with(func(d *Definition) { d.Items[0].Key = strings.Repeat("a", 33) }), []string{"items[0].key"}},
		{"chiave ripetuta senza badare alle maiuscole", with(func(d *Definition) { d.Items[1].Key = "a1" }), []string{"items[1].key"}},
		{"titolo vuoto", with(func(d *Definition) { d.Items[0].Title = "  " }), []string{"items[0].title"}},
		{"titolo troppo lungo", with(func(d *Definition) { d.Items[0].Title = strings.Repeat("t", 501) }), []string{"items[0].title"}},
		{"testo troppo lungo", with(func(d *Definition) { d.Items[0].Text = strings.Repeat("t", 10001) }), []string{"items[0].text"}},
		{"verifica rotta", with(func(d *Definition) { d.Items[1].Verification.Method = "x" }), []string{"items[1].verification.method"}},
		{"riferimento normativo", with(func(d *Definition) {
			d.Items[0].Regulatory = []string{"dora:Art. 9", "bankit:Circolare 285: Parte I", "DORA:x", "dora:", "dora: x", "senzaduepunti"}
		}), []string{"items[0].regulatory[2]", "items[0].regulatory[3]", "items[0].regulatory[4]", "items[0].regulatory[5]"}},
		{"baseline: tutto sbagliato", with(func(d *Definition) {
			d.Baselines = []Baseline{{Key: "Alta", Scope: "mondo", When: "(", Items: nil}}
		}), []string{"baselines[0].items", "baselines[0].key", "baselines[0].name", "baselines[0].scope", "baselines[0].when"}},
		{"baseline: chiave ripetuta", with(func(d *Definition) {
			b := Baseline{Key: "alta", Name: "Alta", Scope: "application", Items: []string{"A1"}}
			d.Baselines = []Baseline{b, b}
		}), []string{"baselines[1].key"}},
		{"baseline: voce inesistente", with(func(d *Definition) {
			d.Baselines = []Baseline{{Key: "alta", Name: "Alta", Scope: "application", Items: []string{"A1", "Z9"}}}
		}), []string{"baselines[0].items[1]"}},
	}
	for _, c := range cases {
		ps := c.d.Validate()
		if got := paths(ps); !slices.Equal(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
			t.Errorf("%s: problemi %v; attesi %v", c.name, got, c.want)
		}
		if hasErrors(ps) != (len(c.want) > 0) {
			t.Errorf("%s: hasErrors = %v", c.name, hasErrors(ps))
		}
	}
}

func TestHasErrors(t *testing.T) {
	if hasErrors(nil) || hasErrors([]engine.Problem{{Level: "warning"}}) {
		t.Error("senza errori, anche con avvisi")
	}
	if !hasErrors([]engine.Problem{{Level: "warning"}, {Level: "error"}}) {
		t.Error("un errore basta")
	}
}

func TestDefinitionItem(t *testing.T) {
	d := &Definition{Items: []Item{validItem("A1"), validItem("b-2")}}
	if it := d.item("B-2"); it == nil || it.Key != "b-2" {
		t.Errorf("la ricerca non bada alle maiuscole: %+v", it)
	}
	if d.item("zzz") != nil {
		t.Error("voce inesistente: nil")
	}
	// Il puntatore è alla voce del catalogo, non a una copia.
	d.item("A1").Title = "cambiato"
	if d.Items[0].Title != "cambiato" {
		t.Error("item deve restituire un puntatore alla voce")
	}
}

func TestInvalidDefinitionError(t *testing.T) {
	e := &InvalidDefinition{Problems: []engine.Problem{{Level: "warning", Path: "w", Msg: "avviso"}, {Level: "error", Path: "items", Msg: "nessuna voce"}}}
	if got := e.Error(); got != "catalogo di requisiti non valido: items: nessuna voce" {
		t.Errorf("Error = %q", got)
	}
	if got := (&InvalidDefinition{}).Error(); got != "catalogo di requisiti non valido" {
		t.Errorf("senza problemi: %q", got)
	}
}
