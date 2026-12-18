// Package clip accorcia i testi da salvare o da mostrare entro un numero massimo di caratteri.
// I tagli si fanno sui caratteri (rune), salvo Bytes, così non si spezza mai una lettera accentata.
package clip

import (
	"strings"
	"unicode/utf8"
)

// Runes tiene i primi n caratteri di s.
func Runes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// TrimmedRunes toglie gli spazi in testa e in coda e tiene i primi n caratteri.
func TrimmedRunes(s string, n int) string {
	return Runes(strings.TrimSpace(s), n)
}

// Ellipsis tiene i primi n caratteri di s e, se ha tagliato, aggiunge «…».
func Ellipsis(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// Bytes tiene i primi n byte di s: serve dove il limite è sulla dimensione (intestazioni, colonne
// a lunghezza fissa) e il testo è già ASCII.
func Bytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
