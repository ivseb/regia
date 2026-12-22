package access

import "time"

// Le strutture di questo file sono i dati scritti nel registro (audit) e negli avvisi: le chiavi e i
// valori sono quelli letti da chi controlla e dai testi degli avvisi, quindi non si cambiano alla leggera.

type campaignCreatedPayload struct {
	Kind string `json:"kind"`
}

type campaignDeletedPayload struct {
	Number int `json:"number"`
}

// itemsDecidedPayload è il registro di una decisione. Outcomes conta le voci per esito: le chiavi sono i
// codici d'esito, quindi una mappa.
type itemsDecidedPayload struct {
	Decision string         `json:"decision"`
	Items    int            `json:"items"`
	Outcomes map[string]int `json:"outcomes"`
}

// itemsOutcomePayload è il registro di un'applicazione o di una chiusura manuale delle revoche.
type itemsOutcomePayload struct {
	Items    int            `json:"items"`
	Outcomes map[string]int `json:"outcomes"`
}

type itemsReassignedPayload struct {
	Items    int    `json:"items"`
	Reviewer string `json:"reviewer"`
}

type campaignLaunchedPayload struct {
	Items     int `json:"items"`
	Reviewers int `json:"reviewers"`
}

type campaignClosedPayload struct {
	AutoDecided int            `json:"auto_decided"`
	Undecided   string         `json:"undecided"`
	Outcomes    map[string]int `json:"outcomes"`
}

type unitAssignmentRevokedPayload struct {
	UnitID    *string `json:"unit_id"`
	ElementID *string `json:"element_id"`
	Reason    string  `json:"reason"`
	Via       string  `json:"via"`
	Item      string  `json:"item"`
}

type accountsImportedPayload struct {
	Import string       `json:"import"`
	Source string       `json:"source"`
	Mode   string       `json:"mode"`
	Counts ImportCounts `json:"counts"`
}

type accessExpiredRolePayload struct {
	Assignment string  `json:"assignment"`
	Member     *string `json:"member"`
	Group      *string `json:"group"`
}

type accessExpiredGroupPayload struct {
	Member string `json:"member"`
}

// campaignNotice è l'avviso di un evento della campagna; la scadenza c'è solo se la campagna ne ha una.
type campaignNotice struct {
	Event      string  `json:"event"`
	CampaignID string  `json:"campaign_id"`
	Number     int     `json:"number"`
	Title      string  `json:"title"`
	Count      int     `json:"count"`
	Due        *string `json:"due,omitempty"`
}

// roleExpiredNotice avvisa chi aveva impostato la scadenza di un ruolo; member_id manca se il ruolo era di un gruppo.
type roleExpiredNotice struct {
	Event    string  `json:"event"`
	What     string  `json:"what"`
	Member   string  `json:"member"`
	Role     string  `json:"role"`
	MemberID *string `json:"member_id,omitempty"`
}

type groupExpiredNotice struct {
	Event    string `json:"event"`
	What     string `json:"what"`
	Member   string `json:"member"`
	Group    string `json:"group"`
	MemberID string `json:"member_id"`
}

type expirySoonNotice struct {
	Event    string `json:"event"`
	What     string `json:"what"`
	Member   string `json:"member"`
	MemberID string `json:"member_id"`
	Role     string `json:"role"`
	Group    string `json:"group"`
	At       string `json:"at"`
}

// Le fotografie delle voci (colonna snapshot): una struttura per tipo di voce, con le chiavi che leggono la
// pagina della campagna e l'esportazione.

type roleSnapshot struct {
	Email       string     `json:"email"`
	MemberType  string     `json:"member_type"`
	Origin      string     `json:"origin"`
	Status      string     `json:"status"`
	LastLoginAt *time.Time `json:"last_login_at"`
	Dormant     bool       `json:"dormant"`
	Permissions []string   `json:"permissions"`
	Admin       bool       `json:"admin"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

type groupSnapshot struct {
	Email       string     `json:"email"`
	MemberType  string     `json:"member_type"`
	Origin      string     `json:"origin"`
	Status      string     `json:"status"`
	LastLoginAt *time.Time `json:"last_login_at"`
	Dormant     bool       `json:"dormant"`
	IdPManaged  bool       `json:"idp_managed"`
	Roles       []string   `json:"roles"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

type groupRoleSnapshot struct {
	Permissions []string   `json:"permissions"`
	Admin       bool       `json:"admin"`
	SystemGroup bool       `json:"system_group"`
	Members     int64      `json:"members"`
	IdPManaged  bool       `json:"idp_managed"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

type membershipSnapshot struct {
	Email            string     `json:"email"`
	MemberType       string     `json:"member_type"`
	Origin           string     `json:"origin"`
	Status           string     `json:"status"`
	LastLoginAt      *time.Time `json:"last_login_at"`
	Dormant          bool       `json:"dormant"`
	AccessUntil      *time.Time `json:"access_until"`
	StakeholderRoles int64      `json:"stakeholder_roles"`
}

type appRoleSnapshot struct {
	AccountKey     string     `json:"account_key"`
	Email          string     `json:"email"`
	DisplayName    string     `json:"display_name"`
	Privileged     bool       `json:"privileged"`
	LastLoginAt    *time.Time `json:"last_login_at"`
	Dormant        bool       `json:"dormant"`
	MemberStatus   string     `json:"member_status"`
	MemberName     *string    `json:"member_name"`
	ApplicationKey string     `json:"application_key"`
	Application    string     `json:"application"`
	Roles          []string   `json:"roles"`
}

type unitAssignmentSnapshot struct {
	Scope       string     `json:"scope"`
	HolderKind  string     `json:"holder_kind"`
	UnitID      *string    `json:"unit_id"`
	ElementID   *string    `json:"element_id"`
	Origin      string     `json:"origin"`
	Reason      string     `json:"reason"`
	ExpiresAt   *time.Time `json:"expires_at"`
	Permissions []string   `json:"permissions"`
	Admin       bool       `json:"admin"`
}
