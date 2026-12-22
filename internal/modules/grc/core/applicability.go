package core

import (
	"regia/internal/engine"
)

// SysActor è un attore interno che può solo leggere gli elementi: serve a risolvere i riferimenti senza dipendere dai permessi di chi chiede.
var SysActor = engine.Actor{Permissions: []string{"element.read"}}
