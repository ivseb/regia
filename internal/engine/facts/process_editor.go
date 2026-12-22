package facts

import (
	"regia/internal/engine/visibility"
)

var phaseCategoryNames = []visibility.NamedKey{{Key: "todo", Name: "da iniziare"}, {Key: "in_progress", Name: "in corso"}, {Key: "done", Name: "conclusa"}, {Key: "cancelled", Name: "annullata"}}

// phaseCategoryValueNames: i nomi delle categorie come nomi dei valori del fatto «category».
func phaseCategoryValueNames() map[string]string {
	out := make(map[string]string, len(phaseCategoryNames))
	for _, c := range phaseCategoryNames {
		out[c.Key] = c.Name
	}
	return out
}
