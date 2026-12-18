package requirements

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

var today = time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)

func dayOf(s string) *time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return &t
}

func strp(s string) *string { return &s }

// cell è una riga con la sua cella su un impatto vivo; le prove cambiano solo ciò che le interessa.
func cell(req, impact string, mod func(r *cellRow)) cellRow {
	r := cellRow{ReqID: req, ReqKey: "REQ-" + req, Title: "Titolo " + req, Scope: "application", Stage: StageAccepted,
		ImpactID: "i-" + impact, ImpactKey: "IMP-" + impact, Application: "App " + impact, CellID: "c-" + req + impact}
	if mod != nil {
		mod(&r)
	}
	return r
}

func TestCellRowRelevance(t *testing.T) {
	cases := []struct {
		name          string
		mod           func(r *cellRow)
		hasCell, rele bool
	}{
		{"cella viva", nil, true, true},
		{"nessuna cella", func(r *cellRow) { r.CellID = "" }, false, false},
		{"nessun impatto", func(r *cellRow) { r.ImpactID = "" }, false, false},
		{"impatto eliminato", func(r *cellRow) { r.ImpactDeleted = "x" }, false, false},
		{"impatto annullato", func(r *cellRow) { r.ImpactCat = "cancelled" }, true, false},
		{"cella non applicabile", func(r *cellRow) { r.Status = "not_applicable" }, true, false},
		{"requisito non applicabile", func(r *cellRow) { r.Stage = StageNotApplicable }, true, false},
	}
	for _, c := range cases {
		r := cell("1", "1", c.mod)
		if r.hasCell() != c.hasCell || r.relevant() != c.rele {
			t.Errorf("%s: hasCell %v, relevant %v", c.name, r.hasCell(), r.relevant())
		}
	}
}

func TestCellRowExceptions(t *testing.T) {
	yesterday, tomorrow := dayOf("2026-06-09"), dayOf("2026-06-11")
	cases := []struct {
		name           string
		mod            func(r *cellRow)
		valid, expired bool
	}{
		{"nessuna deroga", nil, false, false},
		{"approvata e in vigore", func(r *cellRow) { r.ExceptionID, r.ExceptionStage, r.ExpiresOn = strp("e"), "approved", tomorrow }, true, false},
		{"scade oggi: ancora in vigore", func(r *cellRow) { r.ExceptionID, r.ExceptionStage, r.ExpiresOn = strp("e"), "approved", &today }, true, false},
		{"approvata ma scaduta", func(r *cellRow) { r.ExceptionID, r.ExceptionStage, r.ExpiresOn = strp("e"), "approved", yesterday }, false, true},
		{"chiusa dal job", func(r *cellRow) { r.ExceptionID, r.ExceptionStage, r.ExpiresOn = strp("e"), "expired", yesterday }, false, true},
		{"scaduta ma la cella è verificata", func(r *cellRow) {
			r.ExceptionID, r.ExceptionStage, r.ExpiresOn, r.Progress = strp("e"), "expired", yesterday, "verified"
		}, false, false},
		{"approvata senza data", func(r *cellRow) { r.ExceptionID, r.ExceptionStage = strp("e"), "approved" }, false, false},
		{"rifiutata", func(r *cellRow) { r.ExceptionID, r.ExceptionStage, r.ExpiresOn = strp("e"), "rejected", tomorrow }, false, false},
	}
	for _, c := range cases {
		r := cell("1", "1", c.mod)
		if r.exceptionValid(today) != c.valid || r.exceptionExpired(today) != c.expired {
			t.Errorf("%s: valid %v, expired %v", c.name, r.exceptionValid(today), r.exceptionExpired(today))
		}
	}
}

func TestCellRowStatus(t *testing.T) {
	valid := func(r *cellRow) {
		r.ExceptionID, r.ExceptionStage, r.ExpiresOn = strp("e"), "approved", dayOf("2026-12-31")
	}
	expired := func(r *cellRow) {
		r.ExceptionID, r.ExceptionStage, r.ExpiresOn = strp("e"), "approved", dayOf("2026-01-01")
	}
	cases := []struct {
		name string
		mod  func(r *cellRow)
		want string
	}{
		{"da realizzare", nil, "open"},
		{"proposto", func(r *cellRow) { r.Stage = StageProposed }, "proposed"},
		{"da verificare", func(r *cellRow) { r.Progress = "to_verify" }, "to_verify"},
		{"verificato", func(r *cellRow) { r.Progress = "verified" }, "verified"},
		{"verificato vince sul proposto", func(r *cellRow) { r.Progress, r.Stage = "verified", StageProposed }, "verified"},
		{"in deroga", func(r *cellRow) { valid(r); r.Progress = "waived" }, "waived"},
		{"deroga scaduta: torna aperta", func(r *cellRow) { expired(r); r.Progress = "waived" }, "open"},
		{"in deroga senza deroga", func(r *cellRow) { r.Progress = "waived" }, "open"},
		{"cella non applicabile", func(r *cellRow) { r.Status = "not_applicable"; r.Progress = "verified" }, "not_applicable"},
		{"requisito non applicabile", func(r *cellRow) { r.Stage = StageNotApplicable }, "not_applicable"},
	}
	for _, c := range cases {
		if got := cell("1", "1", c.mod).status(today); got != c.want {
			t.Errorf("%s: status = %q; atteso %q", c.name, got, c.want)
		}
	}
}

