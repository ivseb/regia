package i18n

// Nome e spiegazione del permesso «Ordinare il backlog» (rbac/rbac.go, rbac/catalog.go) e del compito d'unità che lo dà.
func init() {
	for it, en := range map[string]string{
		"Ordinamento del backlog": "Backlog ordering",
		"Ordinare il backlog":     "Order the backlog",
		"Cambia l'ordine degli elementi nel backlog dei team, senza pianificarli negli sprint né modificarli.": "Changes the order of items in the teams' backlog, without planning them into sprints or editing them.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
