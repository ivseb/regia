// Package scim serve il provisioning SCIM 2.0 sotto /scim/v2 (Users, Groups e le descrizioni del servizio) per
// l'IdP dell'organizzazione. Non c'è sessione: ogni richiesta porta un token dell'organizzazione,
// controllato da scimAuth, e la rotta non passa dal controllo dei permessi delle persone. Le
// operazioni sono in internal/platform/admin.
package scim
