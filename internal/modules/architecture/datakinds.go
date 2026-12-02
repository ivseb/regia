package architecture

import (
	"regexp"
	"slices"
	"strings"

	"regia/internal/engine"
)

// Tipi di dati di un'applicazione (campo «Dati» del catalogo, verifica di usabilità G32): una scelta
// multipla guidata, non più testo libero. Il valore salvato in ext_application.data_classification
// è l'elenco delle chiavi italiane nell'ordine di DataKinds, separate da ", " (es. «personali,
// finanziari»): resta leggibile nelle condizioni dei processi («classificazione_dati: personali»),
// nei questionari e nelle policy DevSecOps. «nessuno» esclude gli altri.
//
// I valori scritti prima della scelta guidata (testo libero) li normalizza la migrazione 0175;
// quelli che non si riconoscono restano com'erano e si leggono per parole chiave (ParseDataKinds),
// finché qualcuno non li sceglie dal modulo.
const (
	DataPersonal    = "personali"
	DataSpecial     = "particolari" // art. 9 GDPR: salute, biometrici, genetici…
	DataJudicial    = "giudiziari"  // art. 10 GDPR
	DataFinancial   = "finanziari"
	DataCredentials = "credenziali"
	// DataCompanyOnly: i dati finanziari o le credenziali sono solo aziendali, non di persone
	// (conti dell'azienda, chiavi di servizio). Senza questa indicazione contano come personali
	// (quinta ondata: un'applicazione con soli dati di pagamento non sfugge più alla privacy).
	DataCompanyOnly = "aziendali"
	DataNone        = "nessuno"
)

// DataKinds sono le chiavi ammesse, nell'ordine in cui si salvano e si mostrano.
var DataKinds = []string{DataPersonal, DataSpecial, DataJudicial, DataFinancial, DataCredentials, DataCompanyOnly, DataNone}

// dataSynonyms: le parole accettate in ingresso (modulo, API, import CSV), in italiano e in inglese.
var dataSynonyms = map[string]string{
	"personali": DataPersonal, "personale": DataPersonal, "personal": DataPersonal, "pii": DataPersonal,
	"particolari": DataSpecial, "particolare": DataSpecial, "special": DataSpecial, "sanitari": DataSpecial, "health": DataSpecial, "biometrici": DataSpecial,
	"giudiziari": DataJudicial, "giudiziario": DataJudicial, "judicial": DataJudicial, "criminal": DataJudicial,
	"finanziari": DataFinancial, "finanziario": DataFinancial, "financial": DataFinancial,
	"credenziali": DataCredentials, "credentials": DataCredentials,
	"aziendali": DataCompanyOnly, "aziendale": DataCompanyOnly, "solo aziendali": DataCompanyOnly, "company": DataCompanyOnly, "company only": DataCompanyOnly, "business only": DataCompanyOnly,
	"nessuno": DataNone, "nessuna": DataNone, "none": DataNone,
	// Dati che non riguardano persone: pubblici, aggregati o anonimi.
	"pubblici": DataNone, "public": DataNone, "aggregati": DataNone, "aggregated": DataNone, "anonimi": DataNone, "anonymous": DataNone,
}

var dataSep = regexp.MustCompile(`[,|;/+]`)

// NormDataKinds valida e normalizza un valore in ingresso: "" svuota. Errore se una voce non è
// tra quelle ammesse o se «nessuno» è insieme ad altre.
func NormDataKinds(s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	seen := map[string]bool{}
	for _, part := range dataSep.Split(s, -1) {
		p := strings.ToLower(strings.TrimSpace(part))
		if p == "" {
			continue
		}
		k, ok := dataSynonyms[p]
		if !ok {
			return "", engine.InvalidParams("validation.architecture.data_kind", "data_classification", map[string]any{"value": strings.TrimSpace(part)},
				"%q non è un tipo di dati ammesso (personali, particolari, giudiziari, finanziari, credenziali, nessuno)", strings.TrimSpace(part))
		}
		seen[k] = true
	}
	if seen[DataNone] && len(seen) > 1 {
		return "", engine.InvalidCode("validation.architecture.data_none_alone", "data_classification", "«nessuno» non va insieme ad altri tipi di dati")
	}
	if seen[DataCompanyOnly] && !seen[DataFinancial] && !seen[DataCredentials] {
		return "", engine.InvalidCode("validation.architecture.data_company_only", "data_classification", "«aziendali» precisa i dati finanziari o le credenziali: scegline almeno uno")
	}
	return joinKinds(seen), nil
}

