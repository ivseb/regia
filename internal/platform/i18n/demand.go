package i18n

func init() {
	Register(map[string]Msg{
		"validation.demand.estimate_range": {It: "Il massimo è minore del minimo.", En: "The maximum is lower than the minimum."},

		// Domande della guida quando il modello non ne fa una e manca ancora un punto importante.
		"guided.ask.goal":       {It: "Che cosa dovrebbe succedere di diverso?", En: "What should happen instead?"},
		"guided.ask.people":     {It: "Chi se ne occupa oggi?", En: "Who does this today?"},
		"guided.ask.weight":     {It: "Quanto pesa oggi, più o meno?", En: "Roughly, what does it cost today?"},
		"guided.ask.constraint": {It: "Entro quando ti serve?", En: "When do you need it by?"},
	})
}
