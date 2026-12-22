package importer

import (
	"strings"
)

// ---------------------------------------------------------------------
// Proposte di default

// defaultType: il tipo di Regia per i nomi comuni dei tipi d'origine.
func defaultType(src string) string {
	s := strings.ToLower(strings.TrimSpace(src))
	switch {
	case s == "epic" || s == "epica" || strings.Contains(s, "epic"):
		return "epic"
	case s == "bug" || strings.Contains(s, "bug") || strings.Contains(s, "defect") || strings.Contains(s, "difetto") || s == "incident" || s == "problema":
		return "bug"
	case strings.Contains(s, "sub-task") || strings.Contains(s, "subtask") || strings.Contains(s, "sottotask") || s == "task" || s == "attività" || s == "compito":
		return "task"
	}
	return "story"
}

// defaultPhase: la fase del tipo con la categoria dedotta dallo stato.
func defaultPhase(tt *typeTarget, status, cat string) string {
	g := guessCategory(status)
	if g == "" {
		g = categoryOfSource(cat)
	}
	for _, s := range tt.info.States {
		if strings.EqualFold(s.Name, status) {
			return s.Name
		}
	}
	switch g {
	case "todo":
		return pickPhase(tt, "todo", 0)
	case "in_progress":
		return pickPhase(tt, "in_progress", 0)
	case "review":
		if n := pickPhase(tt, "in_progress", 1); n != "" {
			return n
		}
		return pickPhase(tt, "in_progress", 0)
	case "verify":
		for _, s := range tt.info.States {
			if strings.EqualFold(s.Name, "Da verificare") {
				return s.Name
			}
		}
		if n := pickPhase(tt, "in_progress", 1); n != "" {
			return n
		}
		return pickPhase(tt, "in_progress", 0)
	case "done":
		return pickPhase(tt, "done", 0)
	case "cancelled":
		return pickPhase(tt, "cancelled", 0)
	}
	return ""
}

// categoryOfSource traduce la categoria di stato dell'origine in quella interna.
func categoryOfSource(cat string) string {
	switch strings.ToLower(cat) {
	case "to do", "da fare", "new":
		return "todo"
	case "in progress", "in corso", "indeterminate":
		return "in_progress"
	case "done", "fatto", "completata":
		return "done"
	}
	return ""
}

// pickPhase sceglie l'nth-esima fase della categoria sul percorso; se non c'è ripiega sulla prima della categoria.
func pickPhase(tt *typeTarget, cat string, nth int) string {
	i := 0
	for _, s := range tt.info.States {
		if s.Category == cat && !s.OffPath {
			if i == nth {
				return s.Name
			}
			i++
		}
	}
	for _, s := range tt.info.States {
		if s.Category == cat {
			return s.Name
		}
	}
	return ""
}

// defaultPriority: priorità comuni di Jira e YouTrack → opzioni di Priorità (Bloccante,
// Alta, Normale, Bassa); senza corrispondenza si crea l'opzione con lo stesso nome.
func defaultPriority(f *fieldMeta, src string) string {
	if f == nil {
		return src
	}
	if n, ok := f.optionNames[strings.ToLower(src)]; ok {
		return n
	}
	s := strings.ToLower(src)
	var want []string
	switch s {
	case "highest", "blocker", "show-stopper", "showstopper", "critical", "urgent", "bloccante", "critica", "urgente":
		want = []string{"bloccante", "alta"}
	case "high", "major", "alta", "important":
		want = []string{"alta"}
	case "medium", "normal", "normale", "media":
		want = []string{"normale", "media"}
	case "low", "lowest", "minor", "trivial", "bassa", "minore":
		want = []string{"bassa"}
	}
	for _, w := range want {
		if n, ok := f.optionNames[w]; ok {
			return n
		}
	}
	return src
}

// defaultRelation: tipi di collegamento comuni → relazioni di Regia.
func defaultRelation(t string) string {
	s := strings.ToLower(t)
	switch {
	case strings.Contains(s, "block") || strings.Contains(s, "depend") || strings.Contains(s, "blocc"):
		return "blocks"
	case strings.Contains(s, "duplic"):
		return "duplicates"
	case strings.Contains(s, "subtask"):
		return ""
	}
	return "relates"
}

// relazioni create dall'import se mancano.
var builtinRelations = []struct {
	key, out, in string
	directed     bool
}{
	{"blocks", "blocca", "è bloccato da", true},
	{"relates", "collegato a", "collegato a", false},
	{"duplicates", "duplica", "è duplicato da", true},
}

func builtinRelation(k string) bool {
	for _, r := range builtinRelations {
		if r.key == k {
			return true
		}
	}
	return false
}
