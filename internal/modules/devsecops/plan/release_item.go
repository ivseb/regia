package plan

// Rilascio → elementi e «in produzione dal…» (docs/development/element-commits.md).
//
// Un rilascio contiene i commit dello stesso servizio fra il rilascio precedente nello stesso
// ambiente (esclusi i gemelli con la stessa versione) e questo. Un elemento è in produzione
// quando, per ogni servizio su cui ha commit, c'è un deploy di produzione riuscito (o un
// rilascio di produzione) con data ≥ del suo ultimo commit su quel servizio, di una versione
// che non era già in produzione prima di quel commit; la data è la più recente fra quelle.

// Gruppi delle note di rilascio.
const (
	NoteNew   = "new"   // novità
	NoteFix   = "fix"   // correzioni
	NoteOther = "other" // altro
)

// NoteGroup sceglie il gruppo delle note dal tipo dell'elemento.
func NoteGroup(typeKey string) string {
	switch typeKey {
	case "story", "epic", "feature", "change_request", "business_request", "requirement":
		return NoteNew
	case "bug", "incident", "problem", "defect", "vulnerability":
		return NoteFix
	}
	return NoteOther
}

// ReleaseItem è un elemento contenuto in un rilascio.
type ReleaseItem struct {
	Proof         string `json:"proof,omitempty"`
	Evidence      string `json:"evidence,omitempty"`
	Tests         int    `json:"tests,omitempty"`
	Passed        int    `json:"passed,omitempty"`
	Failed        int    `json:"failed,omitempty"`
	ID            string `json:"id"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	Type          string `json:"type"`
	TypeName      string `json:"type_name"`
	State         string `json:"state"`
	StateCategory string `json:"state_category"`
	Group         string `json:"group"`
	Commits       int    `json:"commits"`
	// Continues: l'elemento ha commit successivi su questo servizio (il lavoro prosegue in un
	// rilascio seguente).
	Continues bool `json:"continues"`
	// Manual: l'elemento è stato collegato a mano (plans.go): da chi, quando e perché.
	Manual *ManualLink `json:"manual,omitempty"`
}
