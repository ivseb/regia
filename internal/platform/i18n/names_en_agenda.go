package i18n

// Nomi di sistema dell'agenda prenotabile degli organi (internal/modules/governance/booking.go): in un file a
// parte, così chi lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Esito atteso dall'organo (data promessa)":  "Outcome expected from the body (promised date)",
		"L'esito promesso dall'organo è in ritardo": "The outcome promised by the body is late",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
