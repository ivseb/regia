package admin

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/idpsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------

type provisionTarget struct {
	tenantID   string
	domains    []string
	groups     auth.ClaimSpec
	mappedKeys []string
}

func (s *Service) provisionTargets(ctx context.Context, id *auth.Identity) ([]provisionTarget, error) {
	if id == nil || id.Email == "" || !id.EmailVerified {
		return nil, nil
	}
	domain := id.Email[strings.LastIndexByte(id.Email, '@')+1:]
	var out []provisionTarget
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		rows, err := idpsql.New(tx).ProvisioningTargets(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			t := provisionTarget{tenantID: sqlval.Deref(r.TenantID), domains: r.AllowedDomains, groups: auth.ClaimSpec{Path: sqlval.Deref(r.GroupsClaim), Separator: sqlval.Deref(r.GroupsSeparator)}, mappedKeys: r.MappedKeys}
			ok := slices.Contains(t.domains, domain)
			if !ok {
				groups, _ := id.Groups(t.groups)
				for _, g := range groups {
					if slices.Contains(t.mappedKeys, strings.ToLower(g)) {
						ok = true
						break
					}
				}
			}
			if ok {
				out = append(out, t)
			}
		}
		return nil
	})
	return out, err
}

// Eligible: almeno un'organizzazione accoglie questa identità al primo accesso.
func (s *Service) Eligible(ctx context.Context, id *auth.Identity) (bool, error) {
	t, err := s.provisionTargets(ctx, id)
	return len(t) > 0, err
}

// AfterLogin crea i membri mancanti nelle organizzazioni che accolgono l'identità e
// riallinea i gruppi governati dall'IdP dove il membro è attivo.
func (s *Service) AfterLogin(ctx context.Context, accountID string, id *auth.Identity, ip netip.Addr) error {
	targets, err := s.provisionTargets(ctx, id)
	if err != nil {
		return err
	}
	for _, t := range targets {
		if err := s.provisionMember(ctx, t.tenantID, accountID, id, ip); err != nil {
			return err
		}
	}
	type ms struct{ tenantID, memberID string }
	var active []ms
	if err := s.db.Global(ctx, func(tx pgx.Tx) error {
		rows, err := idpsql.New(tx).ActiveAccountMemberships(ctx, accountID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			active = append(active, ms{tenantID: r.TenantID, memberID: r.MemberID})
		}
		return nil
	}); err != nil {
		return err
	}
	for _, m := range active {
		err := s.syncClaim(ctx, m.tenantID, m.memberID, accountID, id, ip)
		if errors.Is(err, ErrLastAdmin) {
			// L'IdP toglierebbe l'ultimo amministratore: il riallineamento non si applica
			// (resta la regola di sempre) e l'accesso prosegue.
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) provisionMember(ctx context.Context, tenantID, accountID string, id *auth.Identity, ip netip.Addr) error {
	return s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		exists, err := q.AccountHasMember(ctx, accountID)
		if err != nil {
			return err
		}
		if exists {
			return nil // qualunque stato: sospeso o anonimizzato restano tali
		}
		name := cleanName(id.Name, 120)
		if name == "" {
			name = id.Email[:strings.IndexByte(id.Email, '@')]
		}
		memberID := db.NewID()
		if err := q.InsertProvisionedMember(ctx, idpsql.InsertProvisionedMemberParams{ID: memberID, AccountID: accountID, DisplayName: name, Email: id.Email}); err != nil {
			return err
		}
		if err := q.JoinAllMembersGroup(ctx, memberID); err != nil {
			return err
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "member.provision", EntityType: "member", EntityID: memberID,
			ActorAccountID: accountID, ActorMemberID: memberID, IP: ip}, memberProvisionedPayload{Origin: "oidc", Account: accountID})
	})
}

