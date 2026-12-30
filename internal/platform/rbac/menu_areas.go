package rbac

import (
	"slices"
	"strings"
)

// Aree del menu. Un permesso dice che cosa si può aprire; l'area dice su che cosa si lavora: il menu mostra solo la
// seconda, il resto si raggiunge dalla ricerca o con «Mostra tutto il menu». Non è un controllo d'accesso: quello
// resta ai permessi.
const (
	AreaDemand       = "demand"
	AreaProjects     = "projects"
	AreaDelivery     = "delivery" // board, backlog, il mio lavoro
	AreaTesting      = "testing"
	AreaReleases     = "releases"
	AreaGRC          = "grc"
	AreaDevsecops    = "devsecops"
	AreaArchitecture = "architecture"
	AreaDocuments    = "documents"
)

// MenuAreas sono le aree che un'organizzazione può dare a un ruolo, nell'ordine del menu.
var MenuAreas = []string{AreaDemand, AreaProjects, AreaDelivery, AreaTesting, AreaReleases, AreaGRC, AreaDevsecops, AreaDocuments, AreaArchitecture}

// commonAreas riguardano chiunque lavori nell'organizzazione: chiunque può chiedere qualcosa, seguirla e leggerne i documenti.
var commonAreas = []string{AreaDemand, AreaProjects, AreaDocuments}

// teamAreas sono le aree di chi sta in un team o ne guida uno.
var teamAreas = []string{AreaDelivery, AreaTesting, AreaReleases, AreaDevsecops, AreaArchitecture}

// workAreas: il permesso che fa lavorare in un'area. La chiave è il permesso intero o il suo primo pezzo.
var workAreas = map[string][]string{
	FinanceWrite:    {AreaDemand, AreaProjects},
	PortfolioAdmin:  {AreaDemand, AreaProjects},
	DemandCampaigns: {AreaDemand},
	ArchWrite:       {AreaArchitecture},
	ReleaseManage:   {AreaReleases, AreaDevsecops, AreaArchitecture},
	AccessReview:    {AreaGRC},
	"projects":      {AreaProjects, AreaDelivery},
	"testing":       {AreaTesting},
	"risk":          {AreaGRC},
	"incident":      {AreaGRC},
	"grc":           {AreaGRC},
	"privacy":       {AreaGRC},
	"continuity":    {AreaGRC, AreaArchitecture},
	"devsecops":     {AreaDevsecops, AreaReleases, AreaArchitecture},
}

// readAreas: dove si guarda soltanto. Conta per i ruoli che non lavorano in nessuna area (chi verifica dall'esterno):
// negli altri la lettura accompagna il lavoro e da sola non aggiunge un'area al menu.
var readAreas = map[string][]string{
	"risk": {AreaGRC}, "incident": {AreaGRC}, "provider": {AreaGRC}, "grc": {AreaGRC}, "privacy": {AreaGRC},
	"vuln": {AreaDevsecops}, "release": {AreaDevsecops},
}

// objectRoleAreas: i ruoli che si hanno su un oggetto non portano permessi, ma dicono di che cosa ci si occupa.
var objectRoleAreas = map[string][]string{
	"project_manager": {AreaDelivery, AreaReleases}, "project_pmo": {AreaDelivery}, "program_manager": {AreaDelivery}, "area_pm": {AreaDelivery},
	"team_lead":         teamAreas,
	"application_owner": teamAreas, "operations_owner": teamAreas, "operations_manager": teamAreas, "it_contact": teamAreas, "technical_analyst": teamAreas,
	"change_manager": {AreaReleases, AreaDevsecops},
	"risk_owner":     {AreaGRC}, "risk_committee": {AreaGRC}, "control_owner": {AreaGRC}, "requirement_owner": {AreaGRC},
	"requirement_verifier": {AreaGRC}, "provider_owner": {AreaGRC}, "incident_lead": {AreaGRC}, "incident_team": {AreaGRC},
	"grc_reviewer": {AreaGRC}, "compliance": {AreaGRC}, "evidence_collector": {AreaGRC},
	"security_test_owner": {AreaDevsecops}, "security_tester": {AreaDevsecops},
}

