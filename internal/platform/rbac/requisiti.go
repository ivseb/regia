package rbac

// Permesso dei requisiti (configurazione delegata, terza ondata). Prima la configurazione dei
// requisiti stava sotto process.admin: chi ha process.admin continua ad averlo (Implied).
const (
	// RequirementsAdmin: cataloghi dei requisiti, baseline, impostazioni e politica delle deroghe.
	RequirementsAdmin = "requirements.admin"
)

func init() {
	Known = append(Known, RequirementsAdmin)
	permissionInfo[RequirementsAdmin] = PermissionInfo{Name: "Configurare i requisiti", Area: "Requisiti",
		Description: "Modifica e pubblica i cataloghi dei requisiti e le baseline, e decide la politica delle deroghe (livelli di rischio, durata, chi approva)."}
	SystemRoles = append(SystemRoles,
		SystemRole{"requirements_admin", "Responsabile dei requisiti", []string{ElementRead, CommentWrite, RequirementsAdmin}},
	)
	Implied[ProcessAdmin] = append(Implied[ProcessAdmin], RequirementsAdmin)
}
