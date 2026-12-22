package config

import (
	"regexp"
)

// UuidRe riconosce un identificativo scritto in minuscolo.
var UuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