func TestStageStatus(t *testing.T) {
	want := map[string]string{
		StageProposed: "proposed", StageAccepted: "open", StageImplementing: "open", StageToVerify: "to_verify",
		StageVerified: "verified", StageWaived: "waived", StageNotApplicable: "not_applicable", "": "open", "boh": "open",
	}
	for stage, w := range want {
		if got := stageStatus(stage); got != w {
			t.Errorf("stageStatus(%q) = %q; atteso %q", stage, got, w)
		}
	}
	// Ogni stato di cella ha un'etichetta e un posto nella graduatoria del peggiore.
	for st := range statusRank {
		if StatusLabels[st] == "" {
			t.Errorf("manca l'etichetta di %q", st)
		}
	}
}

func TestSummarizePerCell(t *testing.T) {
	rows := []cellRow{
		cell("1", "1", func(r *cellRow) { r.Progress = "verified" }),
		cell("2", "1", nil), // aperta
		cell("2", "2", func(r *cellRow) { r.Progress = "to_verify" }), // da verificare
		cell("3", "1", func(r *cellRow) { r.Stage = StageProposed }),  // proposta: conta tra le aperte
		cell("4", "1", func(r *cellRow) {
			r.Progress, r.ExceptionID, r.ExceptionStage, r.ExpiresOn = "waived", strp("e"), "approved", dayOf("2026-12-31")
		}),
		cell("5", "1", func(r *cellRow) { r.ImpactCat = "cancelled" }), // impatto annullato: non conta
		cell("6", "1", func(r *cellRow) { r.Status = "not_applicable" }),
		cell("7", "1", func(r *cellRow) { r.CellID = "" }), // senza cella: non conta per impatto
		cell("8", "1", func(r *cellRow) {
			r.ExceptionID, r.ExceptionStage, r.ExpiresOn, r.Progress = strp("e"), "approved", dayOf("2026-01-01"), "waived"
		}), // deroga scaduta: aperta e segnalata
	}
	sum := summarize(rows, today, true)
	if sum.Total != 6 || sum.Open != 3 || sum.ToVerify != 1 || sum.Verified != 1 || sum.Waived != 1 || sum.ExpiredExceptions != 1 {
		t.Errorf("conteggi: %+v", sum)
	}
	if sum.Ready {
		t.Error("con requisiti aperti non si è pronti")
	}
	var missing []string
	for _, m := range sum.Missing {
		missing = append(missing, fmt.Sprintf("%s/%s/%s/%s", m.Key, m.Status, m.Impact, m.Application))
	}
	want := "REQ-2/open/IMP-1/App 1 REQ-2/to_verify/IMP-2/App 2 REQ-3/proposed/IMP-1/App 1 REQ-8/open/IMP-1/App 1"
	if got := strings.Join(missing, " "); got != want {
		t.Errorf("mancanti:\n%s\natteso:\n%s", got, want)
	}
	if sum.Missing[0].StatusLabel != "Da realizzare" {
		t.Errorf("etichetta: %q", sum.Missing[0].StatusLabel)
	}
}

func TestSummarizePerRequest(t *testing.T) {
	rows := []cellRow{
		// REQ-1: due celle, la peggiore è «da verificare».
		cell("1", "1", func(r *cellRow) { r.Progress = "verified" }),
		cell("1", "2", func(r *cellRow) { r.Progress = "to_verify" }),
		// REQ-2: verificato su tutte le celle.
		cell("2", "1", func(r *cellRow) { r.Progress = "verified" }),
		cell("2", "2", func(r *cellRow) { r.Progress = "verified" }),
		// REQ-3: una cella aperta e una in deroga: aperto.
		cell("3", "1", func(r *cellRow) {
			r.Progress, r.ExceptionID, r.ExceptionStage, r.ExpiresOn = "waived", strp("e"), "approved", dayOf("2026-12-31")
		}),
		cell("3", "2", nil),
		// REQ-4: di applicazione e senza celle: non conta.
		cell("4", "1", func(r *cellRow) { r.CellID = "" }),
		// REQ-5: di progetto e senza celle: conta con lo stato del suo stadio.
		cell("5", "1", func(r *cellRow) { r.CellID, r.Scope, r.Stage = "", "project", StageVerified }),
		// REQ-6: di progetto e senza celle, ancora da accettare.
		cell("6", "1", func(r *cellRow) { r.CellID, r.Scope, r.Stage = "", "project", StageProposed }),
		// REQ-7: non applicabile come requisito.
		cell("7", "1", func(r *cellRow) { r.Stage = StageNotApplicable }),
		// REQ-8: tutte le celle annullate, di applicazione: non conta.
		cell("8", "1", func(r *cellRow) { r.ImpactCat = "cancelled" }),
		// REQ-9: deroga scaduta su una cella: il requisito è aperto e la deroga conta.
		cell("9", "1", func(r *cellRow) {
			r.Progress, r.ExceptionID, r.ExceptionStage, r.ExpiresOn = "waived", strp("e"), "expired", dayOf("2026-01-01")
		}),
	}
	sum := summarize(rows, today, false)
	if sum.Total != 6 || sum.Open != 3 || sum.ToVerify != 1 || sum.Verified != 2 || sum.Waived != 0 || sum.ExpiredExceptions != 1 {
		t.Errorf("conteggi: %+v", sum)
	}
	var keys []string
	for _, m := range sum.Missing {
		keys = append(keys, m.Key+"/"+m.Status)
		if m.Impact != "" || m.Application != "" {
			t.Errorf("per requisito non si indica l'impatto: %+v", m)
		}
	}
	if got := strings.Join(keys, " "); got != "REQ-1/to_verify REQ-3/open REQ-6/proposed REQ-9/open" {
		t.Errorf("mancanti: %s", got)
	}
}