// bodyAreas: gli organi che per decidere guardano un'altra area. Il comitato rischi non c'è: decide dalle sedute, e i
// registri li apre chi ha un ruolo sui rischi.
var bodyAreas = map[string][]string{
	"architecture_board": {AreaArchitecture},
	"cab":                {AreaReleases}, "cab_emergency": {AreaReleases},
}

// implicitRoles arrivano dall'organigramma, senza che nessuno li assegni.
var implicitRoles = []string{"contributor", "company_member", "unit_manager"}

// MenuRole è un ruolo che la persona ha, con ciò che serve a dire quali aree la riguardano.
type MenuRole struct {
	Key         string
	Permissions []string
	// Areas è la scelta dell'organizzazione; nil = la proposta di Regia (RoleMenuAreas).
	Areas []string
	// Object: il ruolo è su un oggetto solo (una richiesta, un'applicazione, un rischio).
	Object bool
}

// MenuPerson è ciò che si sa di una persona per comporre il suo menu.
type MenuPerson struct {
	Roles []MenuRole
	// Team: fa parte di un team o guida un'unità che ne ha.
	Team      bool
	BodyKinds []string
	// OwnsRisks: ha rischi o incidenti suoi, anche senza un ruolo in quell'area.
	OwnsRisks bool
	// Everything: chi amministra; nessuna area è fuori dal suo lavoro.
	Everything bool
}

// RoleMenuAreas è la proposta di Regia per un ruolo, oltre alle aree di tutti.
func RoleMenuAreas(key string, perms []string, object bool) []string {
	if object {
		return ordered(objectRoleAreas[key])
	}
	if slices.Contains(perms, All) || slices.Contains(perms, TenantAdmin) || slices.Contains(perms, AuditRead) {
		return slices.Clone(MenuAreas)
	}
	var work, read []string
	for _, p := range perms {
		prefix, action, _ := strings.Cut(p, ".")
		if areas, ok := workAreas[p]; ok {
			work = append(work, areas...)
			continue
		}
		if action == "read" {
			read = append(read, readAreas[prefix]...)
			continue
		}
		work = append(work, workAreas[prefix]...)
	}
	// Creare e modificare elementi è di chiunque scriva una richiesta: da solo non porta sulle board, dove si arriva
	// con un team, un progetto o un'applicazione propri.
	if len(work) == 0 && !slices.Contains(perms, ElementWrite) {
		work = read
	}
	return ordered(append(work, commonAreas...))
}

// MenuAreasOf mette insieme le aree che riguardano una persona.
func MenuAreasOf(p MenuPerson) []string {
	if p.Everything {
		return slices.Clone(MenuAreas)
	}
	var out []string
	chosen := false
	for _, r := range p.Roles {
		if r.Areas != nil {
			chosen = chosen || !r.Object
			out = append(out, r.Areas...)
			continue
		}
		// Li ha chiunque stia in un'unità o la guidi: se contassero, la scelta fatta su un ruolo non toglierebbe mai niente.
		if slices.Contains(implicitRoles, r.Key) {
			continue
		}
		out = append(out, RoleMenuAreas(r.Key, r.Permissions, r.Object)...)
	}
	// Le aree di tutti, salvo che l'organizzazione abbia scelto per uno dei suoi ruoli.
	if !chosen {
		out = append(out, commonAreas...)
	}
	if p.Team {
		out = append(out, teamAreas...)
	}
	for _, k := range p.BodyKinds {
		out = append(out, bodyAreas[k]...)
		out = append(out, AreaDemand) // «Organi e sedute» sta lì
	}
	if p.OwnsRisks {
		out = append(out, AreaGRC)
	}
	return ordered(out)
}

// ordered toglie i doppioni e mette le aree nell'ordine del menu.
func ordered(areas []string) []string {
	out := []string{}
	for _, a := range MenuAreas {
		if slices.Contains(areas, a) {
			out = append(out, a)
		}
	}
	return out
}
