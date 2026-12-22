package knowledge

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

// sameJSON verifica che due valori producano lo stesso JSON, indipendentemente dall'ordine delle chiavi.
func sameJSON(t *testing.T, got, want any) {
	t.Helper()
	g, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	w, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var gv, wv any
	if err := json.Unmarshal(g, &gv); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(w, &wv); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gv, wv) {
		t.Fatalf("JSON diverso:\n ottenuto %s\n atteso   %s", g, w)
	}
}

func TestReviewPolicyRulesJSON(t *testing.T) {
	want := map[string]any{
		"outcomes": map[string]string{"approve": "Approvata", "reject": "Bozza", "defer": "Bozza"},
		"rules": []map[string]any{{"when": map[string]any{}, "steps": []map[string]any{
			{"approvers": []map[string]string{{"role": RoleReviewer}}},
			{"approvers": []map[string]string{{"role": RoleApprover}}},
		}}},
	}
	sameJSON(t, newReviewPolicyRules(), want)
}

func TestNoticePayloadsJSON(t *testing.T) {
	sameJSON(t, inlineNotice{"inline_reply", "t1", "estratto", "frase", true},
		map[string]any{"event": "inline_reply", "thread_id": "t1", "excerpt": "estratto", "quote": "frase", "inline": true})
	sameJSON(t, inlineStateNotice{"inline_resolved", "t1", "frase", true},
		map[string]any{"event": "inline_resolved", "thread_id": "t1", "quote": "frase", "inline": true})
	sameJSON(t, readingNotice{"reading_reminder", 3, "Lettura", "2026-12-31"},
		map[string]any{"event": "reading_reminder", "version": 3, "name": "Lettura", "due": "2026-12-31"})
	// Senza scadenza la chiave «due» non c'è.
	sameJSON(t, readingNotice{"reading_requested", 2, "Lettura", ""},
		map[string]any{"event": "reading_requested", "version": 2, "name": "Lettura"})
}

func TestSpaceUpdatePayloadJSON(t *testing.T) {
	access, archived := "restricted", true
	sameJSON(t, spaceUpdatePayload{}, map[string]any{})
	sameJSON(t, spaceUpdatePayload{Access: &access, Archived: &archived}, map[string]any{"access": "restricted", "archived": true})
}

// Il file di descrizione dello zip si scrive con le chiavi in ordine alfabetico, come quando era una mappa.
func TestExportManifestKeyOrder(t *testing.T) {
	pages := []manifestPage{{Path: "a.md", Key: "DOC-1", Title: "A", Version: 2}}
	got, err := json.MarshalIndent(exportManifest{Format: "regia-markdown/1", Space: "DOC", Exported: "2026-01-02T03:04:05Z", ApprovedOnly: true, Pages: pages}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.MarshalIndent(map[string]any{"format": "regia-markdown/1", "space": "DOC", "exported": "2026-01-02T03:04:05Z",
		"approved_only": true, "pages": pages}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("manifest diverso:\n%s\n%s", got, want)
	}
}

func TestDocumentPointsJSON(t *testing.T) {
	// L'elenco vuoto dei punti resta «[]», non «null».
	var d Document
	if err := json.Unmarshal([]byte(`[]`), &d.Points); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(d.Points)
	if string(b) != "[]" {
		t.Fatalf("punti: %s", b)
	}
}
