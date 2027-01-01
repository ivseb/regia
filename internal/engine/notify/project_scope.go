package notify

import (
	"strings"

	"regia/internal/platform/i18n"
)

// Eventi di KindProject per il perimetro del progetto, a chi segue la richiesta: scope_asked (si chiede di togliere o
// aggiungere qualcosa), scope_approved, scope_rejected. Il payload porta i titoli già pronti da leggere.
const scopeEvent = "scope_"

func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.scope.asked": {It: "Nel progetto «{project}» si chiede di cambiare ciò che era approvato ({cr})",
			En: "Project “{project}” asks to change what was approved ({cr})"},
		"notify.scope.approved": {It: "Nel progetto «{project}» cambia ciò che era approvato ({cr})",
			En: "What was approved for project “{project}” changes ({cr})"},
		"notify.scope.rejected": {It: "Il progetto «{project}» resta com'era, la modifica {cr} è respinta. Chiedeva",
			En: "Project “{project}” stays as it was, change {cr} was rejected. It asked for"},
		"notify.scope.removed": {It: "si toglie {items}", En: "{items} removed"},
		"notify.scope.added":   {It: "si aggiunge {items}", En: "{items} added"},
	})
}

func describeScope(lang, event string, it Item) string {
	var parts []string
	for _, k := range []string{"removed", "added"} {
		if items := payloadStr(it, k); items != "" {
			parts = append(parts, i18n.T(lang, "notify.scope."+k, i18n.P{"items": items}))
		}
	}
	head := i18n.T(lang, "notify.scope."+strings.TrimPrefix(event, scopeEvent), i18n.P{"project": payloadStr(it, "project"), "cr": payloadStr(it, "change_request")})
	return head + ": " + strings.Join(parts, ", ")
}
