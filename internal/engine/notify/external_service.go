package notify

import "regia/internal/platform/i18n"

// KindExternalService: un servizio esterno da descrivere o da sistemare (internal/modules/externals). Eventi nel payload:
// asked, qualcuno chiede di farlo; settled, a ciò che avevi chiesto non manca più niente. Non è legata a un elemento: apre
// il servizio (service_id).
const KindExternalService = "external_service"

func init() {
	Kinds = append(Kinds, KindExternalService)
	i18n.Register(map[string]i18n.Msg{
		"notify.external_service":         {It: "Novità su un servizio esterno: {name}", En: "News on an external service: {name}"},
		"notify.external_service.asked":   {It: "{by} ti chiede di occuparti del servizio esterno «{name}»", En: "{by} asks you to take care of the external service “{name}”"},
		"notify.external_service.settled": {It: "Al servizio esterno «{name}» non manca più niente", En: "Nothing is missing any more for the external service “{name}”"},
	})
}

// ExternalServiceLink è la pagina che apre l'avviso.
func ExternalServiceLink(payload map[string]any) string {
	id, _ := payload["service_id"].(string)
	return "/external-services/" + id
}
