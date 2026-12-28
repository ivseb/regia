package rbac

// companyPermissions: i permessi che, dati su tutta l'organizzazione, dicono che la persona per lavoro guarda tutta
// l'azienda: soldi, portafoglio, rischi e controlli, verifica. Leggere tutti gli elementi non basta, perché lo può
// fare quasi chiunque; nemmeno le letture dei singoli registri (ModuleReads), che molti ruoli hanno per consultare.
var companyPermissions = []string{
	TenantAdmin,
	FinanceRead, FinanceWrite,
	PortfolioAdmin, ProjectsPlan,
	RiskAdmin, IncidentManage, ContinuityWrite, ContinuityApprove, ContinuityAdmin,
	GRCRead, GRCAdmin, GRCAudit, PrivacyRead, PrivacyWrite, AccessReview,
	AuditRead,
}

// WatchesCompany dice se chi ha questi permessi sull'organizzazione lavora sull'azienda intera e non su una sua parte.
// Serve a proporre le scelte giuste, non a concedere letture.
func WatchesCompany(perms []string) bool {
	for _, p := range companyPermissions {
		if Has(perms, p) {
			return true
		}
	}
	return false
}
