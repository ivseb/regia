package vulns

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
)

// Le immagini di base. Un pacchetto che arriva con l'immagine di partenza (anche una libreria npm, dentro l'immagine di
// Node) si corregge cambiando l'immagine: attribuirlo all'applicazione manderebbe chi sviluppa a cercare una dipendenza
// che nel suo codice non c'è. La pipeline analizza l'immagine di base a parte e lo dice qui.

const maxBaseImages = 40

// addBaseImages porta nel report le vulnerabilità delle immagini di base e toglie dalle altre quelle che sono la stessa
// cosa: stesso problema, stesso pacchetto, stessa versione.
func addBaseImages(in *contract.VulnReport) error {
	if len(in.BaseImages) == 0 {
		return nil
	}
	if len(in.BaseImages) > maxBaseImages {
		return engine.InvalidValue("base_images", "al massimo %d immagini di base per report", maxBaseImages)
	}
	built := map[string]bool{}
	for _, v := range in.Vulnerabilities {
		built[sameProblem(v)] = true
	}
	carried := map[string]bool{}
	list := []contract.Vulnerability{}
	for i, b := range in.BaseImages {
		image := strings.TrimSpace(b.Image)
		if image == "" {
			return engine.InvalidValue("base_images", "immagine %d: serve il nome", i+1)
		}
		found := b.Vulnerabilities
		if len(b.Report) > 0 && string(b.Report) != "null" {
			vs, _, err := ParseScannerReport("", b.Report)
			if err != nil {
				return engine.InvalidValue("base_images", "%s: %s", image, err.Error())
			}
			found = append(slices.Clone(found), vs...)
		}
		for _, v := range found {
			if in.IncludesImage && !built[sameProblem(v)] {
				continue
			}
			carried[sameProblem(v)] = true
			v.Image, v.ImageFile, v.Layer = image, b.File, "image"
			list = append(list, v)
		}
	}
	own := slices.DeleteFunc(slices.Clone(in.Vulnerabilities), func(v contract.Vulnerability) bool { return v.Image == "" && carried[sameProblem(v)] })
	in.Vulnerabilities = append(own, list...)
	return nil
}

func sameProblem(v contract.Vulnerability) string {
	return strings.ToUpper(v.ID) + "|" + strings.ToLower(v.Package) + "|" + v.Version
}

// imageFiles unisce i file che partono dalla stessa immagine, senza ripetizioni.
func imageFiles(a, b []string) []string {
	for _, f := range b {
		if !slices.Contains(a, f) && len(a) < 10 {
			a = append(a, f)
		}
	}
	return a
}

func imageFile(f string) []string {
	if f = core.Clip(strings.TrimSpace(strings.TrimPrefix(f, "/")), 300); f == "" {
		return nil
	}
	return []string{f}
}

// vulnDetails è il dettaglio di una vulnerabilità (colonna details).
type vulnDetails struct {
	ImageFiles []string `json:"image_files,omitempty"`
	Tool       string   `json:"tool_state,omitempty"`
}

// FindingExtra è ciò che un rilievo porta in più secondo il tipo: la validità di un segreto, che cosa ci si aspettava in
// una configurazione, l'immagine di base di una vulnerabilità.
type FindingExtra struct {
	Validity   string   `json:"validity,omitempty"`
	BaseImage  string   `json:"base_image,omitempty"`
	ImageFiles []string `json:"image_files,omitempty"`
	Expected   string   `json:"expected,omitempty"`
	Actual     string   `json:"actual,omitempty"`
	Platform   string   `json:"platform,omitempty"`
	Group      string   `json:"group,omitempty"`
	// Test: sta in un file che serve solo alle prove.
	Test      bool   `json:"test,omitempty"`
	ToolState string `json:"tool_state,omitempty"`
}

func findingExtras(ctx context.Context, tx pgx.Tx, ids []string) (map[string]FindingExtra, error) {
	out := map[string]FindingExtra{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := vulnsql.New(tx).FindingExtras(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		var x FindingExtra
		if err := json.Unmarshal(r.Details, &x); err != nil {
			return nil, err
		}
		x.Validity, x.BaseImage = r.Validity, r.BaseImage
		out[r.ID] = x
	}
	return out, nil
}

// fillExtras completa le vulnerabilità con ciò che dipende dal tipo.
func fillExtras(ctx context.Context, tx pgx.Tx, items []VulnItem) error {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	extras, err := findingExtras(ctx, tx, ids)
	if err != nil {
		return err
	}
	for i := range items {
		items[i].FindingExtra = extras[items[i].ID]
	}
	return nil
}

// fillImages dice, per ogni riga da correggere, da quale immagine di base viene.
func fillImages(ctx context.Context, tx pgx.Tx, rows []RemedyRow) error {
	ids := []string{}
	for _, r := range rows {
		if r.Layer == "image" {
			ids = append(ids, r.ID)
		}
	}
	extras, err := findingExtras(ctx, tx, ids)
	if err != nil {
		return err
	}
	for i := range rows {
		x := extras[rows[i].ID]
		rows[i].Image, rows[i].ImageFiles = x.BaseImage, x.ImageFiles
	}
	return nil
}

// mustRevoke dice se è un segreto che funziona ancora e le regole non ammettono di accettarlo come rischio.
func mustRevoke(ctx context.Context, tx pgx.Tx, v VulnItem) (bool, error) {
	if v.Validity != "valid" {
		return false, nil
	}
	pol, err := LoadVulnPolicy(ctx, tx)
	return !pol.ValidSecretWaivers, err
}
