package core

// ItemCreated è il contenuto della riga di registro scritta alla creazione di una voce del piano.
type ItemCreated struct {
	ProjectID string `json:"project_id"`
}

// ItemActivity è il contenuto dell'evento di storia che nomina una voce del piano.
type ItemActivity struct {
	Item string `json:"item"`
	Kind string `json:"kind,omitempty"`
}

// ScheduledDates è il contenuto dell'evento di storia con le nuove date di una voce.
type ScheduledDates struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// ProgressActivity è il contenuto dell'evento di storia dell'avanzamento dichiarato, con la nota.
type ProgressActivity struct {
	Percent float64 `json:"percent"`
	Note    string  `json:"note"`
}

// ProgressRecorded è il contenuto della riga di registro scritta quando l'avanzamento è registrato.
type ProgressRecorded struct {
	Percent float64 `json:"percent"`
}
