package core

import (
	"regexp"
)

var (
	// KeyRe è la forma ammessa per la chiave di un quadro normativo.
	KeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	// RefRe è la forma ammessa per il riferimento di un requisito dentro il quadro.
	RefRe = regexp.MustCompile(`^[^\s:][^\r\n]{0,63}$`)
)
