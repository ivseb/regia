package admin

import "regia/internal/platform/i18n"

func init() {
	i18n.Register(map[string]i18n.Msg{
		"validation.role.organization_scope": {
			It: "Scegli un ruolo assegnabile su tutta l’organizzazione.",
			En: "Choose a role that can be assigned across the organization.",
		},
	})
}
