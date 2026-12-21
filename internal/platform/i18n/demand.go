package i18n

func init() {
	Register(map[string]Msg{
		"validation.demand.estimate_range": {It: "Il massimo è minore del minimo.", En: "The maximum is lower than the minimum."},
	})
}
