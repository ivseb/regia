package approval

// Record del registro di audit delle politiche: nel registro entrano con queste chiavi.

// policyRulesAudit sono nome e regole di una versione della politica.
type policyRulesAudit struct {
	Name  string `json:"name"`
	Rules Policy `json:"rules"`
}

// policyUpdateAudit è la modifica di una politica esistente.
type policyUpdateAudit struct {
	Stage         string            `json:"stage"`
	Type          string            `json:"type"`
	VersionBefore int               `json:"version_before"`
	Version       int               `json:"version"`
	Before        *policyRulesAudit `json:"before"`
	After         *policyRulesAudit `json:"after"`
}

// policyCreateAudit è la creazione della politica di una fase: prima non c'era niente (before nullo).
type policyCreateAudit struct {
	Stage   string            `json:"stage"`
	Version int               `json:"version"`
	Before  *policyRulesAudit `json:"before"`
	After   *policyRulesAudit `json:"after"`
}

// Carichi di notifiche, storia e registro di solleciti e scadenze.

type reminderNotice struct {
	Event     string `json:"event"`
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
}

type requestStage struct {
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
}

type remindAudit struct {
	ElementID string `json:"element_id"`
	Stage     string `json:"stage"`
}

type overdueNotice struct {
	Event     string `json:"event"`
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
	Due       string `json:"due"`
}

type escalationNotice struct {
	Event     string `json:"event"`
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
	Due       string `json:"due"`
	Waiting   string `json:"waiting"`
}

type overdueActivity struct {
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
	Due       string `json:"due"`
}

// Carichi della riassegnazione di un passo.

type reassignNotice struct {
	RequestID  string `json:"request_id"`
	Stage      string `json:"stage"`
	Reassigned bool   `json:"reassigned"`
}

type reassignActivity struct {
	StepID string `json:"step_id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason"`
}

// reassignBefore è chi decideva il passo prima: i campi nulli restano nel registro come null.
type reassignBefore struct {
	Approver string  `json:"approver"`
	MemberID *string `json:"member_id"`
	BodyID   *string `json:"body_id"`
	RoleKey  *string `json:"role_key"`
	Pool     bool    `json:"pool"`
}

type reassignAfter struct {
	Approver string `json:"approver"`
	MemberID string `json:"member_id"`
}

type reassignAudit struct {
	RequestID string         `json:"request_id"`
	ElementID *string        `json:"element_id"`
	Reason    string         `json:"reason"`
	Active    bool           `json:"active"`
	Before    reassignBefore `json:"before"`
	After     reassignAfter  `json:"after"`
}

// Carichi del registro per le sostituzioni (solo identificativi e date).

type delegationAudit struct {
	FromMemberID string `json:"from_member_id"`
	ToMemberID   string `json:"to_member_id"`
	Scope        string `json:"scope"`
	ValidFrom    string `json:"valid_from"`
	ValidTo      string `json:"valid_to"`
	FromDate     string `json:"from_date"`
	ToDate       string `json:"to_date"`
}

// delegationRevokeAudit aggiunge lo stato che la sostituzione aveva prima della revoca.
type delegationRevokeAudit struct {
	delegationAudit
	Was string `json:"was"`
}

// Carichi di storia e registro per le condizioni.

type conditionActivity struct {
	RequestID string `json:"request_id"`
	Condition string `json:"condition"`
	Note      string `json:"note"`
}

type conditionAudit struct {
	RequestID string `json:"request_id"`
	ElementID string `json:"element_id"`
	Note      string `json:"note"`
}
