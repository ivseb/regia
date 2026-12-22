package vulns

// ---------------------------------------------------------------------------
// Orologio per fase

// Phases è il tempo di una vulnerabilità diviso per fase, in ore.
type Phases struct {
	Triage   float64 `json:"triage_hours"`
	Fix      float64 `json:"fix_hours"`
	Approval float64 `json:"approval_hours"`
	Release  float64 `json:"release_hours"`
	// Current: triage, fix, approval, exception (rischio accettato: l'orologio è fermo),
	// release o done.
	Current string `json:"current"`
}

// PhaseStats sono le mediane delle fasi (ore) delle vulnerabilità chiuse di recente.
type PhaseStats struct {
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name,omitempty"`
	Count    int      `json:"count"`
	Triage   *float64 `json:"triage_hours"`
	Fix      *float64 `json:"fix_hours"`
	Approval *float64 `json:"approval_hours"` // solo tra quelle che hanno aspettato una firma
	Release  *float64 `json:"release_hours"`
	// Within48h: critiche chiuse entro 48 ore dalla scoperta, sul totale delle critiche chiuse.
	Critical         int `json:"critical"`
	CriticalWithin48 int `json:"critical_within_48h"`
}

// PhaseDays: la finestra delle mediane per fase.
const PhaseDays = 90
