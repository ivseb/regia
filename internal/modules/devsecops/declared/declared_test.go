package declared

import (
	"slices"
	"testing"
)

func pipe(url, exposure string) Address {
	a := Address{URL: url, Exposure: exposure, From: Pipeline}
	if exposure != "" {
		a.Said = Pipeline
	}
	return a
}

func TestOpenestAddressDecides(t *testing.T) {
	for want, list := range map[string][]Address{
		"internet": {{URL: "https://console", Exposure: "internal"}, {URL: "https://sito", Exposure: "internet"}, {URL: "https://boh"}},
		"internal": {{Exposure: "isolated"}, {Exposure: "internal"}},
		// Un indirizzo di cui non si sa può essere il più aperto: dire «interna» sarebbe una rassicurazione falsa.
		"": {{Exposure: "internal"}, {URL: "https://boh"}},
	} {
		if got := Openest(list); got != want {
			t.Errorf("%v: %q, atteso %q", list, got, want)
		}
	}
}

func TestReconcile(t *testing.T) {
	const a, b = "https://a.test", "https://b.test"
	person := Address{URL: a, Exposure: "internal", Note: "console"}
	for name, c := range map[string]struct {
		cur, said, now []Address
		waits          []Step
	}{
		"la prima volta vale tutto":              {nil, []Address{{URL: a, Exposure: "internal"}}, []Address{pipe(a, "internal")}, nil},
		"senza indirizzo":                        {nil, []Address{{Exposure: "internal"}}, []Address{{Exposure: "internal", Said: Pipeline}}, nil},
		"più aperta di prima: subito":            {[]Address{pipe(a, "internal")}, []Address{{URL: a, Exposure: "internet"}}, []Address{pipe(a, "internet")}, nil},
		"meno aperta di prima: aspetta":          {[]Address{pipe(a, "internet")}, []Address{{URL: a, Exposure: "internal"}}, []Address{pipe(a, "internet")}, []Step{{Address: a, From: "internet", To: "internal"}}},
		"meno aperta, detto senza indirizzo":     {[]Address{pipe(a, "internet")}, []Address{{Exposure: "internal"}}, []Address{pipe(a, "internet")}, []Step{{Address: a, From: "internet", To: "internal"}}},
		"una persona ha scritto altro":           {[]Address{person}, []Address{{URL: a, Exposure: "internet"}}, []Address{person}, []Step{{Address: a, From: "internal", To: "internet"}}},
		"una persona ha scritto solo la rete":    {[]Address{{Exposure: "internal"}}, []Address{{URL: a}}, []Address{{URL: a, Exposure: "internal", From: Pipeline}}, nil},
		"la persona ha lasciato un vuoto":        {[]Address{{URL: a}}, []Address{{URL: a + "/", Exposure: "restricted"}}, []Address{{URL: a, Exposure: "restricted", Said: Pipeline}}, nil},
		"un indirizzo in più non tocca il primo": {[]Address{person}, []Address{{URL: b, Exposure: "internet"}}, []Address{person, pipe(b, "internet")}, nil},
		"cambia nome, resta chi la raggiunge":    {[]Address{pipe(a, "internal")}, []Address{{URL: b}}, []Address{{URL: b, Exposure: "internal", From: Pipeline, Said: Pipeline}}, nil},
		"cambia nome e si chiude: aspetta":       {[]Address{pipe(a, "internet")}, []Address{{URL: b, Exposure: "internal"}}, []Address{{URL: b, Exposure: "internet", From: Pipeline, Said: Pipeline}}, []Step{{Address: b, From: "internet", To: "internal"}}},
		"ne toglie uno interno":                  {[]Address{pipe(a, "internet"), pipe(b, "internal")}, []Address{{URL: a}}, []Address{pipe(a, "internet")}, nil},
		"toglie proprio quello aperto: aspetta":  {[]Address{pipe(a, "internet"), pipe(b, "internal")}, []Address{{URL: b}}, []Address{pipe(a, "internet"), pipe(b, "internal")}, []Step{{Address: a, From: "internet", Gone: true}}},
		"non dice niente":                        {[]Address{person}, nil, []Address{person}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			before := slices.Clone(c.cur)
			now, next := Reconcile(c.cur, c.said)
			if !slices.Equal(now, c.now) {
				t.Errorf("vale adesso: %+v, atteso %+v", now, c.now)
			}
			if got := Waiting(now, next); !slices.Equal(got, c.waits) {
				t.Errorf("aspetta: %+v, atteso %+v", got, c.waits)
			}
			if !slices.Equal(c.cur, before) {
				t.Error("l'elenco di prima è cambiato")
			}
			if again, _ := Reconcile(now, c.said); !slices.Equal(again, now) {
				t.Errorf("ripetere cambia: %+v", again)
			}
			if accepted, after := Reconcile(next, c.said); !slices.Equal(accepted, next) || len(Waiting(accepted, after)) > 0 {
				t.Errorf("accettato, chiede ancora: %+v poi %+v", next, after)
			}
		})
	}
}

