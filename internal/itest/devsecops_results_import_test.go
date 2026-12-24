//go:build devtools

package itest

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"testing"
	"time"
)

// resultsSheet costruisce un foglio Excel con quelle righe.
func resultsSheet(t *testing.T, rows [][]string) []byte {
	t.Helper()
	var body, out bytes.Buffer
	for _, r := range rows {
		body.WriteString("<row>")
		for i, c := range r {
			fmt.Fprintf(&body, `<c r="%c1" t="inlineStr"><is><t>%s</t></is></c>`, 'A'+i, html.EscapeString(c))
		}
		body.WriteString("</row>")
	}
	z := zip.NewWriter(&out)
	for name, text := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="F" r:id="r1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   "<worksheet><sheetData>" + body.String() + "</sheetData></worksheet>",
	} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func uploadSheets(t *testing.T, who *user, path string, fields map[string]string, sheets [][]byte, want int) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	for i, b := range sheets {
		fw, _ := mw.CreateFormFile("file", fmt.Sprintf("foglio-%d.xlsx", i))
		_, _ = fw.Write(b)
	}
	_ = mw.Close()
	resp, err := who.c.Post(who.base+path, mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		t.Fatalf("%s: stato %d, atteso %d: %s", path, resp.StatusCode, want, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

// TestImportResults importa i fogli di un altro strumento: l'anteprima non scrive, la conferma apre i problemi nella
// parte giusta (a chi ha il permesso, nella sua organizzazione), un foglio nuovo chiude ciò che non c'è più, e il collegamento della pipeline non risulta sano per questo.
func TestImportResults(t *testing.T) {
	p := newPostureEnv(t)
	dso := p.e.a.dso
	libraries := func(at time.Time, rows ...[]string) []byte {
		out := [][]string{{"Progetto", "Branch", "Data scansione", "Severity", "Status", "Pacchetto", "CVE", "Versione consigliata"}}
		for _, r := range rows {
			out = append(out, append([]string{r[0], r[1], at.Format(time.RFC3339), "HIGH", "NEW"}, r[2:]...))
		}
		return resultsSheet(t, out)
	}
	send := func(who *user, path string, choices any, want int, sheets ...[]byte) map[string]any {
		t.Helper()
		fields := map[string]string{}
		if choices != nil {
			b, _ := json.Marshal(choices)
			fields["choices"] = string(b)
		}
		return uploadSheets(t, who, "/api/v1/devsecops/vuln/results"+path, fields, sheets, want)
	}
	open := func(service string) (n int) {
		t.Helper()
		if err := p.e.d.Owner.QueryRow(t.Context(), `select count(*) from findings f join services s on s.tenant_id = f.tenant_id and s.id = f.service_id
			where f.tenant_id = $1 and s.name = $2 and f.source like 'checkmarx%' and f.status = 'open'`, p.e.a.tenantID, service).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// L'orologio del servizio di prova è fermo: una data dopo la sua varrebbe «adesso».
	now := time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)
	first := libraries(now.Add(-2*time.Hour), []string{"shop/web-zeta-api", "main", "Npm-alfa-1.0.0", "CVE-2026-81001", "1.0.1"},
		[]string{"shop/web-zeta-api", "main", "Npm-beta-1.0.0", "CVE-2026-81002", ""}, []string{"shop/nuova-zeta", "production", "Npm-alfa-1.0.0", "CVE-2026-81001", "1.0.1"},
		[]string{"shop/nuova-zeta", "production", "Npm-gamma-1.0.0", "CVE-2026-81003", ""})
	secrets := resultsSheet(t, [][]string{{"Progetto", "Branch", "Data scansione", "Severity", "Regola", "File", "Riga", "Validità", "ID risultato"},
		{"shop/nuova-zeta", "production", now.Add(-2 * time.Hour).Format(time.RFC3339), "HIGH", "cloud-key", "/src/a.ts", "4", "Valid", "z1"}})

	preview := send(dso, "/preview", nil, http.StatusOK, first, secrets)
	parts := postureList(preview, "parts")
	if len(parts) != 2 || parts[0]["known"] != true || parts[0]["service"] != p.webSvc || parts[0]["application_id"] != p.webApp || parts[1]["known"] != false || parts[1]["service"] != "nuova-zeta" {
		t.Fatalf("anteprima: %v", parts)
	}
	if open("nuova-zeta")+open(p.webSvc) != 0 {
		t.Fatal("l'anteprima ha scritto")
	}
	web := map[string]any{"project": "shop/web-zeta-api", "branch": "main", "service": p.webSvc}
	fresh := map[string]any{"project": "shop/nuova-zeta", "branch": "production", "service": "nuova-zeta", "application": p.webApp}
	send(p.e.a.outsider, "/preview", nil, http.StatusForbidden, first)
	if r := send(dso, "", []any{map[string]any{"project": "shop/nuova-zeta", "branch": "production", "service": p.webSvc}, web}, http.StatusUnprocessableEntity, first); r["code"] != "validation.devsecops.import_same_part" {
		t.Errorf("due progetti nella stessa parte: %v", r)
	}
	if r := send(dso, "", []any{web, fresh}, http.StatusOK, first, secrets); r["problems"] != float64(5) || open(p.webSvc) != 2 || open("nuova-zeta") != 3 {
		t.Fatalf("importati: %v, aperti %d e %d", r, open(p.webSvc), open("nuova-zeta"))
	}
	if r := send(dso, "", []any{web, fresh}, http.StatusOK, first, secrets); r["problems"] != float64(0) || r["unchanged"] != float64(3) {
		t.Errorf("lo stesso foglio due volte: %v", r)
	}
	var seen, imported int
	if err := p.e.d.Owner.QueryRow(t.Context(), `select count(*) filter (where s.last_seen_at is not null), count(*) filter (where r.imported) from services s
		join vuln_reports r on r.tenant_id = s.tenant_id and r.service_id = s.id where s.tenant_id = $1 and s.name = 'nuova-zeta'`, p.e.a.tenantID).Scan(&seen, &imported); err != nil || seen != 0 || imported == 0 {
		t.Errorf("un foglio importato vale come una pipeline collegata: visto %d, importati %d, %v", seen, imported, err)
	}
	// Il foglio dopo ha una sola libreria: l'altra risulta corretta. I segreti non c'erano nel foglio e restano.
	second := libraries(now.Add(-time.Hour), []string{"shop/nuova-zeta", "production", "Npm-gamma-1.0.0", "CVE-2026-81003", ""}, []string{"shop/web-zeta-api", "main", "Npm-beta-1.0.0", "CVE-2026-81002", ""})
	send(dso, "", []any{web, fresh}, http.StatusOK, second)
	if open(p.webSvc) != 1 || open("nuova-zeta") != 2 {
		t.Errorf("dopo il secondo foglio: aperti %d e %d", open(p.webSvc), open("nuova-zeta"))
	}
	// Un foglio vecchio riportato dopo non riapre niente.
	send(dso, "", []any{fresh}, http.StatusOK, libraries(now.Add(-3*time.Hour), []string{"shop/nuova-zeta", "production", "Npm-alfa-1.0.0", "CVE-2026-81001", "1.0.1"}))
	if open("nuova-zeta") != 2 {
		t.Errorf("un foglio vecchio ha cambiato lo stato: %d", open("nuova-zeta"))
	}
	// Un'altra organizzazione non vede le parti di questa e non ci scrive.
	other := p.e.b.dso
	for _, x := range postureList(send(other, "/preview", nil, http.StatusOK, first), "parts") {
		if x["known"] != false || x["application"] != "" {
			t.Errorf("l'altra organizzazione vede una parte non sua: %v", x)
		}
	}
	if r := send(other, "", []any{fresh}, http.StatusUnprocessableEntity, first); r["parts"] != nil || open("nuova-zeta") != 2 {
		t.Errorf("l'altra organizzazione ha scritto: %v", r)
	}
	send(p.e.a.outsider, "", []any{web}, http.StatusForbidden, first)
	if r := send(dso, "/preview", nil, http.StatusUnprocessableEntity, []byte("non è un foglio")); r["code"] != "validation.devsecops.import_unreadable" {
		t.Errorf("file illeggibile: %v", r)
	}
}
