package rbac

import (
	"slices"
	"strings"
)

// ExternalReviewerKey è la chiave del ruolo di sistema del revisore esterno: sola lettura su tutta
// l'organizzazione, con scadenza obbligatoria, mai firmatario (non è un ruolo sugli oggetti).
const ExternalReviewerKey = "external_reviewer"

// ExternalReviewerMaxDays è la durata massima dell'incarico del revisore esterno.
const ExternalReviewerMaxDays = 90

// ReadOnlyPermissions sono i permessi di sola lettura del catalogo: quelli che finiscono in «.read» o
// «.view». Il registro di audit resta fuori: il revisore esterno esamina gli oggetti, non le azioni delle
// persone dell'organizzazione.
func ReadOnlyPermissions() []string {
	out := []string{}
	for _, p := range assignable() {
		if p == AuditRead {
			continue
		}
		if strings.HasSuffix(p, ".read") || strings.HasSuffix(p, ".view") {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// emergencyAllowed: i permessi che possono stare in un ruolo d'emergenza; il resto è amministrazione,
// configurazione, gestione degli accessi o scrittura di dati di governo.
func emergencyAllowed(p string) bool {
	switch p {
	case ElementRead, ElementWrite, CommentWrite:
		return true
	}
	return strings.HasSuffix(p, ".read") && p != AuditRead
}

// EmergencyEligible dice se un ruolo con quei permessi può essere marcato «accesso d'emergenza»: solo
// lettura e lavoro sugli elementi, nessun potere d'amministrazione o di configurazione.
func EmergencyEligible(perms []string) bool {
	if len(perms) == 0 {
		return false
	}
	for _, p := range perms {
		if !emergencyAllowed(p) {
			return false
		}
	}
	return true
}
