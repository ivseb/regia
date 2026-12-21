package i18n

func init() {
	Register(map[string]Msg{
		"ai.provider_changed": {It: "Le impostazioni del fornitore AI sono cambiate. Ricaricale e ripeti la prova.", En: "The AI provider settings changed. Reload them and run the test again."},
	})
}
