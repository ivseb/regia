package main

import (
	"strings"
	"testing"
)

// Un modulo diviso in sottopacchetti porta con sé i massimi delle dichiarazioni che sposta:
// il file lungo, la funzione lunga anche se ora è esportata, l'SQL testuale anche se la
// costante che lo compone sta in un altro sottopacchetto. Il file spostato non può allungarsi:
// le righe dell'import e del commento nuovi vanno recuperate.
func TestSplitModuleInheritsLimits(t *testing.T) {
	padding := strings.Repeat("\n", 600)
	long := "{\n" + strings.Repeat("read()\n", 81) + "}\n"
	old := inspectSources(t, map[string]string{
		"internal/modules/area/big.go": "package area\n" + padding + `const open = " where open"
func (s *Service) load(ctx context.Context, tx pgx.Tx) ` + long + `
func list(ctx context.Context, tx pgx.Tx) { tx.Query(ctx, "select 1"+open+filter(), 1) }
func Exposed() {}
var m map[string]any
`,
		"internal/modules/area/uses.go": "package area\nimport \"regia/internal/modules/other\"\nfunc f() { other.Do() }\n",
	})
	next := inspectSources(t, map[string]string{
		"internal/modules/area/low/low.go": "package low\n// Open filtra le righe aperte.\nconst Open = \" where open\"\n// Filter aggiunge il filtro.\nfunc Filter() string { return \"\" }\n",
		"internal/modules/area/high/big.go": "package high\nimport \"regia/internal/modules/area/low\"\n" + padding[2:] + `// Load legge i dati.
func (s *Service) Load(ctx context.Context, tx pgx.Tx) ` + long + `
func list(ctx context.Context, tx pgx.Tx) { tx.Query(ctx, "select 1"+low.Open+low.Filter(), 1) }
func Exposed() {}
var m map[string]any
`,
		"internal/modules/area/high/uses.go": "package high\nimport \"regia/internal/modules/other\"\nfunc f() { other.Do() }\n",
		"internal/modules/area/area.go":      "package area\n",
	})
	split := splitFamily(old, next)
	if split["internal/modules/area/high"] != "internal/modules/area" || split["internal/modules/area/low"] != "internal/modules/area" {
		t.Fatal(split)
	}
	if err := next.sqlInventory().rehomed(split).within(old.sqlInventory()); err != nil {
		t.Fatal(err)
	}
	if next.sqlInventory().within(old.sqlInventory()) == nil {
		t.Fatal("senza la famiglia lo spostamento deve sembrare SQL nuovo")
	}
	budget := old.Limits.inherited(split, next.Limits, old.moduleUses, next.moduleUses)
	if err := next.Limits.within(budget); err != nil {
		t.Fatal(err)
	}
	if next.Limits.within(old.Limits) == nil {
		t.Fatal("senza la famiglia le voci nuove superano i massimi")
	}
}

// L'eredità non crea capienza: SQL nuovo, una funzione lunga nuova o un simbolo di un'altra
// area che il pacchetto d'origine non usava restano fuori dai massimi.
func TestSplitModuleDoesNotGrow(t *testing.T) {
	long := "{\n" + strings.Repeat("read()\n", 81) + "}\n"
	old := inspectSources(t, map[string]string{
		"internal/modules/area/a.go": "package area\nimport \"regia/internal/modules/other\"\nfunc f(ctx context.Context, tx pgx.Tx) { tx.Query(ctx, \"select 1\", 1); other.Do() }\n",
	})
	for name, src := range map[string]string{
		"SQL nuovo":       "package sub\nfunc f(ctx context.Context, tx pgx.Tx) { tx.Query(ctx, \"select 1\", 1); tx.Query(ctx, \"select 2\", 1) }\n",
		"funzione lunga":  "package sub\nfunc g() " + long,
		"simbolo esterno": "package sub\nimport \"regia/internal/modules/other\"\nfunc f() { other.Undo() }\n",
	} {
		next := inspectSources(t, map[string]string{"internal/modules/area/sub/a.go": src, "internal/modules/area/area.go": "package area\n"})
		split := splitFamily(old, next)
		sqlErr := next.sqlInventory().rehomed(split).within(old.sqlInventory())
		limitErr := next.Limits.within(old.Limits.inherited(split, next.Limits, old.moduleUses, next.moduleUses))
		if sqlErr == nil && limitErr == nil {
			t.Errorf("%s: doveva superare i massimi", name)
		}
	}
}
