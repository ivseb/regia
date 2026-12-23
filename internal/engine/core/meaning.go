package core

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Significato di una fase: che cosa rappresenta nel ciclo di vita, indipendentemente dal nome che
// l'organizzazione le ha dato. Il codice che deve riconoscere «la fase di approvazione» guarda il
// significato, non il nome. Se la fase non lo dichiara, si ricava dal nome di oggi (ResolveMeaning),
// così i processi già pubblicati non cambiano comportamento.
const (
	// Richiesta.
	MeaningDraft         = "draft"
	MeaningSent          = "submitted"
	MeaningTakenInCharge = "taken_on"
	MeaningAssessment    = "assessment"
	MeaningPriority      = "priority"
	MeaningApproval      = "approval"
	MeaningApproved      = "approved"
	// MeaningExecution vale sia per la richiesta sia per il progetto.
	MeaningExecution = "execution"
	// Progetto.
	MeaningPlanning = "planning"
	MeaningClosure  = "closure"
	// Parte del progetto (work package): chi la realizza l'ha accettata, il lavoro non è ancora partito.
	MeaningAccepted = "accepted"
)

// Meanings è il vocabolario ammesso, nell'ordine in cui lo si presenta.
var Meanings = []string{
	MeaningDraft, MeaningSent, MeaningTakenInCharge, MeaningAssessment, MeaningPriority,
	MeaningApproval, MeaningApproved, MeaningExecution,
	MeaningPlanning, MeaningClosure,
	MeaningAccepted,
}

// IsMeaning dice se il significato sta nel vocabolario (la stringa vuota, cioè «non dichiarato», no).
func IsMeaning(m string) bool {
	for _, k := range Meanings {
		if k == m {
			return true
		}
	}
	return false
}

// meaningFromName è il ripiego sul nome delle fasi dei processi predefiniti (chiavi in minuscolo).
var meaningFromName = map[string]string{
	"bozza":             MeaningDraft,
	"inviata":           MeaningSent,
	"triage":            MeaningTakenInCharge,
	"valutazione":       MeaningAssessment,
	"stima di massima":  MeaningAssessment,
	"prioritizzazione":  MeaningPriority,
	"approvazione":      MeaningApproval,
	"pianificazione":    MeaningApproved,
	"in esecuzione":     MeaningExecution,
	"in pianificazione": MeaningPlanning,
	"in chiusura":       MeaningClosure,
	"accettato":         MeaningAccepted,
}

// ResolveMeaning dà il significato effettivo di una fase: quello dichiarato se c'è, altrimenti quello
// ricavato dal nome (senza distinguere maiuscole e minuscole); vuoto se nessuno dei due.
func ResolveMeaning(declared, name string) string {
	if d := strings.TrimSpace(declared); d != "" {
		return d
	}
	return meaningFromName[strings.ToLower(strings.TrimSpace(name))]
}

// StateByMeaning cerca la prima fase sul percorso principale (non OffPath) con quel significato.
// Gli stati caricati dal motore portano già il significato risolto.
func StateByMeaning(states []State, meaning string) (State, bool) {
	if meaning == "" {
		return State{}, false
	}
	for _, s := range states {
		if !s.OffPath && s.Meaning == meaning {
			return s, true
		}
	}
	return State{}, false
}

// resolveStates porta in ogni stato il significato già risolto (dichiarato oppure ricavato dal nome).
func resolveStates(states []State) []State {
	for i := range states {
		states[i].Meaning = ResolveMeaning(states[i].Meaning, states[i].Name)
	}
	return states
}

// BeforeMeaning elenca, nell'ordine del percorso, le fasi che vengono prima di quella con quel significato;
// nessuna se il percorso non ce l'ha.
func BeforeMeaning(states []State, meaning string) []string {
	out := []string{}
	for _, s := range states {
		if s.OffPath {
			continue
		}
		if s.Meaning == meaning {
			return out
		}
		out = append(out, s.Name)
	}
	return nil
}

// MeaningOf dà il significato (già risolto) della fase con quel nome tra gli stati; vuoto se la fase
// non c'è o non ne ha.
func MeaningOf(states []State, name string) string {
	if s, ok := FindState(states, name); ok {
		return s.Meaning
	}
	return ""
}

// PhaseNameByMeaning dà il nome della fase del percorso principale con quel significato nel processo
// corrente del tipo; se non c'è (o il tipo non si carica) restituisce il nome di ripiego, quello dei
// processi predefiniti.
func PhaseNameByMeaning(ctx context.Context, tx pgx.Tx, typeKey, meaning, fallback string) string {
	t, err := LoadType(ctx, tx, typeKey)
	if err != nil {
		return fallback
	}
	if st, ok := StateByMeaning(t.States, meaning); ok {
		return st.Name
	}
	return fallback
}

// MeaningInfo è un significato che una fase del tipo può dichiarare, con i nomi di fase da cui si ricava
// quando nessuna fase lo dichiara (per l'editor del processo).
type MeaningInfo struct {
	Key   string   `json:"key"`
	Names []string `json:"names"`
}

// meaningsByType: quali significati hanno un effetto, per tipo di elemento. Gli altri tipi non ne hanno.
var meaningsByType = map[string][]string{
	"business_request": {MeaningDraft, MeaningSent, MeaningTakenInCharge, MeaningAssessment, MeaningPriority,
		MeaningApproval, MeaningApproved, MeaningExecution},
	"project":      {MeaningPlanning, MeaningExecution, MeaningClosure},
	"work_package": {MeaningAccepted},
}

// meaningDefaultNames: i nomi di fase dei processi di partenza, nell'ordine in cui si presentano.
var meaningDefaultNames = []string{"Bozza", "Inviata", "Triage", "Valutazione", "Stima di massima", "Prioritizzazione",
	"Approvazione", "Pianificazione", "In esecuzione", "In pianificazione", "In chiusura", "Accettato"}

// MeaningsFor elenca i significati che le fasi di quel tipo possono dichiarare (vuoto se il tipo non ne usa).
func MeaningsFor(typeKey string) []MeaningInfo {
	keys := meaningsByType[typeKey]
	out := make([]MeaningInfo, 0, len(keys))
	for _, k := range keys {
		info := MeaningInfo{Key: k, Names: []string{}}
		for _, n := range meaningDefaultNames {
			if meaningFromName[strings.ToLower(n)] == k {
				info.Names = append(info.Names, n)
			}
		}
		out = append(out, info)
	}
	return out
}
