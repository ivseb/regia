// Package xlsx legge le celle di un foglio Excel: solo i valori, senza formule, stili o macro. Serve a importare i fogli
// che una persona scarica da un altro strumento; i limiti fermano un archivio costruito per riempire la memoria.
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	maxPart  = 100 << 20 // byte decompressi di una parte
	maxRows  = 100_000
	maxCols  = 200
	maxCells = 3_000_000
)

// ErrInvalid: il file non è un foglio di calcolo leggibile.
var ErrInvalid = errors.New("il file non è un foglio Excel (.xlsx) leggibile")

// ErrTooLarge: il foglio supera i limiti di lettura.
var ErrTooLarge = errors.New("il foglio è troppo grande")

// Sheet è un foglio: ogni riga ha le celle come testo, le date come numero di giorni (vedi Date).
type Sheet struct {
	Name string
	Rows [][]string
}

// Read legge tutti i fogli di un file .xlsx, nell'ordine in cui si vedono.
func Read(data []byte) ([]Sheet, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, ErrInvalid
	}
	parts := map[string]*zip.File{}
	for _, f := range z.File {
		parts[strings.TrimPrefix(f.Name, "/")] = f
	}
	names, err := sheetParts(parts)
	if err != nil {
		return nil, err
	}
	shared, err := sharedStrings(parts["xl/sharedStrings.xml"])
	if err != nil {
		return nil, err
	}
	out := make([]Sheet, 0, len(names))
	cells := 0
	for _, n := range names {
		rows, err := readRows(parts[n.part], shared, &cells)
		if err != nil {
			return nil, err
		}
		out = append(out, Sheet{Name: n.name, Rows: rows})
	}
	return out, nil
}

// Date legge una data scritta come numero di giorni di Excel. Il foglio non dice il fuso: vale quello di chi importa.
func Date(cell string, loc *time.Location) (time.Time, bool) {
	days, err := strconv.ParseFloat(strings.TrimSpace(cell), 64)
	if err != nil || days < 1 || days > 2_958_465 {
		return time.Time{}, false
	}
	whole := int(days)
	seconds := int((days-float64(whole))*86400 + 0.5)
	return time.Date(1899, 12, 30+whole, 0, 0, seconds, 0, loc), true
}

type sheetPart struct{ name, part string }

func sheetParts(parts map[string]*zip.File) ([]sheetPart, error) {
	var book struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := decode(parts["xl/workbook.xml"], &book); err != nil {
		return nil, err
	}
	if err := decode(parts["xl/_rels/workbook.xml.rels"], &rels); err != nil {
		return nil, err
	}
	target := map[string]string{}
	for _, r := range rels.Items {
		if p, ok := strings.CutPrefix(r.Target, "/"); ok {
			target[r.ID] = p
		} else {
			target[r.ID] = path.Join("xl", r.Target)
		}
	}
	out := []sheetPart{}
	for _, s := range book.Sheets {
		// Un foglio che è solo un grafico non ha celle.
		if p := target[s.ID]; parts[p] != nil && strings.Contains(p, "worksheets/") {
			out = append(out, sheetPart{s.Name, p})
		}
	}
	if len(out) == 0 {
		return nil, ErrInvalid
	}
	return out, nil
}

func open(f *zip.File) (io.ReadCloser, error) {
	if f == nil {
		return nil, ErrInvalid
	}
	if f.UncompressedSize64 > maxPart {
		return nil, ErrTooLarge
	}
	r, err := f.Open()
	if err != nil {
		return nil, ErrInvalid
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(r, maxPart), r}, nil
}

func decode(f *zip.File, into any) error {
	r, err := open(f)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := xml.NewDecoder(r).Decode(into); err != nil {
		return ErrInvalid
	}
	return nil
}

// richText è un testo di Excel: intero, oppure a pezzi con formati diversi.
type richText struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

// String unisce i pezzi.
func (t richText) String() string {
	s := t.Text
	for _, r := range t.Runs {
		s += r.Text
	}
	return s
}

func sharedStrings(f *zip.File) ([]string, error) {
	if f == nil {
		return nil, nil
	}
	out := []string{}
	err := elements(f, "si", func(d *xml.Decoder, start xml.StartElement) error {
		var t richText
		if err := d.DecodeElement(&t, &start); err != nil {
			return ErrInvalid
		}
		out = append(out, t.String())
		if len(out) > maxCells {
			return ErrTooLarge
		}
		return nil
	})
	return out, err
}

// elements chiama each per ogni elemento con quel nome, uno alla volta, senza tenere in memoria tutta la parte.
func elements(f *zip.File, name string, each func(*xml.Decoder, xml.StartElement) error) error {
	r, err := open(f)
	if err != nil {
		return err
	}
	defer r.Close()
	d := xml.NewDecoder(r)
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return ErrInvalid
		}
		if start, ok := tok.(xml.StartElement); ok && start.Name.Local == name {
			if err := each(d, start); err != nil {
				return err
			}
		}
	}
}

type rowXML struct {
	Cells []struct {
		Ref    string   `xml:"r,attr"`
		Type   string   `xml:"t,attr"`
		Value  string   `xml:"v"`
		Inline richText `xml:"is"`
	} `xml:"c"`
}

func readRows(f *zip.File, shared []string, cells *int) ([][]string, error) {
	out := [][]string{}
	err := elements(f, "row", func(d *xml.Decoder, start xml.StartElement) error {
		var row rowXML
		if err := d.DecodeElement(&row, &start); err != nil {
			return ErrInvalid
		}
		line, filled := []string{}, false
		for _, c := range row.Cells {
			// Le celle vuote non ci sono: la posizione la dice il riferimento.
			at := column(c.Ref)
			if at < 0 {
				at = len(line)
			}
			if at >= maxCols {
				continue
			}
			for len(line) <= at {
				line = append(line, "")
			}
			line[at] = c.Value
			switch c.Type {
			case "s":
				line[at] = ""
				if i, err := strconv.Atoi(c.Value); err == nil && i >= 0 && i < len(shared) {
					line[at] = shared[i]
				}
			case "inlineStr":
				line[at] = c.Inline.String()
			case "e": // una formula in errore non è un valore
				line[at] = ""
			}
			filled = filled || strings.TrimSpace(line[at]) != ""
		}
		if *cells += len(line); *cells > maxCells || len(out) >= maxRows {
			return ErrTooLarge
		}
		if filled {
			out = append(out, line)
		}
		return nil
	})
	return out, err
}

// column dà la posizione della colonna di un riferimento: la colonna A è 0, la AB è 27. Negativa se manca.
func column(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		if n = n*26 + int(r-'A') + 1; n > maxCols {
			return maxCols
		}
	}
	return n - 1
}
