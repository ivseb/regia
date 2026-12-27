package importsheet

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"regia/internal/modules/work"
)

// ParseHours legge le ore ("1,5", "0.25", "1h30", "1:30") e restituisce i minuti.
// decimal è il separatore decimale del profilo ("," di default).
func ParseHours(v, decimal string) (int, error) {
	orig := v
	if strings.ContainsAny(v, ":hHmMgG") { // durata scritta a mano
		n, err := work.ParseMinutes(v)
		if err != nil {
			return 0, fmt.Errorf("ore %q non valide", orig)
		}
		return n, nil
	}
	if decimal == "" {
		decimal = ","
	}
	v = strings.NewReplacer(" ", "", " ", "", "'", "").Replace(v)
	if decimal == "," {
		v = strings.ReplaceAll(strings.ReplaceAll(v, ".", ""), ",", ".")
	} else {
		v = strings.ReplaceAll(v, ",", "")
	}
	r, ok := new(big.Rat).SetString(v)
	if v == "" || !ok {
		return 0, fmt.Errorf("ore %q non valide", orig)
	}
	r.Mul(r, big.NewRat(60, 1))
	f, _ := r.Float64()
	if f > 1e9 || f < -1e9 {
		return 0, fmt.Errorf("ore %q fuori misura", orig)
	}
	if f < 0 {
		return int(f - 0.5), nil
	}
	return int(f + 0.5), nil
}

// ParseDuration legge la durata di una riga: ore (decimali o scritte a mano) o minuti interi.
func ParseDuration(field, v, decimal string) (int, error) {
	if field == "hours" {
		return ParseHours(v, decimal)
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("minuti %q non validi", v)
	}
	return n, nil
}
