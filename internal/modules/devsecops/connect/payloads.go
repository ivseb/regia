package connect

// keyAudit è la traccia di una chiave creata o tolta: mai il segreto, solo il suo inizio.
type keyAudit struct {
	Key   string `json:"key"`
	Until string `json:"until,omitempty"`
}

// stoppedNotice avvisa chi risponde di un'applicazione che ha smesso di mandare dati.
type stoppedNotice struct {
	Event string `json:"event"`
	Since string `json:"since"`
}

// digestNotice è il riassunto per la sicurezza: quante hanno smesso, senza nomi perché qualcuna può essere riservata.
type digestNotice struct {
	Event string `json:"event"`
	Count int    `json:"count"`
}

// keyNotice avvisa che una chiave sta per scadere o è scaduta.
type keyNotice struct {
	Event string `json:"event"`
	Until string `json:"until"`
}
