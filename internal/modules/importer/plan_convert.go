package importer

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// convert legge un valore per il tipo di dato del campo di destinazione.
func (p *plan) convert(f *fieldMeta, v string) (any, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	switch f.dataType {
	case "string", "text", "url", "integer", "decimal", "boolean":
		return convertSimple(f.dataType, v)
	case "date", "datetime", "duration":
		return p.convertTime(f, v)
	case "enum":
		return p.optionName(f, v), nil
	case "member":
		return p.convertMember(v)
	}
	return nil, fmt.Errorf("tipo di campo %s non importabile", f.dataType)
}

// convertSimple converte i valori testuali, numerici e booleani.
func convertSimple(dataType, v string) (any, error) {
	switch dataType {
	case "string":
		if utf8.RuneCountInString(v) > 1000 {
			v = string([]rune(v)[:1000])
		}
		return v, nil
	case "text":
		if utf8.RuneCountInString(v) > 100_000 {
			v = string([]rune(v)[:100_000])
		}
		return v, nil
	case "url":
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(v, " \t\n") || len(v) > 2000 {
			return nil, fmt.Errorf("«%s» non è un indirizzo web", short(v))
		}
		return v, nil
	case "integer", "decimal":
		n, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, fmt.Errorf("«%s» non è un numero", short(v))
		}
		if dataType == "integer" {
			n = math.Round(n)
		}
		return n, nil
	case "boolean":
		switch strings.ToLower(v) {
		case "sì", "si", "yes", "true", "1", "x", "vero":
			return true, nil
		case "no", "false", "0", "falso":
			return false, nil
		}
		return nil, fmt.Errorf("«%s» non è sì o no", short(v))
	}
	return nil, fmt.Errorf("tipo di campo %s non importabile", dataType)
}

// convertTime converte date e durate.
func (p *plan) convertTime(f *fieldMeta, v string) (any, error) {
	switch f.dataType {
	case "date", "datetime":
		t, err := parseDate(v, p.dateFmt, p.loc)
		if err != nil {
			return nil, fmt.Errorf("«%s» non è una data", short(v))
		}
		if f.dataType == "date" {
			return dayOnly(t, p.loc).Format(time.DateOnly), nil
		}
		return t.UTC().Format(time.RFC3339), nil
	case "duration":
		mins, err := parseDurationText(v)
		if err != nil || mins < 0 {
			return nil, fmt.Errorf("«%s» non è una durata", short(v))
		}
		return math.Round(mins), nil
	}
	return nil, fmt.Errorf("tipo di campo %s non importabile", f.dataType)
}

// convertMember cerca la persona per riferimento della mappatura, nome o email.
func (p *plan) convertMember(v string) (any, error) {
	for ref, t := range p.m.Users {
		if t.Mode != "member" {
			continue
		}
		if strings.EqualFold(ref, v) {
			return t.MemberID, nil
		}
	}
	for _, mr := range p.members {
		if strings.EqualFold(mr.name, v) || (mr.email != "" && strings.EqualFold(mr.email, v)) {
			return mr.id, nil
		}
	}
	return nil, fmt.Errorf("persona «%s» senza corrispondenza", short(v))
}
