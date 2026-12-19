package i18n

// Nomi dei ruoli «Gestore …» delle aree di configurazione (rbac.ConfigManagerRoles).
func init() {
	for it, en := range map[string]string{
		"Gestore processi":                            "Process manager",
		"Gestore valutazioni":                         "Assessment manager",
		"Gestore requisiti":                           "Requirements manager",
		"Gestore DevSecOps":                           "DevSecOps manager",
		"Gestore approvazioni":                        "Approvals manager",
		"Gestore portale":                             "Portal manager",
		"Gestore organi di governance":                "Governance bodies manager",
		"Gestore organizzazione":                      "Organization manager",
		"Gestore conformità":                          "Compliance manager",
		"Gestore rischi":                              "Risk manager",
		"Gestore continuità":                          "Continuity manager",
		"Gestore documenti":                           "Documents manager",
		"Gestore di un processo":                      "Manager of one process",
		"Gestore di un modello o tipo di valutazione": "Manager of one assessment template or type",
		"Gestore di un catalogo dei requisiti":        "Manager of one requirements catalog",
		"Gestore di un iter di approvazione":          "Manager of one approval workflow",
		"Gestore di una voce del portale":             "Manager of one portal entry",
		"Gestore di un organo di governance":          "Manager of one governance body",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
