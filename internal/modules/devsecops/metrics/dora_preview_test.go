package metrics

import (
	"errors"
	"testing"

	"regia/internal/engine"
)

func TestSkipPreviewSubject(t *testing.T) {
	if skip, err := skipPreviewSubject(nil); skip || err != nil {
		t.Fatalf("senza errore la riga resta: skip=%v err=%v", skip, err)
	}
	if skip, err := skipPreviewSubject(engine.ErrNotFound); !skip || err != nil {
		t.Fatalf("soggetto inesistente: la riga si salta senza errore, skip=%v err=%v", skip, err)
	}
	boom := errors.New("connessione persa")
	if skip, err := skipPreviewSubject(boom); skip || !errors.Is(err, boom) {
		t.Fatalf("un errore di lettura deve risalire: skip=%v err=%v", skip, err)
	}
}
