package element

import (
	"strconv"
	_ "time/tzdata" // fusi orari inclusi nel binario: le date relative usano il fuso del tenant

	"github.com/jackc/pgx/v5"
)

// Sqlb raccoglie i parametri di una query. set: la query è una risoluzione in id
// (resolveIDs), dove una sottoquery annidata al primo livello si scrive come insieme (inSQL);
// nested: la query contiene una sottoquery annidata.
type Sqlb struct {
	Args   []any
	Set    bool
	Nested bool
}

// Arg aggiunge un parametro e restituisce il suo segnaposto ($1, $2…).
func (b *Sqlb) Arg(v any) string {
	b.Args = append(b.Args, v)
	return "$" + strconv.Itoa(len(b.Args))
}

// ExecArgs sono gli argomenti per eseguire la query. Con una sottoquery annidata si esegue
// senza istruzione preparata, quindi sempre con il piano per i valori veri: il piano generico
// (che Postgres sceglie dalla sesta esecuzione di un'istruzione preparata) non conosce tipi,
// fasi e id della sottoquery, sbaglia il verso dei join (3,5 → 155 ms) e confronta gli elenchi
// di id uno per uno invece che con una tabella hash (benchmark.md, 2026-12-01).
func (b *Sqlb) ExecArgs() []any {
	if b.Nested {
		return append([]any{pgx.QueryExecModeCacheDescribe}, b.Args...)
	}
	return b.Args
}
