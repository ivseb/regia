package devsecops

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/requirements"
)

// GateLinkTabs: le schede della pagina dell'elemento che i link del gate possono chiedere, per tipo di
// elemento. Un motivo del gate porta alla pagina dove si risolve la cosa: se la scheda chiesta non
// esiste per quel tipo, la pagina si apre su un'altra senza dire niente (verifica R3). Per questo ogni
// link passa da elementLinkOf, che tace la scheda quando il tipo non la ha. La tabella va tenuta
// uguale a tabsFor di web/src/pages/ElementPage.tsx: lo controlla web/test/gate-link.test.ts.
var GateLinkTabs = map[string][]string{
	"application":      {"gate", "produzione", "sintesi"},
	"business_request": {"gate", "requisiti", "piano", "stato"},
	"impact":           {"requisiti"},
	"change":           {"gate", "dettagli"},
	"security_test":    {"dettagli"},
	"requirement":      {"dettagli"},
}

// elementLinkOf è il link a un elemento di quel tipo, sulla scheda indicata se il tipo ce l'ha;
// altrimenti sulla scheda che la pagina apre da sola.
func (s *Service) elementLinkOf(typeKey, key, tab string) string {
	if tab != "" && !slices.Contains(GateLinkTabs[typeKey], tab) {
		tab = ""
	}
	return s.elementLink(key, tab)
}

// requisitiLink porta ai requisiti di un impatto: sulla scheda «Requisiti» della richiesta se è una richiesta
// (lì si valutano e si derogano), altrimenti su quella dell'impatto (una richiesta gestita come progetto non ha la scheda). Il work package
// di un progetto non ha la scheda: lì si va al primo requisito che manca (missing).
func (s *Service) requisitiLink(ctx context.Context, tx pgx.Tx, requestKey, impactKey string, missing []requirements.MissingItem) string {
	var typeKey string
	err := tx.QueryRow(ctx, `select t.key from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id where e.id = element_ref_id($1)`, requestKey).Scan(&typeKey)
	if err == nil && typeKey == "business_request" {
		return s.elementLinkOf("business_request", requestKey, "requisiti")
	}
	err = tx.QueryRow(ctx, `select t.key from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id where e.id = element_ref_id($1)`, impactKey).Scan(&typeKey)
	if err == nil && typeKey != "impact" && len(missing) > 0 {
		return s.elementLinkOf("requirement", missing[0].Key, "dettagli")
	}
	return s.elementLinkOf("impact", impactKey, "requisiti")
}
