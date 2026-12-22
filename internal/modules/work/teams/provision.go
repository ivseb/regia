package teams

import (
	"regia/internal/modules/work/core"
)

// TypeKeys elenca le chiavi dei tipi di lavoro del modulo.
func TypeKeys() []string {
	out := make([]string, len(core.WorkTypes))
	for i, t := range core.WorkTypes {
		out[i] = t.Key
	}
	return out
}
