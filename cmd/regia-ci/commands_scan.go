package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"regia/internal/modules/devsecops/contract/result"
)

// --- sbom e vuln -------------------------------------------------------------------------

func (a *app) cmdSBOM(args []string) int {
	fs := a.newFlagSet("sbom", true)
	file := fs.String("file", "", "")
	digest := fs.String("digest", a.digest, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	doc, err := readJSON(a, *file)
	if err != nil {
		return 2
	}
	return a.sendSBOM(doc, *digest)
}

func (a *app) sendSBOM(doc json.RawMessage, digest string) int {
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	v, err := a.chosenVersion()
	if err != nil {
		return 2
	}
	corpo := map[string]any{"format": formato, "service": svc, "version": v, "document": doc}
	if digest != "" {
		corpo["digest"] = digest
	}
	return a.sends("/api/v1/devsecops/sboms", corpo, true)
}

func (a *app) cmdVuln(args []string) int {
	fs := a.newFlagSet("vuln", true)
	file := fs.String("file", "", "")
	scanner := fs.String("scanner", "grype", "")
	ramo := fs.String("branch", "", "")
	digest := fs.String("digest", a.digest, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	rep, err := readJSON(a, *file)
	if err != nil {
		return 2
	}
	return a.sendVuln(vulnData{report: rep}, *scanner, *ramo, *digest)
}

// vulnData sono i risultati da inviare: il file di uno strumento così com'è (report), oppure un elenco già tradotto.
type vulnData struct {
	report json.RawMessage
	list   []result.Vulnerability
	base   []scannedImage
	// includesImage: l'immagine costruita è già nell'analisi, e ciò che la costruzione ha aggiornato non si conta.
	includesImage bool
}

func (a *app) sendVuln(data vulnData, scanner, ramo, digest string) int {
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	v, err := a.chosenVersion()
	if err != nil {
		return 2
	}
	corpo := map[string]any{"format": formato, "service": svc, "version": v, "scanner": scanner,
		"scanned_at": a.now()}
	if data.report != nil {
		corpo["report"] = data.report
	} else {
		corpo["vulnerabilities"] = append([]result.Vulnerability{}, data.list...)
	}
	if len(data.base) > 0 {
		corpo["base_images"], corpo["includes_image"] = data.base, data.includesImage
	}
	if ramo != "" {
		corpo["branch"] = ramo
	}
	if a.g.ambiente != "" {
		corpo["environment"] = a.g.ambiente
	}
	if digest != "" {
		corpo["digest"] = digest
	}
	return a.sends("/api/v1/devsecops/vuln-reports", corpo, true)
}

// --- scan --------------------------------------------------------------------------------

func (a *app) cmdScan(args []string) int {
	fs := a.newFlagSet("scan", true)
	digest := fs.String("digest", a.digest, "")
	img := fs.String("image", "", "")
	dir := fs.String("dir", "", "")
	file := fs.String("file", "", "")
	pronta := fs.String("sbom", "", "")
	ramo := fs.String("branch", "", "")
	vuoto := fs.Bool("allow-empty", false, "")
	dockerfile := fs.String("dockerfile", "", "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	if countSources(*img, *dir, *file, *pronta) != 1 {
		a.errore("scan vuole uno solo tra --image, --dir, --file e --sbom.")
		return 2
	}
	v, err := a.chosenVersion()
	if err != nil {
		return 2
	}
	if _, err := a.servizio(); err != nil {
		return 2
	}
	bersaglio := scanTarget(*img, *dir, *file, v)
	tmp, err := os.MkdirTemp("", "regia-ci-")
	if err != nil {
		a.errore("non riesco a creare la cartella temporanea: %v", err)
		return 2
	}
	defer os.RemoveAll(tmp)
	sbom, grype := filepath.Join(tmp, "sbom.cdx.json"), filepath.Join(tmp, "grype.json")
	// Con --sbom la SBOM c'è già (per esempio un inventario di versioni dichiarate): syft non serve.
	if *pronta != "" {
		sbom, bersaglio = *pronta, *pronta
	}

	if a.g.dry {
		a.scanDryRun(*pronta != "", bersaglio, sbom, grype)
		if _, err := a.baseImages(dockerfiles(*dockerfile)); err != nil {
			return 2
		}
		return 0
	}
	if u := a.runScanTools(*pronta != "", bersaglio, sbom, grype); u != 0 {
		return u
	}
	doc, err := readJSON(a, sbom)
	if err != nil {
		return 2
	}
	// Un SBOM senza componenti quasi sempre non è un progetto pulito: è una cartella vuota perché
	// il progetto non è arrivato dentro il contenitore. Inviarlo direbbe a Regia «0 vulnerabilità».
	var count struct {
		Components []json.RawMessage `json:"components"`
	}
	_ = json.Unmarshal(doc, &count)
	if len(count.Components) == 0 && !*vuoto {
		a.errore("syft non ha trovato nessun componente in %s: non invio niente, perché Regia leggerebbe «0 vulnerabilità». Se regia-ci gira in un contenitore, controlla che la cartella del progetto ci sia arrivata (ls). Se il progetto è davvero senza dipendenze, aggiungi --allow-empty.", bersaglio)
		return 2
	}
	if u := a.sendSBOM(doc, *digest); u != 0 {
		return u
	}
	rep, err := readJSON(a, grype)
	if err != nil {
		return 2
	}
	base, err := a.baseImages(dockerfiles(*dockerfile))
	if err != nil {
		return 2
	}
	return a.sendVuln(vulnData{report: rep, base: base, includesImage: *img != ""}, "grype", *ramo, *digest)
}

// countSources conta le sorgenti indicate: scan ne vuole esattamente una.
func countSources(sources ...string) int {
	n := 0
	for _, s := range sources {
		if s != "" {
			n++
		}
	}
	return n
}

// scanTarget dà il bersaglio di syft per immagine, cartella o file; con --sbom resta vuoto.
func scanTarget(img, dir, file, version string) string {
	switch {
	case img != "":
		if !haTag(img) {
			img += ":" + version
		}
		return "registry:" + img
	case dir != "":
		return "dir:" + dir
	case file != "":
		return "file:" + file
	}
	return ""
}

// scanDryRun stampa i comandi che scan lancerebbe, senza eseguirli.
func (a *app) scanDryRun(pronta bool, bersaglio, sbom, grype string) {
	if !pronta {
		fmt.Fprintf(a.out, "[dry-run] syft scan %s -o cyclonedx-json=%s\n", bersaglio, sbom)
	}
	fmt.Fprintf(a.out, "[dry-run] grype sbom:%s -o json --file %s\n", sbom, grype)
	fmt.Fprintln(a.out, "[dry-run] poi si inviano SBOM e vulnerabilità a Regia.")
}

// runScanTools lancia syft (se la SBOM non c'è già) e grype; restituisce 0 o il codice d'uscita.
func (a *app) runScanTools(pronta bool, bersaglio, sbom, grype string) int {
	strumenti := []string{"syft", "grype"}
	if pronta {
		strumenti = []string{"grype"}
	}
	for _, p := range strumenti {
		if _, err := a.cerca(p); err != nil {
			a.errore("%s non è nel PATH. Usa l'immagine ghcr.io/ivseb/regia-ci, che li contiene, oppure lancialo tu e invia i risultati con «regia-ci sbom» e «regia-ci vuln».", p)
			return 2
		}
	}
	if !pronta {
		fmt.Fprintf(a.err, "regia-ci: syft scan %s\n", bersaglio)
		if err := a.esegui("syft", "scan", bersaglio, "-o", "cyclonedx-json="+sbom); err != nil {
			a.errore("syft è fallito: %v", err)
			return 2
		}
	}
	fmt.Fprintln(a.err, "regia-ci: grype sbom:"+sbom)
	if err := a.esegui("grype", "sbom:"+sbom, "-o", "json", "--file", grype); err != nil {
		a.errore("grype è fallito: %v", err)
		return 2
	}
	return 0
}

// haTag dice se un riferimento a un'immagine ha già tag o digest (l'ultimo segmento, perché
// un registro può avere la porta: localhost:5000/app).
func haTag(img string) bool {
	ultimo := img[strings.LastIndex(img, "/")+1:]
	return strings.ContainsAny(ultimo, ":@")
}
