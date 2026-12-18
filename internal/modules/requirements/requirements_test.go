package requirements

import (
	"errors"
	"strings"
	"testing"
	"time"

	"regia/internal/engine"
	"regia/internal/modules/deadlines"
)

// validationOf estrae l'errore di validazione dell'engine, se c'è.
func validationOf(t *testing.T, err error) *engine.ValidationError {
	t.Helper()
	var ve *engine.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("errore %v: atteso un *engine.ValidationError", err)
	}
	return ve
}

func TestTitleOf(t *testing.T) {
	long := strings.Repeat("parola ", 40) // 280 caratteri
	cases := []struct{ name, in, want string }{
		{"una riga", "Cifrare i dati", "Cifrare i dati"},
		{"toglie il punto finale", "Cifrare i dati.", "Cifrare i dati"},
		{"solo la prima riga", "Prima riga\nseconda riga", "Prima riga"},
		{"spazi e righe vuote iniziali", "\n  Titolo  \nresto", "Titolo"},
		{"la prima frase, oltre i 20 caratteri", "Cifrare tutti i dati a riposo. Poi cifrare quelli in transito.", "Cifrare tutti i dati a riposo"},
		{"frase troppo corta: si tiene tutto", "Usare TLS. Sempre e comunque", "Usare TLS. Sempre e comunque"},
		{"vuoto", "   ", ""},
	}
	for _, c := range cases {
		if got := titleOf(c.in); got != c.want {
			t.Errorf("%s: titleOf = %q; atteso %q", c.name, got, c.want)
		}
	}
	got := titleOf(long)
	if r := []rune(got); len(r) != 138 || !strings.HasSuffix(got, "…") {
		t.Errorf("il titolo lungo si taglia a 137 caratteri più i puntini: %d caratteri, %q", len(r), got)
	}
	// Il taglio non spezza un carattere a più byte.
	if got := titleOf(strings.Repeat("è", 200)); !strings.HasPrefix(got, "èèè") || !strings.HasSuffix(got, "…") {
		t.Errorf("taglio su caratteri accentati: %q", got)
	}
}

func TestCheckIn(t *testing.T) {
	check := checkIn([]string{"draft", "approved"}, "stadio")
	if msgs, err := check(nil, nil, engine.Action{Ref: "draft"}); err != nil || len(msgs) != 0 {
		t.Errorf("valore ammesso: %v, %v", msgs, err)
	}
	msgs, err := check(nil, nil, engine.Action{Ref: "bozza"})
	if err != nil || len(msgs) != 1 || msgs[0] != `stadio "bozza" non ammesso (draft, approved)` {
		t.Errorf("valore non ammesso: %v, %v", msgs, err)
	}
}

func TestSmallHelpers(t *testing.T) {
	if nullable("") != nil || nullable("x") != "x" {
		t.Error("nullable")
	}
	if nullableInt(0) != nil || nullableInt(3) != 3 {
		t.Error("nullableInt")
	}
	s := "v"
	if deref(nil) != "" || deref(&s) != "v" {
		t.Error("deref")
	}
	if r := reader(""); r.MemberID != "00000000-0000-0000-0000-000000000000" || !r.Has("element.read") || r.Has("element.write") {
		t.Errorf("reader senza id: %+v", r)
	}
	if r := reader("abc"); r.MemberID != "abc" {
		t.Errorf("reader: %+v", r)
	}
	if boolWord(true) != ".preview" || boolWord(false) != "" {
		t.Error("boolWord")
	}
}

