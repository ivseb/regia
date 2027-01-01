package discovery

import (
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
)

const maxCreators = 200

// getSettings dà le impostazioni di Discovery dell'organizzazione: chi può crearne una e i repository in eccezione.
// Serve essere amministratore dell'organizzazione.
func (s *Server) getSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.settingsHTTP(w, r, p, true, func(e *discoveryEnv, tx pgx.Tx) (dsc.Settings, error) { return dsc.LoadSettings(e.ctx, tx) })
}

// putSettings sostituisce le impostazioni di Discovery dell'organizzazione.
// Serve essere amministratore dell'organizzazione; una persona, un gruppo o un reparto che non c'è più dà 422.
func (s *Server) putSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in dsc.Settings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.settingsHTTP(w, r, p, false, func(e *discoveryEnv, tx pgx.Tx) (dsc.Settings, error) {
		if err := checkSettings(&in); err != nil {
			return dsc.Settings{}, err
		}
		ok, err := dsc.SaveSettings(e.ctx, tx, in)
		if err != nil {
			return dsc.Settings{}, err
		}
		if !ok {
			return dsc.Settings{}, engine.InvalidCode("validation.discovery.creators", "creators", "una delle scelte non c'è più: toglila e riprova")
		}
		out, err := dsc.LoadSettings(e.ctx, tx)
		if err != nil {
			return dsc.Settings{}, err
		}
		return out, e.auditDiscovery(tx, p.TenantID, "settings", settingsAudit(out))
	})
}

func (s *Server) settingsHTTP(w http.ResponseWriter, r *http.Request, p *auth.Principal, read bool, fn func(*discoveryEnv, pgx.Tx) (dsc.Settings, error)) {
	e, err := s.discoverySession(r, p)
	if err == nil && !e.admin {
		err = engine.ErrForbidden
	}
	var out dsc.Settings
	if err == nil {
		err = s.discoveryTx(e, read, func(tx pgx.Tx) (err error) {
			out, err = fn(e, tx)
			return err
		})
	}
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func checkSettings(in *dsc.Settings) error {
	if in.CreatorMode != dsc.CreatorsRequests && in.CreatorMode != dsc.CreatorsChosen {
		return engine.InvalidCode("validation.discovery.creators", "creator_mode", "scegli chi può creare una Discovery")
	}
	if len(in.Creators) > maxCreators || len(in.Repositories) > 100 {
		return engine.ErrForbidden
	}
	for _, c := range in.Creators {
		if !engine.IsUUID(c.ID) || !slices.Contains([]string{"member", "group", "unit"}, c.Kind) {
			return engine.InvalidCode("validation.discovery.creators", "creators", "una delle scelte non c'è più: toglila e riprova")
		}
	}
	for _, repo := range in.Repositories {
		if _, public := github.PublicDiscoveryRepo(repo); public {
			continue
		}
		if !dsc.Valid(repo, 200) || strings.Count(repo, "/") != 1 || strings.ContainsAny(repo, ":?#%\\") {
			return engine.InvalidValue("repositories", "Usa organizzazione/repository o un URL pubblico https://github.com/organizzazione/repository.")
		}
	}
	if in.Repositories == nil {
		in.Repositories = []string{}
	}
	return nil
}
