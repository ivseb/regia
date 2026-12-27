package importsheet

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"

	"regia/internal/engine"
)

// RowError è un errore di una riga (la riga 1 è l'intestazione).
type RowError struct {
	Row     int    `json:"row"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// PreviewRow è una riga valida come verrà importata.
type PreviewRow struct {
	Row             int    `json:"row"`
	ElementKey      string `json:"element_key"`
	EntryDate       string `json:"entry_date"`
	AmountCents     int64  `json:"amount_cents"`
	Currency        string `json:"currency"`
	AmountBaseCents int64  `json:"amount_base_cents"`
	Category        string `json:"category"`
	Kind            string `json:"kind"`
	Description     string `json:"description"`
	SourceRef       string `json:"source_ref"`
	Duplicate       bool   `json:"duplicate"`
	OrderRef        string `json:"order_ref,omitempty"` // il numero dell'ordine che la riga scala
	// Solo per le ore (target work_logs).
	Person       string `json:"person,omitempty"`
	Minutes      int    `json:"minutes,omitempty"`
	ActivityType string `json:"activity_type,omitempty"`
}

// ParsedRow è una riga valida con ciò che serve a salvarla.
type ParsedRow struct {
	PreviewRow
	ElementID, CategoryID string
	OrgUnitID             *string
	Supplier              *string
	FxRate                string
	Date                  time.Time
	Capitalizable         bool
	OrderID               string  // l'ordine che la riga scala, vuoto se nessuno
	MemberID              string  // ore: la persona
	RoleKey               *string // ore: il ruolo con cui ha lavorato, fotografato
}

// Analysis è l'esito della lettura di un file: le righe valide (duplicati compresi) e gli errori.
type Analysis struct {
	Total, Duplicates int
	Rows              []ParsedRow
	Errors            []RowError
}

const maxImportRows = 50_000

// ErrorRows conta le righe con almeno un errore (una riga può avere più errori).
func (a *Analysis) ErrorRows() int {
	rows := map[int]bool{}
	for _, e := range a.Errors {
		rows[e.Row] = true
	}
	return len(rows)
}

// Sheet è un CSV aperto: intestazione letta e colonne dei campi risolte.
type Sheet struct {
	rd       *csv.Reader
	fieldCol map[string]int
	defaults map[string]string
}

// Open legge l'intestazione e collega ogni campo mappato alla sua colonna.
func Open(m Mapping, content string) (*Sheet, error) {
	content = strings.TrimPrefix(content, string(rune(0xFEFF)))
	delim := m.Delimiter
	if delim == "" {
		first, _, _ := strings.Cut(content, "\n")
		delim = ","
		if strings.Count(first, ";") > strings.Count(first, ",") {
			delim = ";"
		} else if strings.Count(first, "\t") > strings.Count(first, ",") {
			delim = "\t"
		}
	}
	rd := csv.NewReader(strings.NewReader(content))
	rd.Comma = []rune(delim)[0]
	rd.FieldsPerRecord = -1
	rd.TrimLeadingSpace = true
	header, err := rd.Read()
	if err != nil {
		return nil, engine.InvalidCode("validation.finance.csv_unreadable", "csv", "file vuoto o non leggibile come CSV")
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	fieldCol := map[string]int{}
	for h, f := range m.Columns {
		i, ok := col[strings.ToLower(strings.TrimSpace(h))]
		if !ok {
			return nil, engine.InvalidParams("validation.finance.mapping_column_missing", "mapping.columns", map[string]any{"column": h}, "nel file manca la colonna %q", h)
		}
		fieldCol[f] = i
	}
	return &Sheet{rd: rd, fieldCol: fieldCol, defaults: m.Defaults}, nil
}

// HasColumn dice se il campo ha una colonna nel file.
func (sh *Sheet) HasColumn(field string) bool {
	_, ok := sh.fieldCol[field]
	return ok
}

// Each scorre le righe del file (la riga 1 è l'intestazione): conta le righe e gli errori di
// lettura nell'analisi, salta le vuote e passa a fn il valore dei campi (con i default) e la
// funzione che registra un errore della riga.
func (sh *Sheet) Each(a *Analysis, fn func(line int, get func(f string) string, fail func(field, msg string)) error) error {
	for line := 2; ; line++ {
		rec, err := sh.rd.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			a.Errors = append(a.Errors, RowError{Row: line, Message: "riga non leggibile: " + err.Error()})
			a.Total++
			continue
		}
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue // riga vuota, o fatta di sole celle vuote come le lascia Excel
		}
		a.Total++
		if a.Total > maxImportRows {
			return engine.InvalidParams("validation.finance.csv_too_many_rows", "csv", map[string]any{"max": maxImportRows}, "al massimo %d righe per file", maxImportRows)
		}
		get := func(f string) string {
			if i, ok := sh.fieldCol[f]; ok && i < len(rec) {
				if v := strings.TrimSpace(rec[i]); v != "" {
					return v
				}
			}
			return strings.TrimSpace(sh.defaults[f])
		}
		fail := func(field, msg string) {
			a.Errors = append(a.Errors, RowError{Row: line, Field: field, Message: msg})
		}
		if err := fn(line, get, fail); err != nil {
			return err
		}
	}
}

// DateFormatName è il nome del formato di data da mostrare: vuoto = AAAA-MM-GG.
func DateFormatName(f string) string {
	if f == "" {
		return "AAAA-MM-GG"
	}
	return f
}

// ParseAmount legge un importo con il separatore decimale indicato ("," di default) e
// restituisce i centesimi. Ammessi i separatori delle migliaia, il segno e le parentesi.
func ParseAmount(v, decimal string) (int64, error) {
	if decimal == "" {
		decimal = ","
	}
	orig := v
	v = strings.NewReplacer(" ", "", " ", "", "€", "", "'", "").Replace(v)
	neg := false
	if strings.HasPrefix(v, "(") && strings.HasSuffix(v, ")") {
		neg, v = true, v[1:len(v)-1]
	}
	if decimal == "," {
		v = strings.ReplaceAll(v, ".", "")
		v = strings.ReplaceAll(v, ",", ".")
	} else {
		v = strings.ReplaceAll(v, ",", "")
	}
	r, ok := new(big.Rat).SetString(v)
	if v == "" || !ok {
		return 0, fmt.Errorf("importo %q non valido", orig)
	}
	r.Mul(r, big.NewRat(100, 1))
	if !r.IsInt() {
		// Oltre i centesimi si arrotonda (mezzo lontano da zero).
		f, _ := r.Float64()
		if f < 0 {
			f -= 0.5
		} else {
			f += 0.5
		}
		r = new(big.Rat).SetInt64(int64(f))
	}
	if !r.Num().IsInt64() {
		return 0, fmt.Errorf("importo %q troppo grande", orig)
	}
	c := r.Num().Int64()
	if neg {
		c = -c
	}
	if c == 0 {
		return 0, fmt.Errorf("importo %q nullo", orig)
	}
	return c, nil
}
