package engine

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
	MeaningBozza         = "bozza"
	MeaningInviata       = "inviata"
	MeaningPresaInCarico = "presa_in_carico"
	MeaningValutazione   = "valutazione"
	MeaningPriorita      = "priorita"
	MeaningApprovazione  = "approvazione"
	MeaningApprovata     = "approvata"
	// MeaningEsecuzione vale sia per la richiesta sia per il progetto.
	MeaningEsecuzione = "esecuzione"
	// Progetto.
	MeaningPianificazione = "pianificazione"
	MeaningChiusura       = "chiusura"
	// Parte del progetto (work package): chi la realizza l'ha accettata, il lavoro non è ancora partito.
	MeaningAccettata = "accettata"
)

// Meanings è il vocabolario ammesso, nell'ordine in cui lo si presenta.
var Meanings = []string{
	MeaningBozza, MeaningInviata, MeaningPresaInCarico, MeaningValutazione, MeaningPriorita,
	MeaningApprovazione, MeaningApprovata, MeaningEsecuzione,
	MeaningPianificazione, MeaningChiusura,
	MeaningAccettata,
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
	"bozza":             MeaningBozza,
	"inviata":           MeaningInviata,
	"triage":            MeaningPresaInCarico,
	"valutazione":       MeaningValutazione,
	"stima di massima":  MeaningValutazione,
	"prioritizzazione":  MeaningPriorita,
	"approvazione":      MeaningApprovazione,
	"pianificazione":    MeaningApprovata,
	"in esecuzione":     MeaningEsecuzione,
	"in pianificazione": MeaningPianificazione,
	"in chiusura":       MeaningChiusura,
	"accettato":         MeaningAccettata,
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

// MeaningOf dà il significato (già risolto) della fase con quel nome tra gli stati; vuoto se la fase
// non c'è o non ne ha.
func MeaningOf(states []State, name string) string {
	if s, ok := findState(states, name); ok {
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
	"business_request": {MeaningBozza, MeaningInviata, MeaningPresaInCarico, MeaningValutazione, MeaningPriorita,
		MeaningApprovazione, MeaningApprovata, MeaningEsecuzione},
	"project":      {MeaningPianificazione, MeaningEsecuzione, MeaningChiusura},
	"work_package": {MeaningAccettata},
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
