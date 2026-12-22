package report

import "testing"

func TestPDaysRifiutaValoriFuoriIntervallo(t *testing.T) {
	if _, err := pDays(4294967297.0); err == nil {
		t.Fatal("4294967297 giorni non entrano in un intero a 32 bit: serve un errore")
	}
	if d, err := pDays(-5); err != nil || d != 1 {
		t.Fatalf("un valore sotto 1 vale 1, ottenuto %d (%v)", d, err)
	}
	if d, err := pDays(30); err != nil || d != 30 {
		t.Fatalf("ottenuto %d (%v)", d, err)
	}
}
