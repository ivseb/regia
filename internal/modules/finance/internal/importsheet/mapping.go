// Package importsheet legge i fogli di costi e ore: la mappatura delle colonne, le righe del file, gli importi e le date.
// Non tocca il database: che cosa significano i valori lo decide il modulo della finanza.
package importsheet

import (
	"strings"
	"time"

	"regia/internal/engine"
	"regia/internal/platform/xlsx"
)

// Campi di destinazione di una colonna.
var costFields = map[string]string{
	"element":       "elemento (chiave, es. DEM-12)",
	"entry_date":    "data",
	"amount":        "importo",
	"currency":      "valuta",
	"category":      "categoria (codice o nome)",
	"kind":          "tipo (consuntivo/impegnato)",
	"source_ref":    "riferimento (numero del documento)",
	"order":         "ordine da scalare (numero)",
	"description":   "descrizione",
	"supplier":      "fornitore",
	"org_unit":      "centro di costo",
	"capitalizable": "capitalizzabile (sì/no)",
}

// Campi di destinazione delle ore (target work_logs): le etichette sono quelle del catalogo
// dell'interfaccia, qui servono i codici.
var hoursFields = map[string]string{
	"element":       "attività o elemento (chiave)",
	"member":        "persona (email)",
	"work_date":     "data",
	"hours":         "ore",
	"minutes":       "minuti",
	"activity_type": "tipo di attività",
	"text":          "testo",
	"capitalizable": "capitalizzabile (sì/no)",
	"source_ref":    "riferimento (numero della riga)",
}

// Target dell'import CSV.
const (
	TargetCosts = "cost_entries"
	TargetHours = "work_logs"
)

// ValidTarget dice se la destinazione è ammessa.
func ValidTarget(t string) bool { return t == TargetCosts || t == TargetHours }

// CostFields sono i campi a cui si può mappare una colonna dei costi, con l'etichetta.
func CostFields() map[string]string { return costFields }

// FieldsFor sono i campi del target indicato (costi se vuoto).
func FieldsFor(target string) map[string]string {
	if target == TargetHours {
		return hoursFields
	}
	return costFields
}

// NormTarget legge il target di una richiesta: vuoto = costi.
func NormTarget(t string) (string, error) {
	t = strings.TrimSpace(t)
	if t == "" {
		return TargetCosts, nil
	}
	if !ValidTarget(t) {
		return "", engine.InvalidCode("validation.finance.import_target", "target", "destinazione dell'import non ammessa (costi od ore)")
	}
	return t, nil
}

// Mapping è la mappatura di un profilo: colonne del file → campi, formati e valori di default.
type Mapping struct {
	Columns    map[string]string `json:"columns"`     // intestazione → campo
	Delimiter  string            `json:"delimiter"`   // "," ";" "\t"; vuoto = automatico
	DateFormat string            `json:"date_format"` // AAAA-MM-GG | GG/MM/AAAA | GG.MM.AAAA | MM/GG/AAAA
	Decimal    string            `json:"decimal"`     // "," (default) o "."
	Defaults   map[string]string `json:"defaults"`    // campo → valore se la colonna manca o è vuota
}

// DateLayouts sono i formati di data ammessi, con la forma che serve a leggerli.
var DateLayouts = map[string]string{"": "2006-01-02", "AAAA-MM-GG": "2006-01-02", "GG/MM/AAAA": "02/01/2006",
	"GG.MM.AAAA": "02.01.2006", "MM/GG/AAAA": "01/02/2006", "GG-MM-AAAA": "02-01-2006"}

// Validate controlla che la mappatura abbia i campi necessari alla destinazione e formati ammessi.
func (m *Mapping) Validate(target string) error {
	fields := FieldsFor(target)
	if len(m.Columns) == 0 {
		return engine.InvalidCode("validation.finance.mapping_no_columns", "mapping.columns", "mappa almeno una colonna")
	}
	seen := map[string]bool{}
	for col, f := range m.Columns {
		if _, ok := fields[f]; !ok {
			return engine.InvalidValue("mapping.columns", "campo %q sconosciuto per la colonna %q", f, col)
		}
		if seen[f] {
			return engine.InvalidParams("validation.finance.mapping_column_twice", "mapping.columns", map[string]any{"field": f}, "il campo %q è mappato due volte", f)
		}
		seen[f] = true
	}
	for f := range m.Defaults {
		if _, ok := fields[f]; !ok {
			return engine.InvalidValue("mapping.defaults", "campo %q sconosciuto", f)
		}
	}
	need := m.validateCosts
	if target == TargetHours {
		need = m.validateHours
	}
	if err := need(seen); err != nil {
		return err
	}
	if _, ok := DateLayouts[m.DateFormat]; !ok {
		return engine.InvalidValue("mapping.date_format", "formato di data non ammesso")
	}
	if m.Decimal != "" && m.Decimal != "," && m.Decimal != "." {
		return engine.InvalidValue("mapping.decimal", "separatore decimale non ammesso")
	}
	if len([]rune(m.Delimiter)) > 1 {
		return engine.InvalidCode("validation.finance.mapping_delimiter", "mapping.delimiter", "il separatore è un solo carattere")
	}
	return nil
}

// validateCosts controlla la mappatura dei costi; seen sono i campi con una colonna.
func (m *Mapping) validateCosts(seen map[string]bool) error {
	for _, need := range []string{"entry_date", "amount"} {
		if !seen[need] {
			return engine.Required("mapping.columns", "manca la colonna per il campo %q", costFields[need])
		}
	}
	if !seen["element"] && !seen["order"] && m.Defaults["element"] == "" {
		return engine.Required("mapping.columns", "serve la colonna dell'elemento o un elemento di default")
	}
	if !seen["category"] && !seen["order"] && m.Defaults["category"] == "" {
		return engine.Required("mapping.columns", "serve la colonna della categoria o una categoria di default")
	}
	return nil
}

// validateHours controlla la mappatura delle ore; seen sono i campi con una colonna.
func (m *Mapping) validateHours(seen map[string]bool) error {
	if !seen["work_date"] {
		return engine.Required("mapping.columns", "manca la colonna per il campo %q", hoursFields["work_date"])
	}
	if !seen["element"] && m.Defaults["element"] == "" {
		return engine.Required("mapping.columns", "serve la colonna dell'attività o dell'elemento o una chiave di default")
	}
	if !seen["member"] && m.Defaults["member"] == "" {
		return engine.Required("mapping.columns", "serve la colonna della persona o un'email di default")
	}
	if seen["hours"] == seen["minutes"] {
		return engine.InvalidCode("validation.finance.mapping_hours_or_minutes", "mapping.columns", "mappa una sola colonna tra ore e minuti")
	}
	return nil
}

// ParseDate legge una data nel formato del file; una cella di Excel arriva come numero di giorni.
func ParseDate(layout, text string) (time.Time, error) {
	d, err := time.Parse(layout, text)
	if err != nil {
		if day, ok := xlsx.Date(text, time.UTC); ok && day.Year() >= 1990 {
			return day.Truncate(24 * time.Hour), nil
		}
	}
	return d, err
}
