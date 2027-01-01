package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// source è il pacchetto di un'area, già letto e controllato nei tipi.
type source struct {
	root  string
	fset  *token.FileSet
	pkg   *types.Package
	files []*ast.File
	info  *types.Info
	decls map[*types.Func]*ast.FuncDecl
	// locals sono le variabili locali assegnate una volta sola, con il loro valore (routes.go).
	locals   map[types.Object]ast.Expr
	imported map[string]*source
}

type listedPackage struct {
	ImportPath string
	Dir        string
	Export     string
	GoFiles    []string
	Error      *struct{ Err string }
}

// load legge i sorgenti del pacchetto e prende i tipi delle dipendenze dai
// file di esportazione del compilatore: così non serve ricontrollare dai
// sorgenti le centinaia di pacchetti che il pacchetto importa.
func load(root, dir string) (*source, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	listed, err := goList(root, "./"+dir)
	if err != nil {
		return nil, err
	}
	target := listed[len(listed)-1]
	exports := map[string]string{}
	for _, l := range listed {
		if l.Export != "" {
			exports[l.ImportPath] = l.Export
		}
	}
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		file, ok := exports[path]
		if !ok {
			return nil, fmt.Errorf("nessun file di esportazione per %s", path)
		}
		return os.Open(file)
	})
	files, err := parseFiles(fset, target)
	if err != nil {
		return nil, err
	}
	info := newInfo()
	var first error
	conf := types.Config{Importer: imp, Error: func(err error) {
		if first == nil {
			first = err
		}
	}}
	pkg, _ := conf.Check(target.ImportPath, fset, files, info)
	if first != nil {
		return nil, fmt.Errorf("controllo dei tipi di %s: %w", target.ImportPath, first)
	}
	s := &source{root: root, fset: fset, pkg: pkg, files: files, info: info, decls: map[*types.Func]*ast.FuncDecl{}}
	for _, f := range files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				if fn, ok := info.Defs[fd.Name].(*types.Func); ok {
					s.decls[fn] = fd
				}
			}
		}
	}
	return s, nil
}

func newInfo() *types.Info {
	return &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Instances:  map[*ast.Ident]types.Instance{},
	}
}

func parseFiles(fset *token.FileSet, target listedPackage) ([]*ast.File, error) {
	var files []*ast.File
	for _, name := range target.GoFiles {
		f, err := parser.ParseFile(fset, filepath.Join(target.Dir, name), nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// goList elenca il pacchetto e le sue dipendenze, il pacchetto richiesto per ultimo.
func goList(root, pattern string) ([]listedPackage, error) {
	cmd := exec.Command("go", "list", "-deps", "-export", "-json=ImportPath,Dir,Export,GoFiles,Error", pattern)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, strings.TrimSpace(stderr.String()))
	}
	var all []listedPackage
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var l listedPackage
		if err := dec.Decode(&l); err != nil {
			return nil, err
		}
		if l.Error != nil {
			return nil, fmt.Errorf("%s: %s", l.ImportPath, l.Error.Err)
		}
		all = append(all, l)
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("nessun pacchetto per %s", pattern)
	}
	return all, nil
}

// position restituisce file:riga con il percorso relativo alla radice.
func (s *source) position(pos token.Pos) string {
	p := s.fset.Position(pos)
	rel, err := filepath.Rel(s.root, p.Filename)
	if err != nil {
		rel = p.Filename
	}
	return fmt.Sprintf("%s:%d", filepath.ToSlash(rel), p.Line)
}

// externalHandler legge il metodo dove è definito, anche se un altro pacchetto registra la rotta.
func (s *source) externalHandler(target *types.Func) (*source, *types.Func, error) {
	path := target.Pkg().Path()
	if s.imported == nil {
		s.imported = map[string]*source{}
	}
	owner := s.imported[path]
	if owner == nil {
		var err error
		owner, err = load(s.root, strings.TrimPrefix(path, "regia/"))
		if err != nil {
			return nil, nil, err
		}
		s.imported[path] = owner
	}
	for fn := range owner.decls {
		if fn.Name() == target.Name() && recvName(fn) == recvName(target) {
			return owner, fn, nil
		}
	}
	return nil, nil, fmt.Errorf("gestore non trovato: %s", target.FullName())
}
