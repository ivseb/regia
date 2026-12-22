package fields

import (
	"encoding/json"
	"reflect"
)

// SameValue dice se due valori di campo sono uguali, anche quando uno è vuoto e l'altro assente.
func SameValue(a, b any) bool {
	if IsEmptyValue(a) && IsEmptyValue(b) {
		return true
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) == string(jb) {
		return true
	}
	return reflect.DeepEqual(a, b)
}
