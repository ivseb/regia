package setup

import (
	"regexp"

	"regia/internal/modules/report"
	"regia/internal/platform/tenant"
)

// CurrencyRe verifica che il codice valuta abbia tre lettere maiuscole ASCII senza accertare che la valuta esista.
var CurrencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// BaseProvisioners sono le configurazioni iniziali di un'organizzazione creata dall'interfaccia: tipi, percorsi e
// impostazioni, senza gruppi, uffici né comitati. Quelli arrivano con la scelta di «Inizia da qui», perché non ogni
// organizzazione li ha.
func BaseProvisioners() []tenant.Provisioner { return provisionersOf(baseProvisioners()) }

// Provisioners sono le configurazioni iniziali con anche la struttura di partenza: le usa il comando «regia tenant create».
func Provisioners() []tenant.Provisioner { return provisionersOf(fullProvisioners()) }

func provisionersOf(steps []provisionFn) []tenant.Provisioner {
	out := make([]tenant.Provisioner, 0, len(steps)+1)
	for _, p := range steps {
		out = append(out, p)
	}
	// Indicatori: il pacchetto di partenza.
	return append(out, report.ProvisionIndicators)
}
