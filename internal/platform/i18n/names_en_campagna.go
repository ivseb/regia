package i18n

// Nomi di sistema della campagna di demand: le quattro fasi di partenza, il ruolo e il permesso. In un file a parte, così
// chi lavora su altri moduli non tocca le stesse righe di names_en.go. Un nome già tradotto altrove resta com'è.
func init() {
	for it, en := range map[string]string{
		"Raccolta idee":                       "Idea collection",
		"Messa a punto":                       "Refinement",
		"Stime e pianificazione":              "Estimates and planning",
		"Consolidamento del portafoglio":      "Portfolio consolidation",
		"Gestore delle campagne":              "Campaign manager",
		"Gestire le campagne delle richieste": "Manage request campaigns",
		"Crea, apre e chiude le campagne con cui si raccolgono le richieste di un anno: fasi con le date, scadenze, inviti e regole della campagna.": "Creates, opens and closes the campaigns that collect a year's requests: phases with dates, deadlines, invitations and campaign rules.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
