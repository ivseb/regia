package orgimport

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"regia/internal/engine"
)

func TestParse(t *testing.T) {
	t.Run("intestazioni italiane, separatore ; e BOM", func(t *testing.T) {
		data := "\ufeffCodice;Nome;Padre;Tipo;Responsabile;Referente\n" +
			"CC1; Finanza ;;Reparto;Anna@Example.com;Bruno@Example.com\n" +
			";;;;;\n" + // riga con le sole celle vuote: si salta
			"CC2;IT;CC1;;;\n"
		rows, err := Parse(data, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 {
			t.Fatalf("righe = %d; attese 2", len(rows))
		}
		r := rows[0]
		if r.Line != 2 || r.Code != "CC1" || r.Name != "Finanza" || r.Kind != "reparto" ||
			r.Manager != "anna@example.com" || r.FinanceRef != "bruno@example.com" {
			t.Errorf("prima riga: %+v", r)
		}
		if !r.HasKind || !r.HasParent || !r.HasManager || !r.HasFinanceRef {
			t.Errorf("le colonne presenti vanno segnate: %+v", r)
		}
		if rows[1].Line != 4 || rows[1].Parent != "CC1" {
			t.Errorf("seconda riga: %+v", rows[1])
		}
	})

	t.Run("intestazioni inglesi, tabulazione automatica", func(t *testing.T) {
		rows, err := Parse("code\tname\n1\tA\n2\tB\n", "")
		if err != nil || len(rows) != 2 || rows[1].Name != "B" {
			t.Fatalf("%v, %+v", err, rows)
		}
		if rows[0].HasKind || rows[0].HasParent || rows[0].HasManager || rows[0].HasFinanceRef {
			t.Errorf("senza quelle colonne non si segna nulla: %+v", rows[0])
		}
	})

	t.Run("separatore indicato", func(t *testing.T) {
		rows, err := Parse("name|code\nA|1\n", "|")
		if err != nil || len(rows) != 1 || rows[0].Code != "1" {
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
		_, err := Parse(c.data, "")
		if err == nil {
			t.Errorf("%s: senza errore", c.name)
			continue
		}
		var ve *engine.ValidationError
		if !errors.As(err, &ve) || ve.Code != c.code {
			t.Errorf("%s: errore %v; atteso %q", c.name, err, c.code)
		}
	}

	t.Run("limite di righe", func(t *testing.T) {
		rows, err := Parse("nome\n"+strings.Repeat("x\n", 5000), "")
		if err != nil || len(rows) != 5000 {
			t.Fatalf("5000 righe sono ammesse: %d, %v", len(rows), err)
		}
	})

	t.Run("il numero di riga conta le righe del file, intestazione compresa", func(t *testing.T) {
		rows, err := Parse("nome\nA\n,\nB\n", "")
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(rows[0].Line, rows[1].Line); got != "2 4" {
			t.Errorf("righe %s; attese 2 4", got)
		}
	})
}
