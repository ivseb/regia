package rbac

// Campagne di raccolta delle richieste. Prima le gestiva solo chi governa il portafoglio, ma il periodo in cui si
// propongono le richieste lo decide chi segue la domanda, che spesso è un'altra persona.
const (
	// DemandCampaigns: creare, aprire e chiudere le campagne, con fasi, scadenze, inviti e regole.
	DemandCampaigns = "demand.campaigns"
	// CampaignManagerRole è il ruolo di sistema che porta il permesso; nasce assegnato al gruppo «Demand management».
	CampaignManagerRole = "campaign_manager"
)

func init() {
	Known = append(Known, DemandCampaigns)
	SystemRoles = append(SystemRoles,
		SystemRole{CampaignManagerRole, "Gestore delle campagne", []string{ElementRead, CommentWrite, DemandCampaigns}},
	)
	permissionInfo[DemandCampaigns] = PermissionInfo{Name: "Gestire le campagne delle richieste", Area: "Lavoro",
		Description: "Crea, apre e chiude le campagne con cui si raccolgono le richieste di un anno: fasi con le date, scadenze, inviti e regole della campagna."}
	Implied[PortfolioAdmin] = append(Implied[PortfolioAdmin], DemandCampaigns)
}
