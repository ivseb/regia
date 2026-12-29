package demand

// AskField è uno dei campi che dicono «cosa si chiede» (testo Markdown): obiettivi, requisiti di business,
// benefici attesi, perimetro e vincoli. Le organizzazioni nuove li hanno dal primo avvio (Provision); un
// modello di avvio li porta a quelle che non li hanno.
type AskField struct {
	Key, Name, Help string
	// Discovery: le parti del documento di Discovery che lo riempiono quando la richiesta nasce da lì.
	Discovery []string
}

// AskFields elenca i campi «cosa si chiede», nell'ordine in cui la scheda li impagina.
func AskFields() []AskField {
	return []AskField{
		{"obiettivi", "Obiettivi", goalsHelp, []string{"asked"}},
		{"requisiti_business", "Requisiti di business", requirementsHelp, []string{"inside"}},
		{"benefici_attesi", "Benefici attesi", benefitsHelp, []string{"goals"}},
		{"se_non_si_fa", "Che cosa succede se non si fa", inactionHelp, nil},
		{"perimetro_vincoli", "Perimetro e vincoli", scopeHelp, []string{"outside", "apps", "areas", "settled", "times", "later"}},
	}
}
