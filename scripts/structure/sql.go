package main

import (
	"fmt"
	"go/ast"
	"slices"
	"strings"
)

// La misura conta i punti in cui si passa il testo al driver, anche se arriva
// da una costante, da un parametro o da una funzione. Una chiamata vale sempre
// uno, anche con più istruzioni nella stringa o più chiamate sulla stessa riga.
// Per i lotti conta Queue. SendBatch e la lettura dei risultati non aggiungono SQL.
func sqlCalls(file *ast.File) int {
	return countCalls(file, nil)
}

func countCalls(file *ast.File, record func(string, ast.Expr)) int {
	count := 0
	for node := range ast.Preorder(file) {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			continue
		}
		method, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if ok && takesSQL(file, method, len(call.Args)) {
			count++
			if record != nil {
				i := 1
				if method.Sel.Name == "Queue" {
					i = 0
				}
				record(method.Sel.Name, call.Args[i])
			}
		}
	}
	return count
}

// Il criterio è sintattico e segue le firme di pgx e pgconn. I primi due
// argomenti delle chiamate ordinarie sono contesto e testo. URL.Query e i
// metodi di lettura o callback di un lotto hanno al massimo un argomento.
func takesSQL(file *ast.File, method *ast.SelectorExpr, args int) bool {
	switch method.Sel.Name {
	case "Exec", "Query", "QueryRow", "ExecContext", "QueryContext", "QueryRowContext":
		return args >= 2
	case "Queue":
		return args >= 1 && sqlReceiver(file, method.X, "Batch")
	case "Prepare":
		// Prepare dei calendari è senza argomenti. Gli strumenti AI e la
		// preparazione dei test ne prendono quattro, come pgconn.PgConn.
		return args == 3 || args == 4 && sqlReceiver(file, method.X, "PgConn")
	case "PrepareContext":
		return args == 2
	case "CopyFrom", "CopyTo", "SendPrepare":
		// pgconn accetta il testo del COPY. Il CopyFrom di pgx prende
		// quattro argomenti, con tabella e colonne passate separatamente.
		return args == 3
	case "ExecParams":
		return args == 5 || args == 6
	case "SendQueryParams":
		return args == 5
	}
	return false
}

// Per i nomi ambigui si cerca il tipo del ricevente nelle dichiarazioni
// esplicite del file. Non serve compilare il pacchetto o risolvere gli import.
// Un alias assegnato altrove o un campo dichiarato in un altro file può sfuggire.
func sqlReceiver(file *ast.File, receiver ast.Expr, kind string) bool {
	if sqlType(receiver, kind) {
		return true
	}
	var name string
	switch x := ast.Unparen(receiver).(type) {
	case *ast.Ident:
		name = x.Name
	case *ast.SelectorExpr:
		name = x.Sel.Name
	default:
		return false
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && (receiver.Pos() < fn.Pos() || receiver.Pos() > fn.End()) {
			continue
		}
		for node := range ast.Preorder(decl) {
			if declaresSQLType(node, name, kind) {
				return true
			}
		}
	}
	return false
}

func declaresSQLType(node ast.Node, name, kind string) bool {
	switch d := node.(type) {
	case *ast.Field:
		for _, id := range d.Names {
			if id.Name == name && sqlType(d.Type, kind) {
				return true
			}
		}
	case *ast.ValueSpec:
		for i, id := range d.Names {
			if id.Name == name && (sqlType(d.Type, kind) || i < len(d.Values) && sqlType(d.Values[i], kind)) {
				return true
			}
		}
	case *ast.AssignStmt:
		for i, lhs := range d.Lhs {
			if isIdent(lhs, name) && i < len(d.Rhs) && sqlType(d.Rhs[i], kind) {
				return true
			}
		}
	}
	return false
}

func sqlType(expr ast.Expr, kind string) bool {
	switch x := ast.Unparen(expr).(type) {
	case *ast.UnaryExpr:
		return sqlType(x.X, kind)
	case *ast.StarExpr:
		return sqlType(x.X, kind)
	case *ast.CompositeLit:
		return sqlType(x.Type, kind)
	case *ast.CallExpr:
		if isIdent(x.Fun, "new") && len(x.Args) == 1 {
			return sqlType(x.Args[0], kind)
		}
		return sqlType(x.Fun, kind)
	case *ast.SelectorExpr:
		return x.Sel.Name == kind
	}
	return false
}

// Il massimo per pacchetto da solo consentirebbe di sostituire una query con
// un'altra. Il confronto con Git conserva anche l'espressione passata al driver.
// Per una variabile vede il nome e non il testo calcolato a tempo di esecuzione.
type sqlUse struct{ pkg, method, expression string }
type sqlInventory map[sqlUse][]string

func (r *report) handwrittenSQL(file *ast.File, path, pkg string, src []byte) int {
	if r.sql == nil {
		r.sql = sqlInventory{}
	}
	return countCalls(file, func(method string, expr ast.Expr) {
		key := sqlUse{pkg, method, string(src[expr.Pos()-file.FileStart : expr.End()-file.FileStart])}
		r.sql[key] = append(r.sql[key], path)
	})
}

func (current sqlInventory) within(previous sqlInventory) error {
	var added []string
	for k, files := range current {
		if extra := len(files) - len(previous[k]); extra > 0 {
			added = append(added, fmt.Sprintf("%s: %s (+%d)", strings.Join(slices.Compact(files), ", "), k.method, extra))
		}
	}
	if len(added) == 0 {
		return nil
	}
	slices.Sort(added)
	return fmt.Errorf("nuove chiamate SQL testuali, usare sqlc:\n%s", strings.Join(added, "\n"))
}
