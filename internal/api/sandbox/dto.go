package sandbox

import "regia/internal/modules/sandbox"

type createInput struct {
	Sample bool `json:"sample"`
}

type createdResponse struct {
	TenantID string `json:"tenant_id"`
	Slug     string `json:"slug"`
}

type recreatedResponse struct {
	Objects int `json:"objects"`
}

type promoteInput struct {
	Items []sandboxPick `json:"items"`
}

type promoteResponse struct {
	Promoted []sandbox.Item `json:"promoted"`
}

type historyResponse struct {
	Items []sandbox.Promotion `json:"items"`
}

// promotedItem è la voce dello storico e del registro per ogni oggetto promosso.
type promotedItem struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Name   string `json:"name"`
	Change string `json:"change"`
}

// Dati registrati nel registro d'audit: le due organizzazioni vedono ciascuna la propria controparte.

type createMainAudit struct {
	SandboxTenantID string `json:"sandbox_tenant_id"`
	Sample          bool   `json:"sample"`
	Objects         int    `json:"objects"`
}

type createSandboxAudit struct {
	MainTenantID string `json:"main_tenant_id"`
	Sample       bool   `json:"sample"`
}

type recreateMainAudit struct {
	SandboxTenantID string `json:"sandbox_tenant_id"`
	Objects         int    `json:"objects"`
}

type recreateSandboxAudit struct {
	MainTenantID string `json:"main_tenant_id"`
}

type promoteMainAudit struct {
	SandboxTenantID string         `json:"sandbox_tenant_id"`
	Items           []promotedItem `json:"items"`
}

type promoteSandboxAudit struct {
	MainTenantID string         `json:"main_tenant_id"`
	Items        []promotedItem `json:"items"`
}
