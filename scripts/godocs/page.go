package main

import (
	"go/doc"
	"strings"
)

// shell avvolge il corpo di una pagina; il foglio di stile è in linea per non avere file accessori.
func shell(title, body string) string {
	return "<!DOCTYPE html>\n" + marker + "\n<html lang=\"it\">\n<head>\n<meta charset=\"utf-8\">\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>" + esc(title) +
		"</title>\n<style>" + css + "</style>\n</head>\n<body>\n" + body + "</body>\n</html>\n"
}

const css = `
:root{color-scheme:light dark;--bg:#fff;--fg:#1c1f23;--muted:#5b626b;--line:#d9dde2;--code:#f3f5f7;--accent:#0b5cad}
@media (prefers-color-scheme:dark){:root{--bg:#14171a;--fg:#e4e7ea;--muted:#9aa3ad;--line:#2d3339;--code:#1d2226;--accent:#7db7f0}}
body{margin:0;background:var(--bg);color:var(--fg);font:16px/1.55 system-ui,sans-serif}
main,header{max-width:62rem;margin:0 auto;padding:0 1.25rem}
header{padding-top:1.25rem}
a{color:var(--accent)}
h1{font-size:1.6rem;margin:.4rem 0}h2{font-size:1.25rem;margin:2rem 0 .75rem;border-bottom:1px solid var(--line);padding-bottom:.3rem}
h3{font-size:1.05rem;margin:0 0 .4rem}
pre,code{font:.9rem/1.45 ui-monospace,Menlo,monospace}
pre{background:var(--code);padding:.7rem .9rem;overflow-x:auto;border-radius:4px;tab-size:4;margin:.4rem 0}
article{margin:0 0 1.6rem;padding-bottom:1rem;border-bottom:1px dotted var(--line)}
.pos,.meta,.empty{color:var(--muted);font-size:.85rem}
.doc{margin:.3rem 0}.doc p{margin:.4rem 0}
.toc ul,.layer ul{list-style:none;padding:0;margin:.3rem 0}
.toc li{display:inline-block;margin:0 .9rem .2rem 0}
.layer li{padding:.25rem 0;border-bottom:1px dotted var(--line)}
.layer li span{display:block;color:var(--muted);font-size:.9rem}
.out{color:var(--muted);font-size:.85rem;margin:0}
`

func (s *site) packagePage(p *pkgInfo) string {
	d := p.Doc
	root := relRoot(p.Dir)
	var b strings.Builder
	b.WriteString("<header><nav><a href=\"" + root + "index.html\">← Indice dei pacchetti</a></nav>\n")
	b.WriteString("<h1>" + esc(p.Dir) + "</h1>\n")
	b.WriteString("<p class=\"meta\">package " + esc(p.Name) + " · <code>import \"" + esc(p.ImportPath) + "\"</code></p></header>\n<main>\n")
	b.WriteString(s.section("Panoramica", "overview", s.commentHTML(p, d.Doc)+s.examples(p, d.Examples)))
	b.WriteString(s.contents(d))
	b.WriteString(s.section("Costanti", "constants", s.values(p, d.Consts)))
	b.WriteString(s.section("Variabili", "variables", s.values(p, d.Vars)))
	b.WriteString(s.section("Funzioni", "functions", s.funcs(p, d.Funcs, "")))
	b.WriteString(s.section("Tipi", "types", s.types(p)))
	b.WriteString("</main>\n")
	return shell(p.Dir+" · Regia", b.String())
}

// section non emette nulla se non ha contenuto: niente sezioni vuote.
func (s *site) section(title, id, body string) string {
	if strings.TrimSpace(body) == "" {
		return ""
	}
	return "<section id=\"" + id + "\">\n<h2>" + esc(title) + "</h2>\n" + body + "</section>\n"
}

