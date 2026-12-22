package incidents

// Modelli delle notifiche normative oltre a DORA (dora_template.go): NIS2 (preallarme, notifica
// dell'incidente, relazione finale verso il CSIRT) e le notifiche volontarie (minacce informatiche
// significative secondo DORA, art. 19, par. 2; notifica volontaria NIS2, art. 30).
//
// Per NIS2 e per le notifiche volontarie non esiste qui un modulo ufficiale: la struttura per campi
// è nostra, ricavata dagli articoli citati, e i contenuti vanno verificati sul testo vigente e sulle
// indicazioni dell'autorità (in Italia CSIRT Italia presso l'ACN, D.lgs. 138/2024). Come per DORA la
// bozza si prepara dai dati dell'incidente e non si invia da Regia: si registra l'invio fatto fuori.
//
// Le notifiche obbligatorie nascono dalla classificazione (schemi «dora» e «nis2» attivi, cioè il
// regime dell'organizzazione); quelle volontarie le crea a mano chi gestisce l'incidente, senza
// scadenza, con le chiavi di schema VoluntaryDORA e VoluntaryNIS2.

// Chiavi di schema delle notifiche volontarie (regulatory_notifications.scheme_key).
const (
	VoluntaryDORA = "dora_voluntary"
	VoluntaryNIS2 = "nis2_voluntary"
	// VoluntaryStage è la tappa unica di una notifica volontaria.
	VoluntaryStage = "voluntary"
)

// ---------------------------------------------------------------------------
// Notifiche volontarie

// VoluntaryOption è una notifica volontaria proposta per l'incidente.
type VoluntaryOption struct {
	Key       string `json:"key"`
	Regime    string `json:"regime"`
	Name      string `json:"name"`
	Reference string `json:"reference"`
	Available bool   `json:"available"`
	// Reason: perché non è proposta (mandatory = l'incidente va già notificato per obbligo;
	// regime_inactive = il regime non è attivo nell'organizzazione; exists = già creata).
	Reason string `json:"reason,omitempty"`
	// NotificationID: la notifica volontaria già creata.
	NotificationID string `json:"notification_id,omitempty"`
}
