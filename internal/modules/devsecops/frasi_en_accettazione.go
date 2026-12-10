package devsecops

import "regia/internal/platform/i18n"

// L'inglese delle frasi della regola «UAT firmato» (gate_accettazione.go).
func init() {
	i18n.RegisterPhrases([][2]string{
		{"UAT firmato", "Signed UAT"},
		{"Manca l'accettazione del business per {x}.", "The business acceptance for {x} is missing."},
		{"L'UAT non è richiesto: la condizione «{x}» non è vera.", "The UAT is not required: the condition “{x}” is not true."},
		{"UAT di {x} firmato da {y}.", "UAT of {x} signed by {y}."},
		{"UAT di {x} non firmato: {y}.", "UAT of {x} not signed: {y}."},
		{"criteri non soddisfatti ({x})", "exit criteria not met ({x})"},
		{"la firma è stata chiesta e aspetta la decisione", "the signature has been requested and is waiting for a decision"},
		{"la firma è stata respinta", "the signature was rejected"},
		{"la firma non è stata ancora chiesta", "the signature has not been requested yet"},
		{"1 caso bloccato", "1 blocked case"},
		{"{n} casi bloccati", "{n} blocked cases"},
		{"1 caso fallito", "1 failed case"},
		{"{n} casi falliti", "{n} failed cases"},
		{"1 caso non eseguito", "1 case not run"},
		{"{n} casi non eseguiti", "{n} cases not run"},
	})
}
