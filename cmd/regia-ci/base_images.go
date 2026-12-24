package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// scannedImage è un'immagine di partenza analizzata, com'è in base_images.
type scannedImage struct {
	Image  string          `json:"image"`
	File   string          `json:"file"`
	Report json.RawMessage `json:"report"`
}

// baseImages analizza le immagini di partenza dei Dockerfile indicati: così Regia dice quali problemi si chiudono
// aggiornando l'immagine e non il codice.
func (a *app) baseImages(files []string) ([]scannedImage, error) {
	out := []scannedImage{}
	done := map[string]json.RawMessage{}
	for _, file := range files {
		b, err := leggi(a, file)
		if err != nil {
			return nil, err
		}
		image := baseImage(string(b))
		if image == "" {
			fmt.Fprintf(a.err, "regia-ci: %s non parte da un'immagine da analizzare\n", file)
			continue
		}
		if done[image] == nil {
			if done[image], err = a.scanBaseImage(image); err != nil {
				return nil, err
			}
		}
		out = append(out, scannedImage{image, filepath.ToSlash(filepath.Clean(file)), done[image]})
	}
	return out, nil
}

func (a *app) scanBaseImage(image string) (json.RawMessage, error) {
	if a.g.dry {
		fmt.Fprintf(a.out, "[dry-run] grype registry:%s -o json\n", image)
		return json.RawMessage(`{"matches":[]}`), nil
	}
	tmp, err := os.CreateTemp("", "regia-ci-*.json")
	if err != nil {
		return nil, a.fallito("non riesco a creare un file temporaneo: %v", err)
	}
	_ = tmp.Close()
	defer os.Remove(tmp.Name())
	fmt.Fprintf(a.err, "regia-ci: grype registry:%s (immagine di base)\n", image)
	if err := a.esegui("grype", "registry:"+image, "-o", "json", "--file", tmp.Name()); err != nil {
		return nil, a.fallito("non riesco ad analizzare l'immagine di base %s: %v", image, err)
	}
	return readJSON(a, tmp.Name())
}

var (
	fromLine = regexp.MustCompile(`(?im)^\s*FROM\s+(?:--\S+\s+)*(\S+)(?:\s+AS\s+(\S+))?\s*$`)
	argLine  = regexp.MustCompile(`(?im)^\s*ARG\s+(\w+)=["']?([^"'\s]*)["']?\s*$`)
	argUse   = regexp.MustCompile(`\$\{(\w+)(?::-([^}]*))?\}|\$(\w+)`)
)

// baseImage dice da quale immagine parte ciò che si pubblica: l'ultimo passo del Dockerfile, risalendo i passi con un
// nome. Le immagini usate solo per costruire non finiscono in produzione. Vuota se parte da zero o non si capisce.
func baseImage(dockerfile string) string {
	args := map[string]string{}
	first := fromLine.FindStringIndex(dockerfile)
	if first == nil {
		return ""
	}
	// Prima del primo FROM valgono gli ARG globali, gli unici che un FROM può usare.
	for _, m := range argLine.FindAllStringSubmatch(dockerfile[:first[0]], -1) {
		args[m[1]] = m[2]
	}
	expand := func(s string) string {
		return argUse.ReplaceAllStringFunc(s, func(use string) string {
			m := argUse.FindStringSubmatch(use)
			if v := args[m[1]+m[3]]; v != "" {
				return v
			}
			return m[2]
		})
	}
	stages := fromLine.FindAllStringSubmatch(dockerfile, -1)
	image := expand(stages[len(stages)-1][1])
	for i := len(stages) - 2; i >= 0; i-- {
		if strings.EqualFold(stages[i][2], image) {
			image = expand(stages[i][1])
		}
	}
	// Un nome con un pezzo mancante («node:») è un ARG senza valore: arriva da fuori, qui non si sa.
	if image == "scratch" || strings.HasSuffix(image, ":") || strings.HasSuffix(image, "@") || strings.HasPrefix(image, ":") {
		return ""
	}
	return image
}

// dockerfiles divide --dockerfile, che si può ripetere con le virgole, senza doppioni.
func dockerfiles(s string) []string {
	out := elenco(s)
	slices.Sort(out)
	return slices.Compact(out)
}
