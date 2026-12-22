package sqlval_test

import (
	"fmt"
	"math"

	"regia/internal/platform/sqlval"
)

// Int32 rifiuta ciò che una conversione diretta farebbe girare in silenzio, e Nullable
// passa NULL al posto della stringa vuota.
func ExampleInt32() {
	_, err := sqlval.Int32(math.MaxInt32 + 1)
	fmt.Println(err != nil)
	v, _ := sqlval.Int32(42)
	fmt.Println(v)
	fmt.Println(sqlval.Nullable("") == nil, sqlval.Nullable(" ") == nil, sqlval.NullableTrim(" ") == nil)
	// Output:
	// true
	// 42
	// true false true
}
