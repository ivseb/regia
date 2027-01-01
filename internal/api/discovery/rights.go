package discovery

import (
	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/clip"
)

func managesDiscovery(access string) bool { return access == "owner" || access == "admin" }

func publishesDiscovery(access string) bool { return managesDiscovery(access) || access == "publish" }

func editsDiscovery(access string) bool { return publishesDiscovery(access) || access == "edit" }

// Le conferme e i vincoli sulla singola fonte si controllano quando si legge la versione corrente.
func requiredAccess(action string) func(string) bool {
	switch action {
	case "archive", "restore", "invite", "revoke", "assistant":
		return managesDiscovery
	case "publish", "transfer", "project":
		return publishesDiscovery
	default:
		return editsDiscovery
	}
}

// require distingue ciò che si può fare con l'incarico da ciò che richiede un intervento d'ufficio.
// Un invito a leggere, per esempio, non basta ad archiviare.
func (e *discoveryEnv) require(tx pgx.Tx, h discoveryHead, allows func(string) bool) error {
	if !allows(h.Access) {
		return engine.ErrForbidden
	}
	if h.Access != "admin" {
		return nil
	}
	if !h.Outside {
		access, err := dsc.Invitation(e.ctx, tx, h.ID)
		if err != nil || allows(access) {
			return err
		}
	}
	return e.override(tx, h)
}

// override conserva il motivo per la sola sessione che l'ha indicato. Senza sessione vale per la singola azione.
func (e *discoveryEnv) override(tx pgx.Tx, h discoveryHead) error {
	if !e.admin {
		return engine.ErrForbidden
	}
	if e.session != "" {
		if done, err := dsc.HasOverride(e.ctx, tx, h.ID, e.session); err != nil || done {
			return err
		}
	}
	reason := clip.Runes(engine.ByAdminReasonOf(e.ctx), 500)
	if reason == "" {
		return engine.ErrByAdminReasonFor("discovery.change", h.Owner)
	}
	if e.session != "" {
		if err := dsc.SaveOverride(e.ctx, tx, h.ID, e.session, reason); err != nil {
			return err
		}
	}
	return e.auditDiscovery(tx, h.ID, "override", overrideAudit{Reason: reason})
}
