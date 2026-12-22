package strictjson_test

import (
	"fmt"
	"strings"

	"regia/internal/platform/strictjson"
)

// DecodePatch distingue un campo assente da uno esplicitamente null: Go da solo non lo sa dire,
// perché in entrambi i casi il campo resta al valore zero. Le chiavi si leggono in minuscolo.
func ExampleDecodePatch() {
	var in struct {
		Name  string  `json:"name"`
		Owner *string `json:"owner"`
		Done  bool    `json:"done"`
	}
	patch, err := strictjson.DecodePatch(strings.NewReader(`{"name":"Piano","owner":null,"done":false}`), &in)
	fmt.Println(err)
	for _, k := range []string{"name", "owner", "done", "note"} {
		isNull, present := patch[k]
		fmt.Println(k, "presente:", present, "null:", isNull)
	}
	_, err = strictjson.DecodePatch(strings.NewReader(`{"name":"A","name":"B"}`), &in)
	fmt.Println(err)
	// Output:
	// <nil>
	// name presente: true null: false
	// owner presente: true null: true
	// done presente: true null: false
	// note presente: false null: false
	// JSON: duplicate key
}