// syncClaim riallinea reparto e gruppi dell'IdP del membro ai claim, se l'organizzazione non
// usa SCIM; poi ricalcola unità principale e incarichi da regola.
func (s *Service) syncClaim(ctx context.Context, tenantID, memberID, accountID string, id *auth.Identity, ip netip.Addr) error {
	return s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if on, err := scimActive(ctx, tx); err != nil || on {
			return err
		}
		set, err := readSettings(ctx, tx)
		if err != nil {
			return err
		}
		if err := syncDepartmentClaim(ctx, tx, memberID, set.DepartmentClaim, id); err != nil {
			return err
		}
		if err := syncGroupsClaim(ctx, tx, set, memberID, accountID, id, ip); err != nil {
			return err
		}
		return syncMembers(ctx, tx, []string{memberID})
	})
}

// syncDepartmentClaim salva il reparto dal campo configurato. Un campo assente o non leggibile non cambia nulla.
func syncDepartmentClaim(ctx context.Context, tx pgx.Tx, memberID, claim string, id *auth.Identity) error {
	dept, status := id.Text(claim)
	if status != auth.ClaimRead {
		return nil
	}
	return idpsql.New(tx).SetMemberDepartment(ctx, idpsql.SetMemberDepartmentParams{ID: memberID, Department: clip.Runes(dept, 200)})
}

// memberProvisionedPayload è il registro della creazione di un membro al primo accesso OIDC.
type memberProvisionedPayload struct {
	Origin  string `json:"origin"`
	Account string `json:"account"`
}

// idpSyncPayload è il registro del riallineamento dei gruppi dai claim dell'IdP.
type idpSyncPayload struct {
	Source        string   `json:"source"`
	GroupsAdded   []string `json:"groups_added"`
	GroupsRemoved []string `json:"groups_removed"`
}

func syncGroupsClaim(ctx context.Context, tx pgx.Tx, set IdPSettings, memberID, accountID string, id *auth.Identity, ip netip.Addr) error {
	q := idpsql.New(tx)
	groups, status := id.Groups(set.groupsSpec())
	if status == auth.ClaimUnreadable {
		// Leggerlo come «nessun gruppo» toglierebbe alla persona i suoi permessi: resta tutto com'è e lo sa chi amministra.
		return groupsUnreadable(ctx, tx)
	}
	if status != auth.ClaimRead {
		return nil
	}
	if set.GroupsUnreadableAt != nil {
		if err := q.ClearGroupsUnreadable(ctx); err != nil {
			return err
		}
	}
	// I valori nuovi diventano gruppi «visti dall'IdP», da mappare.
	if err := q.InsertSeenIdPGroups(ctx, groups); err != nil {
		return err
	}
	lower := make([]string, len(groups))
	for i, g := range groups {
		lower[i] = strings.ToLower(g)
	}
	removed, err := q.DeleteStaleIdPMemberships(ctx, idpsql.DeleteStaleIdPMembershipsParams{MemberID: memberID, Keep: lower})
	if err != nil {
		return err
	}
	added, err := q.InsertIdPMemberships(ctx, idpsql.InsertIdPMembershipsParams{MemberID: memberID, Keep: lower})
	if err != nil {
		return err
	}
	changes, err := q.ReconcileChanges(ctx, memberID)
	if err != nil {
		return err
	}
	if len(changes) > 0 {
		if err := ensureAdmin(ctx, tx); err != nil {
			return err
		}
	}
	if removed == 0 && added == 0 && len(changes) == 0 {
		return nil
	}
	payload := idpSyncPayload{Source: "oidc", GroupsAdded: []string{}, GroupsRemoved: []string{}}
	for _, c := range changes {
		if c.Added {
			payload.GroupsAdded = append(payload.GroupsAdded, c.GroupID)
		} else {
			payload.GroupsRemoved = append(payload.GroupsRemoved, c.GroupID)
		}
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "member.idp_sync", EntityType: "member", EntityID: memberID,
		ActorAccountID: accountID, ActorMemberID: memberID, IP: ip}, payload)
}
