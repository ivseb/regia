package api

import (
	"fmt"
	"slices"
	"testing"
)

func TestBriefIdentity(t *testing.T) {
	var original []briefSource
	for i := 1; i <= 200; i++ {
		original = append(original, briefSource{i, fmt.Sprintf("Riga %d verifica importo e copertura del contratto numero %d alla scadenza", i, i*3)})
	}
	a := fingerprintBrief(original, "")
	copy := slices.Clone(original)
	for i := range copy {
		copy[i].ID += 2
	}
	copy[1].Text = "  " + copy[1].Text + "   "
	b := fingerprintBrief(copy, "")
	if a.digest != b.digest || !slices.Equal(a.signature, b.signature) || len(a.signature) > 256 {
		t.Fatal("rinumerare paragrafi non deve cambiare il contenuto")
	}
	copy[1].Text = "Confermare la data del primo addebito"
	c := fingerprintBrief(copy, "")
	if a.digest == c.digest || !overlapBrief(a.signature, c.signature) {
		t.Fatal("piccola modifica non riconosciuta")
	}
	unrelated := fingerprintBrief([]briefSource{{1, "Un piano di migrazione delle agende interne condivise con il personale dei reparti"}}, "")
	if overlapBrief(a.signature, unrelated.signature) {
		t.Fatal("falso positivo")
	}
	if briefTitle("  Progetto polizze REV 2.1 ") != briefTitle("Progetto polizze") || briefTitle("Piano 2027") == briefTitle("Piano 2026") {
		t.Fatal("normalizzazione titolo")
	}
}

func TestBriefValidation(t *testing.T) {
	in := briefImport{Mode: "check", Document: projectBrief{Title: "Progetto", Kind: "br", Sources: []briefSource{{1, "Dettagli della richiesta"}}}}
	if !validProjectBrief(&in) {
		t.Fatal("documento valido")
	}
	in.Document.Systems = []briefRow{{Ref: 2, Text: "Intervento", Application: "ARC-1"}}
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
