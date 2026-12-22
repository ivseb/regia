package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/doc"
	"go/doc/comment"
	"go/printer"
	"go/token"
	"html"
	"path"
	"strings"
)

// site raccoglie ciò che serve per rendere i collegamenti tra le pagine.
type site struct {
	module string
	pkgs   []*pkgInfo
	pages  map[string]*pkgInfo // import path → pacchetto con pagina
}

func newSite(module string, pkgs []*pkgInfo) *site {
	s := &site{module: module, pkgs: pkgs, pages: map[string]*pkgInfo{}}
	for _, p := range pkgs {
		if !p.Generated {
			s.pages[p.ImportPath] = p
		}
	}
	return s
}

func esc(s string) string { return html.EscapeString(s) }

func specHasComment(s ast.Spec) bool {
	switch v := s.(type) {
	case *ast.ValueSpec:
		return v.Doc != nil || v.Comment != nil
	case *ast.TypeSpec:
		return v.Doc != nil || v.Comment != nil
	}
	return false
}

// relRoot è il prefisso per risalire dalla pagina di un pacchetto alla radice dell'uscita.
func relRoot(dir string) string {
	return strings.Repeat("../", strings.Count(dir, "/")+1)
}

// commentHTML rende un commento di documentazione; i collegamenti [Nome] vanno alle ancore della
// pagina o alle pagine degli altri pacchetti del repository, mai fuori.
func (s *site) commentHTML(p *pkgInfo, text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	pr := p.Doc.Printer()
	pr.DocLinkURL = func(l *comment.DocLink) string {
		anchor := l.Name
		if l.Recv != "" {
			anchor = l.Recv + "." + l.Name
		}
		if anchor != "" {
			anchor = "#" + anchor
		}
		if l.ImportPath == "" || l.ImportPath == p.ImportPath {
			return anchor
		}
		if _, ok := s.pages[l.ImportPath]; !ok {
			return ""
		}
		return relRoot(p.Dir) + strings.TrimPrefix(l.ImportPath, s.module+"/") + "/index.html" + anchor
	}
	return string(pr.HTML(p.Doc.Parser().Parse(text)))
}

var printCfg = printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}

// signature stampa una dichiarazione senza commento di testa e senza corpo.
func signature(fset *token.FileSet, decl ast.Decl) string {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		c := *d
		c.Doc, c.Body = nil, nil
		decl = &c
	case *ast.GenDecl:
		c := *d
		c.Doc = nil
		decl = &c
	}
	var buf bytes.Buffer
	if err := printCfg.Fprint(&buf, fset, decl); err != nil {
		return fmt.Sprintf("// errore di stampa: %v", err)
	}
	return buf.String()
}

// exampleCode stampa il codice di un esempio senza le graffe della funzione che lo contiene.
func exampleCode(fset *token.FileSet, ex *doc.Example) string {
	var buf bytes.Buffer
	node := any(ex.Code)
	if len(ex.Comments) > 0 {
		node = &printer.CommentedNode{Node: ex.Code, Comments: ex.Comments}
	}
	if err := printCfg.Fprint(&buf, fset, node); err != nil {
		return fmt.Sprintf("// errore di stampa: %v", err)
	}
	out := buf.String()
	if _, ok := ex.Code.(*ast.BlockStmt); !ok {
		return out
	}
	out = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(out), "{"), "}")
	lines := strings.Split(strings.Trim(out, "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimPrefix(l, "\t")
	}
	return strings.Join(lines, "\n")
}

// position è il «file:riga» di una dichiarazione.
func position(fset *token.FileSet, pos token.Pos) string {
	p := fset.Position(pos)
	return fmt.Sprintf("%s:%d", path.Clean(p.Filename), p.Line)
}
