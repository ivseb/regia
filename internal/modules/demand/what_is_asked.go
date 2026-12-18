package demand

// AskField è uno dei campi che dicono «cosa si chiede» (testo Markdown): obiettivi, requisiti di business,
// benefici attesi, perimetro e vincoli. Le organizzazioni nuove li hanno dal primo avvio (Provision); un
// modello di avvio li porta a quelle che non li hanno.
type AskField struct {
	Key, Name, Help string
}

// AskFields elenca i campi «cosa si chiede», nell'ordine in cui la scheda li impagina.
func AskFields() []AskField {
	return []AskField{
		{"obiettivi", "Obiettivi", goalsHelp},
		{"requisiti_business", "Requisiti di business", requirementsHelp},
		{"benefici_attesi", "Benefici attesi", benefitsHelp},
		{"perimetro_vincoli", "Perimetro e vincoli", scopeHelp},
	}
}
