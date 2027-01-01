package finance

import (
	"strings"
	"testing"

	"regia/internal/modules/finance/internal/orgimport"
)

func TestOrgUnitInputClean(t *testing.T) {
	long := func(n int) *string { return str(strings.Repeat("à", n)) }
	fails := []struct {
		name string
		in   OrgUnitInput
		code string
	}{
		{"nome vuoto", OrgUnitInput{Name: str("   ")}, "validation.too_long"},
		{"nome troppo lungo", OrgUnitInput{Name: long(121)}, "validation.too_long"},
		{"tipo sconosciuto", OrgUnitInput{Kind: str("team")}, "validation.invalid_value"},
		{"tipo con maiuscole", OrgUnitInput{Kind: str("Department")}, "validation.invalid_value"},
		{"codice troppo lungo", OrgUnitInput{Code: long(41)}, "validation.too_long"},
	}
	for _, c := range fails {
		err := c.in.clean()
		if err == nil {
			t.Errorf("%s: senza errore", c.name)
			continue
		}
		if ve := validationOf(t, err); ve.Code != c.code {
			t.Errorf("%s: codice %q; atteso %q", c.name, ve.Code, c.code)
		}
	}

	in := OrgUnitInput{Name: str("  Finanza  "), Kind: str("program"), Code: str(" CC-01 ")}
	if err := in.clean(); err != nil {
		t.Fatal(err)
	}
	if *in.Name != "Finanza" || *in.Code != "CC-01" {
		t.Errorf("nome e codice si ripuliscono: %q, %q", *in.Name, *in.Code)
	}
	// Le lunghezze si contano in caratteri, non in byte.
	edge := OrgUnitInput{Name: long(120), Code: long(40)}
	if err := edge.clean(); err != nil {
		t.Errorf("120 caratteri per il nome e 40 per il codice sono ammessi: %v", err)
	}
	// Un codice vuoto è lecito: toglie il codice.
	clear := OrgUnitInput{Code: str("  ")}
	if err := clear.clean(); err != nil || *clear.Code != "" {
		t.Errorf("codice vuoto: %v, %q", err, *clear.Code)
	}
	// I campi assenti restano assenti.
	var none OrgUnitInput
	if err := none.clean(); err != nil || none.Name != nil || none.Code != nil {
		t.Errorf("input vuoto: %v", err)
	}
	for _, k := range []string{"company", "division", "department", "program"} {
		if err := (&OrgUnitInput{Kind: str(k)}).clean(); err != nil {
			t.Errorf("tipo %s ammesso: %v", k, err)
		}
	}
}

func TestKindWordsAreKnownKinds(t *testing.T) {
	for word, kind := range orgimport.Kinds {
		if !orgKinds[kind] {
			t.Errorf("%q porta a un tipo che non esiste: %q", word, kind)
		}
	}
}
