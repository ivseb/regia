package shared

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// WriteJSONCompressed comprime con gzip le risposte grandi (board e backlog con migliaia di
// card) se il client lo accetta.
func WriteJSONCompressed(w http.ResponseWriter, r *http.Request, v any) {
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		WriteJSON(w, http.StatusOK, v)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Add("Vary", "Accept-Encoding")
	w.WriteHeader(http.StatusOK)
	gz := getGzip()
	gz.Reset(w)
	_ = json.NewEncoder(gz).Encode(v)
	_ = gz.Close()
	putGzip(gz)
}

// I compressori si riusano: ogni gzip.NewWriter alloca circa 1,2 MB di stato (con 8 richieste in
// parallelo sul backlog erano il 10% di tutta la memoria allocata, benchmark 2026-11-24). Una
// sync.Pool non basta: con il limite di memoria il garbage collector gira decine di volte al
// secondo e la svuota ogni volta; questa lista di 4 non si svuota.
var gzipFree = make(chan *gzip.Writer, 4)

func getGzip() *gzip.Writer {
	select {
	case gz := <-gzipFree:
		return gz
	default:
		gz, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return gz
	}
}

func putGzip(gz *gzip.Writer) {
	gz.Reset(io.Discard) // non trattiene la risposta (e la connessione) finché aspetta
	select {
	case gzipFree <- gz:
	default:
	}
}
