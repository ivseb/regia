package main

import (
	"sort"
	"strings"
)

// indexPage elenca i pacchetti raggruppati per strato, con la prima frase del commento.
func (s *site) indexPage() string {
	groups := map[layer][]*pkgInfo{}
	for _, p := range s.pkgs {
		l := layerOf(p.Dir)
		groups[l] = append(groups[l], p)
	}
	var layers []layer
	for l := range groups {
		layers = append(layers, l)
	}
	sort.Slice(layers, func(i, j int) bool { return layers[i].Order < layers[j].Order })

	var b strings.Builder
	b.WriteString("<header><h1>Pacchetti Go di Regia</h1>\n<p class=\"meta\">Generato dai sorgenti con <code>make docs</code>.</p></header>\n<main>\n")
	for _, l := range layers {
		b.WriteString("<section class=\"layer\">\n<h2>" + esc(l.Title) + "</h2>\n<ul>\n")
		for _, p := range groups[l] {
			b.WriteString("<li>" + s.indexEntry(p) + "</li>\n")
		}
		b.WriteString("</ul>\n</section>\n")
	}
	b.WriteString("</main>\n")
	return shell("Pacchetti Go · Regia", b.String())
}

func (s *site) indexEntry(p *pkgInfo) string {
	if p.Generated {
		return "<code>" + esc(p.Dir) + "</code><span>Generato da sqlc, senza pagina.</span>"
	}
	link := "<a href=\"" + esc(p.Dir) + "/index.html\"><code>" + esc(p.Dir) + "</code></a>"
	syn := p.Doc.Synopsis(p.Doc.Doc)
	if syn == "" {
		return link + "<span class=\"empty\">Senza commento di pacchetto.</span>"
	}
	return link + "<span>" + esc(syn) + "</span>"
}
