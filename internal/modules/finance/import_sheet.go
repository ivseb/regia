package finance

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Profili
// ---------------------------------------------------------------------

// Profile è una mappatura di colonne salvata con un nome per importare di nuovo fogli dello stesso formato.
type Profile struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Target    string    `json:"target"`
	Mapping   Mapping   `json:"mapping"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Profiles elenca i profili del target (costi se vuoto).
func (s *Service) Profiles(ctx context.Context, tx pgx.Tx, target string) ([]Profile, error) {
	target, err := NormTarget(target)
	if err != nil {
		return nil, err
	}
	rows, err := structuresql.New(tx).Profiles(ctx, target)
	if err != nil {
		return []Profile{}, err
	}
	out := make([]Profile, 0, len(rows))
	for _, r := range rows {
		p := Profile{ID: r.ID, Name: r.Name, Target: r.Target, UpdatedAt: r.UpdatedAt}
		if err := json.Unmarshal(r.Mapping, &p.Mapping); err != nil {
			return out, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) profile(ctx context.Context, tx pgx.Tx, id string) (*Profile, error) {
	row, err := structuresql.New(tx).GetProfile(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("profile_id", "profile", "profilo inesistente")
	}
	if err != nil {
		return nil, err
	}
	p := Profile{ID: row.ID, Name: row.Name, Target: row.Target, UpdatedAt: row.UpdatedAt}
	return &p, json.Unmarshal(row.Mapping, &p.Mapping)
}

// ProfileInput è il salvataggio di un profilo di mappatura; Target vuoto vale costi e di un profilo esistente non cambia.
type ProfileInput struct {
	Name    string  `json:"name"`
	Target  string  `json:"target"` // vuoto = costi; di un profilo esistente non cambia
	Mapping Mapping `json:"mapping"`
}

// SaveProfile crea (id vuoto) o sostituisce un profilo di import.
func (s *Service) SaveProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ProfileInput) (*Profile, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, engine.Required("name", "serve un nome")
	}
	target, err := NormTarget(in.Target)
	if err != nil {
		return nil, err
	}
	if id != "" { // un profilo esistente tiene il suo target
		old, err := s.profile(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		target = old.Target
	}
	if err := in.Mapping.validate(target); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(in.Mapping)
	action := "import_profile.update"
	if id == "" {
		id, action = db.NewID(), "import_profile.create"
		err = structuresql.New(tx).InsertProfile(ctx, structuresql.InsertProfileParams{ID: id, Name: in.Name, Target: target, Mapping: raw,
			CreatedBy: sqlval.OptionalString(actor.MemberID)})
	} else {
		var n int64
		n, err = structuresql.New(tx).UpdateProfile(ctx, structuresql.UpdateProfileParams{ID: id, Name: in.Name, Mapping: raw})
		if err == nil && n == 0 {
			return nil, engine.ErrNotFound
		}
	}
	if err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già un profilo con questo nome")
		}
		return nil, err
	}
	if err := s.audTyped(ctx, tx, actor, action, "import_profile", id, nil); err != nil {
		return nil, err
	}
	return s.profile(ctx, tx, id)
}

// DeleteProfile elimina un profilo di mappatura; serve il permesso di scrittura sulla finanza, ErrNotFound se non esiste.
func (s *Service) DeleteProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	n, err := structuresql.New(tx).DeleteProfile(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return s.audTyped(ctx, tx, actor, "import_profile.delete", "import_profile", id, nil)
}

// ---------------------------------------------------------------------
// Analisi del file
// ---------------------------------------------------------------------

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

type parsedRow struct {
	PreviewRow
	elementID, categoryID string
	orgUnitID             *string
	supplier              *string
	fxRate                string
	date                  time.Time
	capitalizable         bool
	orderID               string  // l'ordine che la riga scala, vuoto se nessuno
	memberID              string  // ore: la persona
	roleKey               *string // ore: il ruolo con cui ha lavorato, fotografato
}

type analysis struct {
	total, duplicates int
	rows              []parsedRow // valide, duplicati compresi
	errors            []RowError
}

const maxImportRows = 50_000

// errorRows conta le righe con almeno un errore (una riga può avere più errori).
func (a *analysis) errorRows() int {
	rows := map[int]bool{}
	for _, e := range a.errors {
		rows[e.Row] = true
	}
	return len(rows)
}

// sheet è un CSV aperto: intestazione letta e colonne dei campi risolte.
type sheet struct {
	rd       *csv.Reader
	fieldCol map[string]int
	defaults map[string]string
}

// openSheet legge l'intestazione e collega ogni campo mappato alla sua colonna.
func openSheet(m Mapping, content string) (*sheet, error) {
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
	return &sheet{rd: rd, fieldCol: fieldCol, defaults: m.Defaults}, nil
}

// each scorre le righe del file (la riga 1 è l'intestazione): conta le righe e gli errori di
// lettura nell'analisi, salta le vuote e passa a fn il valore dei campi (con i default) e la
// funzione che registra un errore della riga.
func (sh *sheet) each(a *analysis, fn func(line int, get func(f string) string, fail func(field, msg string)) error) error {
	for line := 2; ; line++ {
		rec, err := sh.rd.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			a.errors = append(a.errors, RowError{Row: line, Message: "riga non leggibile: " + err.Error()})
			a.total++
			continue
		}
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue // riga vuota, o fatta di sole celle vuote come le lascia Excel
		}
		a.total++
		if a.total > maxImportRows {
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
			a.errors = append(a.errors, RowError{Row: line, Field: field, Message: msg})
		}
		if err := fn(line, get, fail); err != nil {
			return err
		}
	}
}

func dateFormatName(f string) string {
	if f == "" {
		return "AAAA-MM-GG"
	}
	return f
}

// parseAmount legge un importo con il separatore decimale indicato ("," di default) e
// restituisce i centesimi. Ammessi i separatori delle migliaia, il segno e le parentesi.
func parseAmount(v, decimal string) (int64, error) {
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
