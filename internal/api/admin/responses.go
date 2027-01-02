package admin

import (
	"time"

	"regia/internal/modules/identityrules"
	"regia/internal/platform/admin"
	"regia/internal/platform/rbac"
	"regia/internal/platform/separation"
)

// LinkJSON è un link monouso come lo vede l'interfaccia: URL c'è solo se è configurato l'indirizzo base.
type LinkJSON struct {
	Kind      string    `json:"kind"`
	Path      string    `json:"path"`
	ExpiresAt time.Time `json:"expires_at"`
	URL       string    `json:"url,omitempty"`
}

// createdID è la risposta di una creazione.
type createdID struct {
	ID string `json:"id"`
}

type membersResponse struct {
	Items          []admin.Member `json:"items"`
	More           bool           `json:"more"` // ce ne sono oltre quelle date: l'elenco è tagliato
	Me             string         `json:"me"`
	SSOOnly        bool           `json:"sso_only"`
	EmailAvailable bool           `json:"email_available"`
}

type memberCreatedResponse struct {
	MemberID   string    `json:"member_id"`
	NewAccount bool      `json:"new_account"`
	Link       *LinkJSON `json:"link"`
	Emailed    bool      `json:"emailed"`
}

type linkResponse struct {
	Link    *LinkJSON `json:"link"`
	Emailed bool      `json:"emailed"`
}

type rolesResponse struct {
	Items       []admin.Role          `json:"items"`
	Permissions []rbac.PermissionInfo `json:"permissions"`
}

type assignedResponse struct {
	ID       string               `json:"id"`
	Warnings []separation.Warning `json:"warnings"`
}

type groupsResponse struct {
	Items []admin.Group `json:"items"`
}

type stakeholderRolesResponse struct {
	Items     []admin.StakeholderRole `json:"items"`
	BodyKinds []string                `json:"body_kinds"`
}

type securityResponse struct {
	Security       *admin.Security `json:"security"`
	SessionsClosed int64           `json:"sessions_closed"`
}

type oidcInfo struct {
	Enabled bool   `json:"enabled"`
	Name    string `json:"name"`
}

type idpResponse struct {
	Settings        admin.IdPSettings `json:"settings"`
	Groups          []admin.IdPGroup  `json:"groups"`
	SCIMTokens      []admin.SCIMToken `json:"scim_tokens"`
	SCIMActive      bool              `json:"scim_active"`
	SCIMBaseURL     string            `json:"scim_base_url"`
	OIDC            oidcInfo          `json:"oidc"`
	AllMembersRoles []string          `json:"all_members_roles"`
	OnlyViewer      int               `json:"only_viewer"`
}

type scimTokenResponse struct {
	Token string           `json:"token"`
	Item  *admin.SCIMToken `json:"item"`
}

type idpRulesResponse struct {
	Items []identityrules.Rule       `json:"items"`
	Roles []identityrules.RoleOption `json:"roles"`
}

type unplacedResponse struct {
	Items []identityrules.Unplaced `json:"items"`
}

type simulablePeopleResponse struct {
	Items []simulatePerson `json:"items"`
}

// groupsTestResponse porta l'ultima prova dell'accesso aziendale; nullo se non ce n'è una recente.
type groupsTestResponse struct {
	Test *admin.GroupsTest `json:"test"`
}
