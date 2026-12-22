// Package schema descrive le tabelle create dalle migrazioni nello schema public.
// I descrittori generati sono di sola lettura per convenzione. I nomi sono quelli
// del catalogo PostgreSQL, senza virgolette né qualificazione.
package schema

// Column conserva il tipo PostgreSQL completo di eventuali dimensioni o precisione.
type Column struct {
	Name     string
	SQLType  string
	Nullable bool
}