func TestTooManyAddressesStop(t *testing.T) {
	var said []Address
	for i := range 40 {
		said = append(said, Address{URL: "https://" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + ".test"})
	}
	if now, _ := Reconcile(nil, said); len(now) != MaxAddresses {
		t.Errorf("%d indirizzi", len(now))
	}
}

func TestMoveNeedsSomeoneWhenAProtectionAppears(t *testing.T) {
	g := Guards{"siti": {"waf"}, "nuova": {"waf"}, "vecchia": nil}
	for name, c := range map[string]struct {
		from, to  string
		bySomeone bool
		want      bool
	}{
		"prima volta":                   {"", "siti", false, true},
		"scelta da una persona":         {"vecchia", "altra", true, false},
		"guadagna una protezione":       {"vecchia", "siti", false, false},
		"perde una protezione":          {"siti", "vecchia", false, true},
		"stessa protezione sulle due":   {"siti", "nuova", false, true},
		"nessuna protezione da nessuna": {"vecchia", "altra", false, true},
	} {
		if got := g.Move(c.from, c.to, c.bySomeone); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestUpdateKeepsWhatIsNotRepeated(t *testing.T) {
	d := Declaration{Addresses: []Address{{URL: "https://a"}}, Platform: "ocp"}
	if got, changed := d.Update(Declaration{Platform: "ocp"}); changed || len(got.Addresses) != 1 {
		t.Errorf("ripetere non è una novità: %+v", got)
	}
	if got, changed := d.Update(Declaration{Platform: "aws"}); !changed || got.Platform != "aws" || len(got.Addresses) != 1 {
		t.Errorf("deve cambiare solo la piattaforma: %+v", got)
	}
}

func TestKindFromName(t *testing.T) {
	for name, want := range map[string][2]string{
		"OCP-Prod": {"openshift", ""}, "EKS k8s Milano": {"kubernetes", "aws"}, "Server in sala macchine": {"other", ""},
	} {
		if kind, provider := Kind(name); kind != want[0] || provider != want[1] {
			t.Errorf("%s: %s %s", name, kind, provider)
		}
	}
}

func TestOpens(t *testing.T) {
	at := func(exposure string) []Address {
		if exposure == "" {
			return nil
		}
		return []Address{{URL: "https://a", Exposure: exposure}}
	}
	for name, c := range map[string]struct {
		cur, before, now string
		first, want      bool
	}{
		"era interna":                              {"internal", "internal", "internet", false, true},
		"interna per una persona":                  {"internal", "", "internet", false, true},
		"primo rilascio, subito aperta":            {"", "", "internet", true, true},
		"aperta da prima, lo si scopre adesso":     {"", "", "internet", false, false},
		"era già aperta":                           {"internet", "internet", "internet", false, false},
		"già detto, aspetta una persona":           {"internal", "internet", "internet", false, false},
		"richiusa ma non confermata, poi riaperta": {"internet", "internal", "internet", false, false},
		"resta interna":                            {"restricted", "restricted", "internal", true, false},
	} {
		if got := Opens(at(c.cur), Declaration{Addresses: at(c.before)}, Declaration{Addresses: at(c.now)}, c.first); got != c.want {
			t.Errorf("%s: %v, atteso %v", name, got, c.want)
		}
	}
}