func TestSummarizeReady(t *testing.T) {
	if sum := summarize(nil, today, true); !sum.Ready || sum.Total != 0 || sum.Missing == nil {
		t.Errorf("senza righe si è pronti e l'elenco non è nil: %+v", sum)
	}
	rows := []cellRow{
		cell("1", "1", func(r *cellRow) { r.Progress = "verified" }),
		cell("2", "1", func(r *cellRow) {
			r.Progress, r.ExceptionID, r.ExceptionStage, r.ExpiresOn = "waived", strp("e"), "approved", dayOf("2026-12-31")
		}),
	}
	for _, perCell := range []bool{true, false} {
		if sum := summarize(rows, today, perCell); !sum.Ready || len(sum.Missing) != 0 || sum.Total != 2 {
			t.Errorf("perCell=%v: verificati e in deroga non fermano il rilascio: %+v", perCell, sum)
		}
	}
}

func TestMissingMessage(t *testing.T) {
	mk := func(n int) []MissingItem {
		var ms []MissingItem
		for i := 1; i <= n; i++ {
			ms = append(ms, MissingItem{Key: fmt.Sprintf("R-%d", i), Title: fmt.Sprintf("t%d", i), StatusLabel: "Da Verificare"})
		}
		return ms
	}
	if got := missingMessage(mk(1)); got != "requisiti non verificati né in deroga: R-1 «t1» (da verificare)" {
		t.Errorf("uno: %q", got)
	}
	if got := missingMessage(mk(5)); strings.Contains(got, " e altri") || strings.Count(got, "«") != 5 {
		t.Errorf("cinque stanno tutti: %q", got)
	}
	got := missingMessage(mk(8))
	if !strings.HasSuffix(got, "R-5 «t5» (da verificare) e altri 3") || strings.Contains(got, "R-6") {
		t.Errorf("otto: %q", got)
	}
	if MissingMessage(mk(2)) != missingMessage(mk(2)) {
		t.Error("MissingMessage è missingMessage")
	}
}

func TestRowHasStatus(t *testing.T) {
	r := &MatrixRow{Status: "open", Cells: []*MatrixCell{nil, {Status: "verified"}}}
	if !rowHasStatus(r, "open") || !rowHasStatus(r, "verified") {
		t.Error("lo stato della riga o di una cella")
	}
	if rowHasStatus(r, "waived") || rowHasStatus(&MatrixRow{}, "open") {
		t.Error("stato assente")
	}
}

func TestMatrixWriteCSV(t *testing.T) {
	until := "2026-12-31"
	m := &Matrix{
		Columns: []MatrixColumn{{ImpactKey: "IMP-1", Application: "CRM"}, {ImpactKey: "IMP-2", Application: "Portale"}},
		Rows: []MatrixRow{
			{Key: "REQ-1", Title: "Cifratura; a riposo", Scope: "application", Category: "dati", Origin: "catalog", Phase: "Aperto", Status: "open",
				Cells: []*MatrixCell{{Status: "waived", ExpiresOn: &until}, nil}},
			{Key: "REQ-2", Title: `Titolo con "virgolette"`, Scope: "project", Origin: "manual", Status: "verified",
				Cells: []*MatrixCell{{Status: "verified"}, {Status: "to_verify"}}},
		},
	}
	var buf bytes.Buffer
	if err := m.WriteCSV(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "\xEF\xBB\xBF") {
		t.Error("manca il BOM per Excel")
	}
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(out, "\xEF\xBB\xBF")), "\n")
	want := []string{
		"Requisito;Titolo;Ambito;Categoria;Origine;Fase;Stato;IMP-1 CRM;IMP-2 Portale",
		`REQ-1;"Cifratura; a riposo";Applicazione;dati;catalogo;Aperto;Da realizzare;In deroga fino al 2026-12-31;`,
		`REQ-2;"Titolo con ""virgolette""";Progetto;;manuale;;Verificato;Verificato;Da verificare`,
	}
	if len(lines) != len(want) {
		t.Fatalf("righe: %d\n%s", len(lines), out)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("riga %d:\n%s\natteso:\n%s", i, lines[i], want[i])
		}
	}
}
