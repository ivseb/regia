package i18n

func init() {
	Register(map[string]Msg{
		"conflict.sandbox_scorecard": {It: "Non puoi ricreare l’ambiente di prova perché perderesti le schede di valutazione pubblicate.", En: "You cannot recreate the sandbox because published scorecards would be lost."},
	})
}
