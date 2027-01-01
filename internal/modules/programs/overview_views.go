package programs

// OverviewView descrive il documento composto da ProgramsOverview. Le unità
// provengono da FocusUnits e includono la profondità nell'albero visibile.
type OverviewView struct {
	Admin      bool            `json:"admin"`
	Explore    bool            `json:"explore"`
	Planning   bool            `json:"planning"`
	Shared     bool            `json:"shared"`
	Conditions []ConditionView `json:"conditions"`
	Tasks      []TaskView      `json:"tasks"`
	Programs   []ProgramView   `json:"programs"`
	Units      []UnitView      `json:"units"`
}

// Option identifica una scelta con la chiave stabile e il nome da mostrare.
type Option struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ConditionView riporta anche se la persona che legge può chiudere la condizione.
type ConditionView struct {
	Option
	Cycle       string `json:"cycle"`
	App         string `json:"app"`
	Application string `json:"application"`
	Due         string `json:"due"`
	Target      string `json:"target"`
	CanClose    bool   `json:"canClose"`
	Workaround  string `json:"workaround"`
}

// TaskView lega l’attività al ciclo e alla versione da verificare.
type TaskView struct {
	Option
	Cycle   string `json:"cycle"`
	Version string `json:"version"`
}

// ProgramView limita applicazioni e incarichi al programma mostrato nella panoramica.
type ProgramView struct {
	Option
	Mode   string   `json:"mode"`
	Duties []string `json:"duties"`
	Apps   []Option `json:"apps"`
}

// UnitView conserva la profondità nell’albero visibile a chi consulta la panoramica.
type UnitView struct {
	Option
	Kind  string `json:"kind"`
	Depth int    `json:"depth"`
}

// ItemView rappresenta anche la sola sintesi pubblica. In quel caso il
// riferimento all'elemento resta nullo anche se il titolo è visibile.
type ItemView struct {
	Program   string  `json:"program"`
	Owner     string  `json:"owner"`
	Milestone *string `json:"milestone"`
	Ref       *string `json:"ref"`
	Title     string  `json:"title"`
	Summary   string  `json:"summary"`
}

// ConfigurationView comprende sia i programmi configurati sia gli elenchi
// tra cui scegliere incarichi, spazi e applicazioni.
type ConfigurationView struct {
	Programs     []ConfiguredProgram `json:"programs"`
	Members      []Option            `json:"members"`
	Groups       []Option            `json:"groups"`
	Spaces       []SpaceView         `json:"spaces"`
	Teams        []TeamView          `json:"teams"`
	Units        []Option            `json:"units"`
	Applications []ApplicationView   `json:"applications"`
}

// ConfiguredProgram non espone la motivazione fornita al salvataggio.
// Il responsabile dell'unità organizzativa può mancare.
type ConfiguredProgram struct {
	Option
	Revision     int           `json:"revision"`
	Mode         string        `json:"mode"`
	Unit         string        `json:"unit"`
	Owner        *string       `json:"owner"`
	Triage       string        `json:"triage"`
	Descendants  bool          `json:"descendants"`
	Archived     bool          `json:"archived"`
	Until        string        `json:"until"`
	Assignments  []Assignment  `json:"assignments"`
	Spaces       []string      `json:"spaces"`
	Applications []Application `json:"applications"`
}

// SpaceView distingue gli spazi selezionabili per tipo, anche a parità di nome.
type SpaceView struct {
	Option
	Kind string `json:"kind"`
}

// TeamView include i team senza spazio e indica se sono pronti per l’assegnazione.
type TeamView struct {
	Option
	Space *string `json:"space"`
	Ready bool    `json:"ready"`
}

// ApplicationView ammette applicazioni a cui non è stato assegnato un team.
type ApplicationView struct {
	Option
	Team *string `json:"team"`
}

// SaveView descrive saveResult dopo l'inserimento dei due elenchi
// di ProgramAudience. L'anteprima ha la stessa forma del salvataggio.
type SaveView struct {
	After  []AudienceMember `json:"after"`
	Before []AudienceMember `json:"before"`
	ID     string           `json:"id"`
}

// AudienceMember distingue gli incarichi di una persona dai suoi diritti di pianificazione.
type AudienceMember struct {
	Option
	Duties   []string `json:"duties"`
	Planning []string `json:"planning"`
}
