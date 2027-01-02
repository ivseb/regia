package i18n

func init() {
	Register(map[string]Msg{
		"query.unsortable": {
			It: "Non si può ordinare per «{name}». Puoi ordinare, per esempio, per fase, titolo, ultimo aggiornamento o data di creazione.",
			En: "You cannot sort by “{name}”. You can sort, for example, by stage, title, last update or creation date.",
		},
	})
}
