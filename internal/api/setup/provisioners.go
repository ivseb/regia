package setup

import (
	"regexp"

	"regia/internal/modules/report"
	"regia/internal/platform/tenant"
)

// CurrencyRe verifica che il codice valuta abbia tre lettere maiuscole ASCII senza accertare che la valuta esista.
var CurrencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// Provisioners sono le configurazioni iniziali dei moduli di un tenant nuovo: un punto solo,
// usato dal comando «regia tenant create» e dall'interfaccia.
func Provisioners() []tenant.Provisioner {
	out := make([]tenant.Provisioner, 0, 10)
	for _, p := range setupProvisioners() {
		out = append(out, p)
	}
	// Indicatori: il pacchetto di partenza.
	out = append(out, report.ProvisionIndicators)
	return out
}
