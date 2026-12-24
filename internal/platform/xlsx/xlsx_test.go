package xlsx

import (
	"archive/zip"
	"bytes"
	"errors"
	"testing"
	"time"
)

func workbook(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range parts {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestRead(t *testing.T) {
	const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	parts := map[string]string{
		"xl/workbook.xml":            `<workbook ` + ns + `><sheets><sheet name="Uno" sheetId="1" r:id="rId7"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId7" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst ` + ns + `><si><t>Progetto</t></si><si><r><t>due </t></r><r><t>pezzi</t></r></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet ` + ns + `><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row>
			<row r="2"/><row r="3"><c r="B3"><v>46335.5</v></c><c r="C3" t="inlineStr"><is><t>scritto</t></is></c><c r="D3" t="e"><v>#N/A</v></c></row></sheetData></worksheet>`,
	}
	got, err := Read(workbook(t, parts))
	if err != nil || len(got) != 1 || got[0].Name != "Uno" || len(got[0].Rows) != 2 {
		t.Fatalf("%v %+v", err, got)
	}
	if r := got[0].Rows; r[0][0] != "Progetto" || r[0][1] != "" || r[0][2] != "due pezzi" || r[1][2] != "scritto" || r[1][3] != "" {
		t.Errorf("celle: %q", r)
	}
	if at, ok := Date(got[0].Rows[1][1], time.UTC); !ok || at.Format(time.DateTime) != "2026-11-09 12:00:00" {
		t.Errorf("data: %v", at)
	}
	delete(parts, "xl/worksheets/sheet1.xml")
	for _, bad := range [][]byte{[]byte("Progetto;Severity"), workbook(t, parts), workbook(t, map[string]string{"a.txt": "x"})} {
		if _, err := Read(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("doveva rifiutarlo: %v", err)
		}
	}
}
