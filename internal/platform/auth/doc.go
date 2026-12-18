// Package auth gestisce login con password e con OIDC (oidc.go), sessioni, token API
// personali (tokens.go), secondo fattore TOTP (mfa.go) e principal della richiesta. SAML arriverà dopo.
//
// Non contiene regole di dominio e non importa il nucleo, i moduli né internal/api.
package auth
