package main

import "strings"

// layer è lo strato della tabella «Dove va il codice» di AGENTS.md a cui appartiene un pacchetto.
type layer struct {
	Order int
	Title string
}

var (
	layerCommands = layer{1, "Comandi"}
	layerHTTP     = layer{2, "HTTP"}
	layerModules  = layer{3, "Moduli"}
	layerEngine   = layer{4, "Nucleo"}
	layerPlatform = layer{5, "Piattaforma"}
	layerTools    = layer{6, "Strumenti"}
	layerOther    = layer{7, "Altro"}
)

// layerOf assegna lo strato dal percorso. Gli strumenti di sviluppo e di misura stanno sotto
// internal ma non sono parte dell'applicazione.
func layerOf(dir string) layer {
	switch {
	case strings.HasPrefix(dir, "cmd/"):
		return layerCommands
	case strings.HasPrefix(dir, "scripts/"), underAny(dir, "internal/devtools", "internal/bench"):
		return layerTools
	case underAny(dir, "internal/api"):
		return layerHTTP
	case underAny(dir, "internal/modules"):
		return layerModules
	case underAny(dir, "internal/engine"):
		return layerEngine
	case underAny(dir, "internal/platform"):
		return layerPlatform
	}
	return layerOther
}

func underAny(dir string, prefixes ...string) bool {
	for _, p := range prefixes {
		if dir == p || strings.HasPrefix(dir, p+"/") {
			return true
		}
	}
	return false
}