func TestServiceToday(t *testing.T) {
	s := &Service{Now: func() time.Time { return time.Date(2026, 5, 17, 23, 59, 0, 0, time.FixedZone("x", 3600)) }}
	if got := s.today(); !got.Equal(time.Date(2026, 5, 17, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("today = %v", got)
	}
}

func TestSubjectPicksMostSpecificElement(t *testing.T) {
	req, imp := &engine.Element{ID: "req"}, &engine.Element{ID: "imp"}
	proj, wp := &engine.Element{ID: "proj"}, &engine.Element{ID: "wp"}
	cases := []struct {
		name                 string
		sb                   subject
		target, parent, main *engine.Element
	}{
		{"richiesta", subject{req: req}, req, req, req},
		{"impatto", subject{req: req, imp: imp}, imp, imp, req},
		{"progetto con richiesta d'origine", subject{req: req, proj: proj}, proj, proj, proj},
		{"work package", subject{req: req, proj: proj, wp: wp}, wp, proj, proj},
		{"work package senza richiesta", subject{proj: proj, wp: wp}, wp, proj, proj},
	}
	for _, c := range cases {
		if c.sb.target() != c.target || c.sb.parent() != c.parent || c.sb.main() != c.main {
			t.Errorf("%s: target %v, parent %v, main %v", c.name, c.sb.target().ID, c.sb.parent().ID, c.sb.main().ID)
		}
	}
}

func TestNewBulkResult(t *testing.T) {
	r := newBulkResult(true, "accept")
	if !r.DryRun || r.Action != "accept" {
		t.Errorf("campi: %+v", r)
	}
	// Gli elenchi sono vuoti, non nil: il JSON deve dare [] e non null.
	if r.Done == nil || r.Verified == nil || r.Rejected == nil || r.Skipped == nil || r.Applications == nil || r.Counts == nil {
		t.Errorf("elenchi nulli: %+v", r)
	}
}

func TestSettingsLevel(t *testing.T) {
	st := &Settings{RiskLevels: DefaultRiskLevels}
	if l := st.level("alto"); l == nil || l.Name != "Alto" || l.Score != 3 {
		t.Errorf("level(alto) = %+v", l)
	}
	if st.level("ALTO") != nil || st.level("") != nil {
		t.Error("la chiave si confronta com'è")
	}
	if riskName(st, "critico") != "Critico" || riskName(st, "sconosciuto") != "sconosciuto" {
		t.Error("riskName: il nome del livello, altrimenti la chiave")
	}
	for i, l := range DefaultRiskLevels {
		if l.Score != i+1 {
			t.Errorf("i livelli di partenza crescono di uno: %+v", l)
		}
	}
}

func TestClassHelpers(t *testing.T) {
	st := &Settings{MaxExceptionDays: 365}
	if classMaxDays(st, nil) != 365 || classKey(nil) != "" {
		t.Error("senza classe valgono le impostazioni")
	}
	c := &deadlines.Class{Key: "critical", MaxDays: 30}
	if classMaxDays(st, c) != 30 || classKey(c) != "critical" {
		t.Error("con la classe vale la classe")
	}
}

func TestValidateException(t *testing.T) {
	s := &Service{Now: func() time.Time { return time.Date(2026, 6, 10, 15, 0, 0, 0, time.UTC) }}
	st := &Settings{RiskLevels: DefaultRiskLevels, MaxExceptionDays: 90}
	good := func() ExceptionInput {
		return ExceptionInput{Reason: "  Fornitore in ritardo  ", RiskLevel: "medio", ExpiresOn: "2026-07-10", Compensating: " Monitoraggio "}
	}

	in := good()
	exp, lvl, err := s.validateException(st, &in, 90)
	if err != nil {
		t.Fatal(err)
	}
	if !exp.Equal(time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)) || lvl.Key != "medio" {
		t.Errorf("scadenza %v, livello %+v", exp, lvl)
	}
	if in.Reason != "Fornitore in ritardo" || in.Compensating != "Monitoraggio" {
		t.Errorf("i testi si ripuliscono: %q, %q", in.Reason, in.Compensating)
	}

	cases := []struct {
		name  string
		mod   func(in *ExceptionInput)
		days  int
		field string
		code  string
	}{
		{"motivazione vuota", func(in *ExceptionInput) { in.Reason = "   " }, 90, "reason", "validation.too_long"},
		{"motivazione troppo lunga", func(in *ExceptionInput) { in.Reason = strings.Repeat("m", 10001) }, 90, "reason", "validation.too_long"},
		{"misure compensative troppo lunghe", func(in *ExceptionInput) { in.Compensating = strings.Repeat("m", 10001) }, 90, "compensating", "validation.requirements.compensating_too_long"},
		{"livello sconosciuto", func(in *ExceptionInput) { in.RiskLevel = "enorme" }, 90, "risk_level", "validation.invalid_value"},
		{"data non valida", func(in *ExceptionInput) { in.ExpiresOn = "10/07/2026" }, 90, "expires_on", "validation.date_invalid"},
		{"scade oggi", func(in *ExceptionInput) { in.ExpiresOn = "2026-06-10" }, 90, "expires_on", "validation.requirements.expires_future"},
		{"scade nel passato", func(in *ExceptionInput) { in.ExpiresOn = "2026-01-01" }, 90, "expires_on", "validation.requirements.expires_future"},
		{"oltre la durata massima", func(in *ExceptionInput) { in.ExpiresOn = "2026-09-09" }, 90, "expires_on", "validation.requirements.waiver_max_days"},
		{"oltre la durata della classe", func(in *ExceptionInput) { in.ExpiresOn = "2026-07-11" }, 30, "expires_on", "validation.requirements.waiver_max_days"},
	}
	for _, c := range cases {
		in := good()
		c.mod(&in)
		_, _, err := s.validateException(st, &in, c.days)
		if err == nil {
			t.Errorf("%s: senza errore", c.name)
			continue
		}
		if ve := validationOf(t, err); ve.Field != c.field || ve.Code != c.code {
			t.Errorf("%s: campo %q, codice %q; attesi %q, %q", c.name, ve.Field, ve.Code, c.field, c.code)
		}
	}

	// I limiti sono inclusi: domani e l'ultimo giorno della durata massima sono ammessi.
	for _, on := range []string{"2026-06-11", "2026-09-08"} {
		in := good()
		in.ExpiresOn = on
		if _, _, err := s.validateException(st, &in, 90); err != nil {
			t.Errorf("scadenza %s ammessa: %v", on, err)
		}
	}
	// Il livello sconosciuto elenca quelli ammessi.
	bad := good()
	bad.RiskLevel = "x"
	_, _, err = s.validateException(st, &bad, 90)
	if msg := validationOf(t, err).Msg; !strings.Contains(msg, "basso, medio, alto, critico") {
		t.Errorf("messaggio: %q", msg)
	}
}
