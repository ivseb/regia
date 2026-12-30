package i18n

func init() {
	Register(map[string]Msg{
		"validation.demand.drivers_many":    {It: "Le motivazioni sono troppe: tienine al massimo 30.", En: "There are too many reasons: keep at most 30."},
		"validation.demand.drivers_twice":   {It: "Due motivazioni hanno lo stesso nome: cambiane una.", En: "Two reasons have the same name: change one of them."},
		"validation.demand.questions_many":  {It: "Ci sono già troppe domande: rispondi o togline qualcuna.", En: "There are too many questions already: answer or remove some."},
		"validation.demand.verify_empty":    {It: "Non c'è ancora una stima da verificare.", En: "There is no estimate to check yet."},
		"validation.demand.proposal_amount": {It: "Scrivi quanto costa secondo te.", En: "Write how much you think it costs."},
		"validation.demand.proposal_same":   {It: "È la stessa stima della richiesta: se va bene, confermala.", En: "This is the same estimate as the request: if it is right, confirm it."},
		"validation.demand.estimate_range":  {It: "Il massimo è minore del minimo.", En: "The maximum is lower than the minimum."},

		// Domande della guida quando il modello non ne fa una e manca ancora un punto importante.
		"guided.ask.goal":       {It: "Che cosa dovrebbe succedere di diverso?", En: "What should happen instead?"},
		"guided.ask.people":     {It: "Chi se ne occupa oggi?", En: "Who does this today?"},
		"guided.ask.weight":     {It: "Quanto pesa oggi, più o meno?", En: "Roughly, what does it cost today?"},
		"guided.ask.constraint": {It: "Entro quando ti serve?", En: "When do you need it by?"},
	})
}
