package i18n

// Nomi dei valori dei fatti che sono codici (FactInfo.ValueNames dei moduli): stanno dentro le
// condizioni scritte a parole («Classificazione dei dati è dati personali»), quindi in minuscolo.
// In un file a parte, così chi lavora su altri moduli non tocca le stesse righe di names_en.go.
var factValueNamesEn = map[string]string{
	// Categorie delle fasi (motore)
	"da iniziare": "to do",
	"in corso":    "in progress",
	"conclusa":    "done",
	"annullata":   "cancelled",
	// Criticità delle applicazioni
	"bassa":   "low",
	"media":   "medium",
	"alta":    "high",
	"critica": "critical",
	// Tipi di dati dell'applicazione
	"dati personali":               "personal data",
	"dati particolari":             "special category data",
	"dati giudiziari":              "judicial data",
	"dati finanziari":              "financial data",
	"credenziali":                  "credentials",
	"solo dati aziendali":          "company data only",
	"solo dati pubblici o tecnici": "public or technical data only",
	// Tipo di intervento sull'applicazione
	"nuova":          "new",
	"modifica":       "change",
	"configurazione": "configuration",
	"dismissione":    "decommissioning",
	"nessuna":        "none",
	"solo verifica":  "verification only",
	"da valutare":    "to be assessed",
	// Valutazione TIME
	"tollerare": "tolerate",
	"investire": "invest",
	"migrare":   "migrate",
	"eliminare": "eliminate",
	// Rischi: trattamento, accettazione, sostituibilità del fornitore
	"mitigare":        "mitigate",
	"accettare":       "accept",
	"trasferire":      "transfer",
	"evitare":         "avoid",
	"in approvazione": "pending approval",
	"accettato":       "accepted",
	"non approvata":   "rejected",
	"scaduta":         "expired",
	"facile":          "easy",
	"difficile":       "hard",
	"impossibile":     "not substitutable",
	// Incidenti: perdita di dati e causa
	"disponibilità":       "availability",
	"integrità":           "integrity",
	"riservatezza":        "confidentiality",
	"autenticità":         "authenticity",
	"attacco informatico": "cyber attack",
	"errore di processo":  "process error",
	"guasto di sistema":   "system failure",
	"evento esterno":      "external event",
	"errore umano":        "human error",
	"fornitore terzo":     "third-party provider",
	// Change: esposizione e via dell'autorizzazione
	"esposte":                        "exposed",
	"interne":                        "internal",
	"modello standard":               "standard model",
	"responsabile dell'applicazione": "application owner",
	"CAB in seduta":                  "CAB meeting",
	"sistema esterno":                "external system",
	// Controlli: frequenza ed efficacia
	"continua":     "continuous",
	"mensile":      "monthly",
	"trimestrale":  "quarterly",
	"semestrale":   "semiannual",
	"annuale":      "annual",
	"biennale":     "biennial",
	"non valutata": "not assessed",
	"efficace":     "effective",
	"parziale":     "partial",
	"inefficace":   "ineffective",
	// Proposta di budget
	"in bozza":  "draft",
	"approvata": "approved",
	// Aderenza della pipeline
	"aderente":        "adherent",
	"fuori politica":  "out of policy",
	"non in pipeline": "not on a pipeline",
	// Esito del test di continuità
	"superato":             "passed",
	"superato con rilievi": "passed with findings",
	"non superato":         "failed",
	// Progetti: modo di consegna e modello
	"agile":                   "agile",
	"a cascata":               "waterfall",
	"affidato a un fornitore": "outsourced to a supplier",
	"misto":                   "mixed",
	"commessa":                "contract",
	// Stadio del requisito
	"da accettare":     "to accept",
	"in realizzazione": "being implemented",
	"da verificare":    "to verify",
	"verificato":       "verified",
	"in deroga":        "waived",
	"non applicabile":  "not applicable",
}

func init() {
	for it, en := range factValueNamesEn {
		namesEn[it] = en
	}
}
