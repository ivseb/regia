package projects

import (
	"fmt"
	"slices"
	"testing"
)

func TestBriefIdentity(t *testing.T) {
	var original []BriefSource
	for i := 1; i <= 200; i++ {
		original = append(original, BriefSource{i, fmt.Sprintf("Riga %d verifica importo e copertura del contratto numero %d alla scadenza", i, i*3)})
	}
	a := FingerprintBrief(original, "")
	copy := slices.Clone(original)
	for i := range copy {
		copy[i].ID += 2
	}
	copy[1].Text = "  " + copy[1].Text + "   "
	b := FingerprintBrief(copy, "")
	if a.Digest != b.Digest || !slices.Equal(a.Signature, b.Signature) || len(a.Signature) > 256 {
		t.Fatal("rinumerare paragrafi non deve cambiare il contenuto")
	}
	copy[1].Text = "Confermare la data del primo addebito"
	c := FingerprintBrief(copy, "")
	if a.Digest == c.Digest || !overlapBrief(a.Signature, c.Signature) {
		t.Fatal("piccola modifica non riconosciuta")
	}
	unrelated := FingerprintBrief([]BriefSource{{1, "Un piano di migrazione delle agende interne condivise con il personale dei reparti"}}, "")
	if overlapBrief(a.Signature, unrelated.Signature) {
		t.Fatal("falso positivo")
	}
	if briefTitle("  Progetto polizze REV 2.1 ") != briefTitle("Progetto polizze") || briefTitle("Piano 2027") == briefTitle("Piano 2026") {
		t.Fatal("normalizzazione titolo")
	}
}

func TestBriefValidation(t *testing.T) {
	in := briefImport{Mode: "check", Document: ProjectBrief{Title: "Progetto", Kind: "br", Sources: []BriefSource{{1, "Dettagli della richiesta"}}}}
	if !validProjectBrief(&in) {
		t.Fatal("documento valido")
	}
	in.Document.Systems = []BriefRow{{Ref: 2, Text: "Intervento", Application: "ARC-1"}}
	if validProjectBrief(&in) {
		t.Fatal("manca la fonte")
	}
	in.Document.Systems[0].Ref = 1
	in.Document.Systems[0].Key = "WP-2"
	if !validProjectBrief(&in) || in.Document.Systems[0].Key != "" {
		t.Fatal("il riferimento al lavoro creato deve venire solo dal server")
	}
	in.Fingerprint = "??"
	if validProjectBrief(&in) {
		t.Fatal("impronta non valida")
	}
}
