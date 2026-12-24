package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// L'immagine per le pipeline si costruisce copiando solo i pacchetti che il comando usa. Se ne manca uno, o se il
// comando comincia a usare librerie esterne, ce ne si accorgerebbe soltanto alla pubblicazione.
func TestImageCopiesEveryPackage(t *testing.T) {
	list, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	image, workflow := read("../../deploy/Dockerfile.ci"), read("../../.github/workflows/regia-ci.yml")
	for _, p := range strings.Fields(string(list)) {
		dir, local := strings.CutPrefix(p, "regia/")
		switch {
		case !local:
			t.Errorf("il comando usa una libreria esterna: %s", p)
		case !strings.Contains(image, "COPY "+dir+" ./"+dir+"\n"):
			t.Errorf("deploy/Dockerfile.ci non copia %s", dir)
		case !strings.Contains(workflow, `"`+dir+`/**"`):
			t.Errorf(".github/workflows/regia-ci.yml non riparte quando cambia %s", dir)
		}
	}
}