func joinKinds(seen map[string]bool) string {
	var out []string
	for _, k := range DataKinds {
		if seen[k] {
			out = append(out, k)
		}
	}
	return strings.Join(out, ", ")
}

// Parole chiave del testo libero di prima (le stesse della migrazione 0175).
var (
	kwNegPersonal = regexp.MustCompile(`(nessun|senza|non|no|none|not)[a-z]*\s+(dato\s+|dati\s+)?(personal|pii)`)
	kwSpecial     = regexp.MustCompile(`particolar|sanitar|salute|health|special|biometric|genetic`)
	kwJudicial    = regexp.MustCompile(`giudiziar|penal|criminal|judicial`)
	kwPersonal    = regexp.MustCompile(`personal|anagraf|(^|[^a-z])pii([^a-z]|$)`)
	kwFinancial   = regexp.MustCompile(`finanziar|financial|pagament|payment|bancar|iban|(^|[^a-z])pci([^a-z]|$)`)
	kwCredentials = regexp.MustCompile(`credenzial|credential|password|segret|secret`)
	kwNone        = regexp.MustCompile(`nessun|none|pubblic|public|aggregat|anonim|anonymous`)
)

// ParseDataKinds legge un valore salvato: le chiavi dei tipi di dati e se il valore è già nella
// forma guidata (false = testo libero di prima, letto per parole chiave, da rivedere).
func ParseDataKinds(s string) (kinds []string, guided bool) {
	if strings.TrimSpace(s) == "" {
		return []string{}, true
	}
	if norm, err := NormDataKinds(s); err == nil {
		return strings.Split(norm, ", "), norm == strings.TrimSpace(s)
	}
	t := strings.ToLower(s)
	neg := kwNegPersonal.MatchString(t)
	seen := map[string]bool{
		DataPersonal:    kwPersonal.MatchString(t) && !neg,
		DataSpecial:     kwSpecial.MatchString(t),
		DataJudicial:    kwJudicial.MatchString(t),
		DataFinancial:   kwFinancial.MatchString(t),
		DataCredentials: kwCredentials.MatchString(t),
	}
	if j := joinKinds(seen); j != "" {
		return strings.Split(j, ", "), false
	}
	if neg || kwNone.MatchString(t) {
		return []string{DataNone}, false
	}
	return []string{}, false
}

// HasPersonalData: tra i tipi ci sono dati personali (comuni, particolari o giudiziari). I dati
// finanziari e le credenziali riguardano di solito persone (carte e conti dei clienti, password
// degli utenti): contano come personali, salvo l'indicazione «aziendali» (solo dati
// dell'azienda, non di persone).
func HasPersonalData(kinds []string) bool {
	company := false
	for _, k := range kinds {
		if k == DataPersonal || k == DataSpecial || k == DataJudicial {
			return true
		}
		company = company || k == DataCompanyOnly
	}
	if company {
		return false
	}
	return slices.Contains(kinds, DataFinancial) || slices.Contains(kinds, DataCredentials)
}

// dataFacts: i valori del fatto «classificazione_dati» per una o più classificazioni salvate, uno per
// tipo di dati (la condizione «classificazione_dati: personali» vale anche per «personali,
// finanziari»). Un testo libero di prima resta anche com'è, per le condizioni scritte su quello.
func dataFacts(classes ...string) []any {
	out := []any{}
	seen := map[string]bool{}
	add := func(v string) {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, c := range classes {
		kinds, guided := ParseDataKinds(c)
		for _, k := range kinds {
			add(k)
		}
		if !guided {
			add(strings.TrimSpace(c))
		}
	}
	return out
}
