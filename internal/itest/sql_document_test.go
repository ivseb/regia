//go:build devtools

package itest

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// I documenti composti dal database passano al client senza conversione.
// Rileggerli nel tipo dichiarato rileva chiavi sconosciute e tipi sbagliati.
// Il confronto dopo la riscrittura rileva anche campi mancanti e null persi,
// senza vincolare l'ordine delle chiavi prodotto da PostgreSQL.
func requireSQLDocument[T any](t *testing.T, response rawResp) T {
	t.Helper()
	var document T
	response.expect(t, http.StatusOK)
	decoder := json.NewDecoder(strings.NewReader(response.body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		t.Fatalf("%T: %v", document, err)
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	var actual, restored any
	if err := json.Unmarshal([]byte(response.body), &actual); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	if actual == nil || !reflect.DeepEqual(actual, restored) {
		t.Fatalf("il documento SQL non coincide con %T dopo la serializzazione", document)
	}
	return document
}
