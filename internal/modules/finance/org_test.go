package finance

import (
	"fmt"
	"strings"
	"testing"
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

	in := OrgUnitInput{Name: str("  Finanza  "), Kind: str("cost_center"), Code: str(" CC-01 ")}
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
	for _, k := range []string{"legal_entity", "business_unit", "department", "cost_center"} {
		if err := (&OrgUnitInput{Kind: str(k)}).clean(); err != nil {
			t.Errorf("tipo %s ammesso: %v", k, err)
		}
	}
}

func TestParseOrgCSV(t *testing.T) {
	t.Run("intestazioni italiane, separatore ; e BOM", func(t *testing.T) {
		data := "\ufeffCodice;Nome;Padre;Tipo;Responsabile;Referente\n" +
			"CC1; Finanza ;;Reparto;Anna@Example.com;Bruno@Example.com\n" +
			";;;;;\n" + // riga con le sole celle vuote: si salta
			"CC2;IT;CC1;;;\n"
		rows, err := parseOrgCSV(data, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 {
			t.Fatalf("righe = %d; attese 2", len(rows))
		}
		r := rows[0]
		if r.line != 2 || r.code != "CC1" || r.name != "Finanza" || r.kind != "reparto" ||
			r.manager != "anna@example.com" || r.financeRef != "bruno@example.com" {
			t.Errorf("prima riga: %+v", r)
		}
		if !r.hasKind || !r.hasParent || !r.hasManager || !r.hasFinanceRef {
			t.Errorf("le colonne presenti vanno segnate: %+v", r)
		}
		if rows[1].line != 4 || rows[1].parent != "CC1" {
			t.Errorf("seconda riga: %+v", rows[1])
		}
	})

	t.Run("intestazioni inglesi, tabulazione automatica", func(t *testing.T) {
		rows, err := parseOrgCSV("code\tname\n1\tA\n2\tB\n", "")
		if err != nil || len(rows) != 2 || rows[1].name != "B" {
			t.Fatalf("%v, %+v", err, rows)
		}
		if rows[0].hasKind || rows[0].hasParent || rows[0].hasManager || rows[0].hasFinanceRef {
			t.Errorf("senza quelle colonne non si segna nulla: %+v", rows[0])
		}
	})

	t.Run("separatore indicato", func(t *testing.T) {
		rows, err := parseOrgCSV("name|code\nA|1\n", "|")
		if err != nil || len(rows) != 1 || rows[0].code != "1" {
			t.Fatalf("%v, %+v", err, rows)
		}
	})

	fails := []struct {
		name, data, code string
	}{
		{"file vuoto", "", "validation.finance.csv_empty"},
		{"solo spazi e BOM", "\ufeff  \n ", "validation.finance.csv_empty"},
		{"manca il nome", "codice,tipo\n1,reparto\n", "validation.required"},
		{"solo intestazione", "nome,codice\n", "validation.finance.csv_no_rows"},
		{"solo righe vuote", "nome,codice\n,\n,\n", "validation.finance.csv_no_rows"},
		{"riga non leggibile", "nome,codice\n\"A,1\n", "validation.finance.csv_row_unreadable"},
		{"troppe righe", "nome\n" + strings.Repeat("x\n", 5001), "validation.finance.csv_too_many_rows"},
	}
	for _, c := range fails {
		_, err := parseOrgCSV(c.data, "")
		if err == nil {
			t.Errorf("%s: senza errore", c.name)
			continue
		}
		if ve := validationOf(t, err); ve.Code != c.code {
			t.Errorf("%s: codice %q; atteso %q", c.name, ve.Code, c.code)
		}
	}

	t.Run("limite di righe", func(t *testing.T) {
		rows, err := parseOrgCSV("nome\n"+strings.Repeat("x\n", 5000), "")
		if err != nil || len(rows) != 5000 {
			t.Fatalf("5000 righe sono ammesse: %d, %v", len(rows), err)
		}
	})

	t.Run("il numero di riga conta le righe del file, intestazione compresa", func(t *testing.T) {
		rows, err := parseOrgCSV("nome\nA\n,\nB\n", "")
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(rows[0].line, rows[1].line); got != "2 4" {
			t.Errorf("righe %s; attese 2 4", got)
		}
	})
}

func TestKindWordsAreKnownKinds(t *testing.T) {
	for word, kind := range kindWords {
		if !orgKinds[kind] {
			t.Errorf("%q porta a un tipo che non esiste: %q", word, kind)
		}
	}
}
