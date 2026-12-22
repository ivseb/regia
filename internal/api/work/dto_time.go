package work

import "regia/internal/modules/work"

// Richieste e risposte dei percorsi di tempo, team, assenze e spazi: le chiavi JSON sono
// quelle lette dall'interfaccia.

// timesheetCellsRequest imposta le celle della settimana indicata.
type timesheetCellsRequest struct {
	Week  string           `json:"week"`
	Cells []work.CellInput `json:"cells"`
}

// timesheetWeekRequest indica la settimana su cui agire; vuota è quella corrente.
type timesheetWeekRequest struct {
	Week string `json:"week"`
}

// timesheetMemberWeekRequest riapre la settimana di una persona, o ne lascia chiusa la correzione, con un motivo.
type timesheetMemberWeekRequest struct {
	Member string `json:"member"`
	Week   string `json:"week"`
	Reason string `json:"reason"`
}

// timesheetCorrectionRequest chiede di correggere una settimana approvata.
type timesheetCorrectionRequest struct {
	Week   string `json:"week"`
	Reason string `json:"reason"`
}

// timesheetCopyResponse dice quante celle sono state copiate e restituisce la settimana aggiornata.
type timesheetCopyResponse struct {
	Copied    int             `json:"copied"`
	Timesheet *work.Timesheet `json:"timesheet"`
}

// pendingWeeksResponse elenca le settimane in attesa di decisione.
type pendingWeeksResponse struct {
	Items []work.PendingWeek `json:"items"`
}

// lastBulkResponse riporta l'ultima modifica di massa annullabile; null se non ce n'è.
type lastBulkResponse struct {
	Last *work.LastBulk `json:"last"`
}

// teamsResponse elenca i team con le loro persone.
type teamsResponse struct {
	Items []work.TeamView `json:"items"`
}

// absencesResponse elenca le assenze del periodo.
type absencesResponse struct {
	Items []work.Absence `json:"items"`
}

// spacesResponse elenca gli spazi dei team e i team ancora senza spazio.
type spacesResponse struct {
	Items             []work.TeamSpace        `json:"items"`
	TeamsWithoutSpace []work.TeamWithoutSpace `json:"teams_without_space"`
}

// loggedTimeResponse è la risposta alla registrazione di ore: l'id, se il costo è stato calcolato e il riepilogo.
type loggedTimeResponse struct {
	ID     string            `json:"id"`
	Costed bool              `json:"costed"`
	Time   *work.TimeSummary `json:"time"`
}

// myWorkResponse riporta gli elementi assegnati e le voci di piano dei progetti.
type myWorkResponse struct {
	Items []work.MyItem   `json:"items"`
	Plan  []work.PlanItem `json:"plan"`
}