// contents è l'elenco dei simboli in cima alla pagina.
func (s *site) contents(d *doc.Package) string {
	var items []string
	link := func(name string) {
		items = append(items, "<li><a href=\"#"+esc(name)+"\">"+esc(name)+"</a></li>")
	}
	for _, f := range d.Funcs {
		link(f.Name)
	}
	for _, t := range d.Types {
		link(t.Name)
	}
	if len(items) == 0 {
		return ""
	}
	return "<nav class=\"toc\" aria-label=\"Simboli\"><ul>" + strings.Join(items, "") + "</ul></nav>\n"
}

func (s *site) values(p *pkgInfo, vs []*doc.Value) string {
	var b strings.Builder
	for _, v := range vs {
		id := ""
		if len(v.Names) > 0 {
			id = " id=\"" + esc(v.Names[0]) + "\""
		}
		b.WriteString("<article" + id + ">\n<pre>" + esc(signature(p.Fset, v.Decl)) + "</pre>\n")
		b.WriteString("<div class=\"doc\">" + s.commentHTML(p, v.Doc) + "</div>\n")
		b.WriteString("<p class=\"pos\">" + esc(position(p.Fset, v.Decl.Pos())) + "</p>\n</article>\n")
	}
	return b.String()
}

// funcs rende funzioni e metodi; per i metodi recv è il nome del tipo e dà l'ancora «Tipo.Metodo».
func (s *site) funcs(p *pkgInfo, fs []*doc.Func, recv string) string {
	var b strings.Builder
	for _, f := range fs {
		id, head := f.Name, "func "+f.Name
		if recv != "" {
			id, head = recv+"."+f.Name, "func ("+recv+") "+f.Name
		}
		b.WriteString("<article id=\"" + esc(id) + "\">\n<h3>" + esc(head) + "</h3>\n")
		b.WriteString("<pre>" + esc(signature(p.Fset, f.Decl)) + "</pre>\n")
		b.WriteString("<div class=\"doc\">" + s.commentHTML(p, f.Doc) + "</div>\n")
		b.WriteString(s.examples(p, f.Examples))
		b.WriteString("<p class=\"pos\">" + esc(position(p.Fset, f.Decl.Pos())) + "</p>\n</article>\n")
	}
	return b.String()
}

func (s *site) types(p *pkgInfo) string {
	var b strings.Builder
	for _, t := range p.Doc.Types {
		b.WriteString("<article id=\"" + esc(t.Name) + "\">\n<h3>type " + esc(t.Name) + "</h3>\n")
		b.WriteString("<pre>" + esc(signature(p.Fset, t.Decl)) + "</pre>\n")
		b.WriteString("<div class=\"doc\">" + s.commentHTML(p, t.Doc) + "</div>\n")
		b.WriteString(s.examples(p, t.Examples))
		b.WriteString("<p class=\"pos\">" + esc(position(p.Fset, t.Decl.Pos())) + "</p>\n")
		b.WriteString(s.values(p, t.Consts) + s.values(p, t.Vars))
		b.WriteString(s.funcs(p, t.Funcs, "") + s.funcs(p, t.Methods, t.Name))
		b.WriteString("</article>\n")
	}
	return b.String()
}

func (s *site) examples(p *pkgInfo, exs []*doc.Example) string {
	var b strings.Builder
	for _, ex := range exs {
		name := "Esempio"
		if ex.Suffix != "" {
			name += " (" + ex.Suffix + ")"
		}
		b.WriteString("<div class=\"example\"><h4>" + esc(name) + "</h4>\n")
		b.WriteString("<div class=\"doc\">" + s.commentHTML(p, ex.Doc) + "</div>\n")
		b.WriteString("<pre>" + esc(exampleCode(p.Fset, ex)) + "</pre>\n")
		if ex.Output != "" {
			b.WriteString("<p class=\"out\">Risultato atteso:</p>\n<pre>" + esc(ex.Output) + "</pre>\n")
		}
		b.WriteString("</div>\n")
	}
	return b.String()
}
