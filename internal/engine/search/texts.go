package search

import "regia/internal/platform/i18n"

// Gli errori della query che la persona legge nelle due lingue.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"query.unsortable": {
			It: "Non si può ordinare per «{name}». Puoi ordinare, per esempio, per fase, titolo, ultimo aggiornamento o data di creazione.",
			En: "You cannot sort by “{name}”. You can sort, for example, by stage, title, last update or creation date.",
		},
	})
}
