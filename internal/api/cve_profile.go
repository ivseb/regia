package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Il profilo riduce il perimetro di lavoro. L'abilitazione a leggere CVE viene sempre dal ruolo.
func cveFocus(ctx context.Context, tx pgx.Tx, p *auth.Principal) (bool, []string, error) {
	if p.Can(rbac.TenantAdmin) || !p.Can(rbac.VulnRead) || p.MemberID == "" {
		return false, nil, nil
	}
	var features []string
	err := tx.QueryRow(ctx, `select features from cve_profiles
   where group_id is null or group_id in (select member_groups($1))`, p.MemberID).Scan(&features)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	return err == nil, features, err
}

var cveFeatures = []string{"inventory", "releases", "changes", "cab", "security_tests", "operations"}

// La ricezione e la consultazione delle prove CVE sono comuni. Il profilo limita
// le aree operative lasciando in vigore i controlli di autorizzazione di ciascuna.
func featureOf(method, path string) string {
	rest := strings.TrimPrefix(path, "/api/v1/")
	if rest == "devsecops/releases" && method == "POST" {
		return ""
	}
	first := strings.SplitN(rest, "/", 2)[0]
	if strings.HasPrefix(rest, "devsecops/") {
		switch strings.SplitN(strings.TrimPrefix(rest, "devsecops/"), "/", 2)[0] {
		case "artifact-evidence":
			return "releases"
		case "cab":
			return "cab"
		case "env-matrix", "journeys":
			return "inventory"
		case "changes":
			return "changes"
		case "releases", "release-board", "scope", "asset-releases", "release-plans", "release-settings", "gate":
			return "releases"
		case "ops":
			return "operations"
		case "elements":
			if strings.HasSuffix(rest, "/gate") {
				return "releases"
			}
		}
	}
	switch first {
	case "changes", "change-models", "change-blackouts":
		return "changes"
	case "security-tests":
		return "security_tests"
	case "release-gate":
		return "releases"
	}
	if rest == "ai/release-notes" {
		return "releases"
	}
	return ""
}
func optionalProcess(method, path string) bool { return featureOf(method, path) != "" }

func (s *Server) processHidden(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if !optionalProcess(r.Method, r.URL.Path) || p.Can(rbac.TenantAdmin) || !p.Can(rbac.VulnRead) {
		return false
	}
	var excluded bool
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		focus, features, err := cveFocus(r.Context(), tx, p)
		excluded = focus && !slices.Contains(features, featureOf(r.Method, r.URL.Path))
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return true
	}
	if excluded {
		writeProblem(w, r, http.StatusNotFound, "module.disabled", "processo escluso dal profilo CVE")
	}
	return excluded
}

type cveScope struct {
	Features []string `json:"features"`
	Scope    string   `json:"scope"`
	Group    string   `json:"group_id"`
}
type cveGap struct {
	ID      string     `json:"id"`
	Started time.Time  `json:"started_at"`
	Resumed *time.Time `json:"resumed_at"`
}

func (s *Server) getCVEProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		scope := cveScope{Scope: "off"}
		var open, unowned, services int
		if err := tx.QueryRow(ctx, `select coalesce((select case when group_id is null then 'all' else 'group' end from cve_profiles),'off'),
   coalesce((select group_id::text from cve_profiles),''),coalesce((select features from cve_profiles),array['inventory']::text[]),
   (select count(*) from vuln_campaigns where status='open'),
   (select count(*) from vuln_campaigns where status='open' and owner_id is null),
   (select count(*) from services)`).Scan(&scope.Scope, &scope.Group, &scope.Features, &open, &unowned, &services); err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `select id,started_at,resumed_at from cve_interruptions where checked_at is null order by started_at desc`)
		if err != nil {
			return nil, err
		}
		gaps, err := pgx.CollectRows(rows, pgx.RowToStructByPos[cveGap])
		return map[string]any{"profile": scope, "open": open, "unowned": unowned, "services": services, "gaps": gaps}, err
	})
}

func (s *Server) setCVEProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in cveScope
	if !decodeJSON(w, r, &in) {
		return
	}
	if (in.Scope != "all" && in.Scope != "group" && in.Scope != "off") || (in.Scope == "group") != (in.Group != "") {
		validationProblem(w, r, "scope", "scegli un profilo e indica il gruppo solo per il pilota")
		return
	}
	if in.Features == nil {
		in.Features = []string{"inventory"}
	}
	for i, k := range in.Features {
		if !slices.Contains(cveFeatures, k) || slices.Contains(in.Features[:i], k) {
			validationProblem(w, r, "features", "funzione non disponibile o ripetuta")
			return
		}
	}
	if slices.Contains(in.Features, "cab") && !slices.Contains(in.Features, "changes") {
		validationProblem(w, r, "features", "attiva i change per gestirli nel CAB")
		return
	}
	ctx := r.Context()
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if in.Scope == "off" {
			if _, err := tx.Exec(ctx, "delete from cve_profiles where tenant_id=app_tenant()"); err != nil {
				return nil, err
			}
		} else {
			res, err := tx.Exec(ctx, `insert into cve_profiles(tenant_id,group_id,features)
    select app_tenant(),g.id,$2::text[] from (values($1::text)) as target(gid) left join groups g on g.id::text=target.gid and g.system_kind is null where target.gid='' or g.id is not null
    on conflict(tenant_id) do update set group_id=excluded.group_id, features=excluded.features`, in.Group, in.Features)
			if err != nil {
				return nil, err
			}
			if res.RowsAffected() != 1 {
				return nil, engine.InvalidValue("group_id", "gruppo non disponibile")
			}
		}
		return in, audit.Append(ctx, tx, audit.Event{Action: "tenant.cve_profile", EntityType: "tenant", EntityID: p.TenantID, ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: clientIP(r), Payload: map[string]any{"scope": in.Scope, "group_id": in.Group, "features": in.Features}})
	})
}
