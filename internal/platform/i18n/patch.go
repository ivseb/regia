package i18n

func init() {
	Register(map[string]Msg{
		"request.patch.object":    {It: "La modifica richiede un oggetto JSON.", En: "The patch requires a JSON object."},
		"request.patch.duplicate": {It: "Indica ogni campo una sola volta.", En: "Specify each field only once."},
		"request.patch.title":     {It: "Il titolo non può essere nullo.", En: "The title cannot be null."},
	})
}
