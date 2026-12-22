package auth

import (
	"time"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

// Le risposte dell'area accessi hanno forma fissa. I campi sono in ordine alfabetico della chiave JSON,
// lo stesso con cui una mappa verrebbe serializzata, così il testo prodotto non cambia.

// mfaRequiredBody è la risposta di login quando serve il secondo fattore.
type mfaRequiredBody struct {
	MFARequired bool `json:"mfa_required"`
	MFASetup    bool `json:"mfa_setup"`
}

type recoveryCodesBody struct {
	RecoveryCodes []string `json:"recovery_codes"`
}

// mfaConfirmedBody: la conferma dell'MFA dalla sfida di login restituisce anche il profilo.
type mfaConfirmedBody struct {
	Me            me       `json:"me"`
	RecoveryCodes []string `json:"recovery_codes"`
}

type resetInfoBody struct {
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
}

type modulesBody struct {
	Items []shared.ModuleState `json:"items"`
}

// oidcConfigBody: setup compare solo quando la prima configurazione guidata è disponibile.
type oidcConfigBody struct {
	Enabled       bool   `json:"enabled"`
	Name          string `json:"name"`
	PasswordLogin bool   `json:"password_login"`
	Setup         bool   `json:"setup,omitempty"`
}

// accountBody: tenant compare solo se l'account ha una appartenenza all'organizzazione attiva.
type accountBody struct {
	AccountID       string                `json:"account_id"`
	DisplayName     string                `json:"display_name"`
	Email           string                `json:"email"`
	HasPassword     bool                  `json:"has_password"`
	Identities      []auth.LinkedIdentity `json:"identities"`
	IsPlatformAdmin bool                  `json:"is_platform_admin"`
	LastLoginAt     *time.Time            `json:"last_login_at"`
	Method          string                `json:"method"`
	OIDCName        string                `json:"oidc_name"`
	PasswordLogin   bool                  `json:"password_login"`
	Tenant          *auth.Membership      `json:"tenant,omitempty"`
}

type tokenListBody struct {
	DefaultDays int             `json:"default_days"`
	Items       []auth.APIToken `json:"items"`
	MaxDays     int             `json:"max_days"`
	Scopes      []string        `json:"scopes"`
}

type tokenCreatedBody struct {
	Item  auth.APIToken `json:"item"`
	Token string        `json:"token"`
}
