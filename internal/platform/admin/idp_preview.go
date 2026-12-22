package admin

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/idpsql"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// GroupPreviewInput utilizza "idp:<uuid>" per le mappature esistenti e "local:<uuid>"
// per provare un nuovo gruppo aziendale senza collegare la directory.
type GroupPreviewInput struct {
	Member string `json:"member_id"`
	From   string `json:"from"`
	To     string `json:"to"`
}
type GroupState struct {
	Memberships []string `json:"memberships"`
	Permissions []string `json:"permissions"`
	Sources     []string `json:"sources"`
	ObjectRoles []string `json:"object_roles"`
}
type GroupPreview struct {
	Before  GroupState `json:"before"`
	After   GroupState `json:"after"`
	NoAdmin bool       `json:"no_admin"`
}

func groupState(ctx context.Context, tx pgx.Tx, m auth.Membership) (GroupState, error) {
	var out GroupState
	var err error
	out.Permissions, err = auth.MemberPermissions(ctx, tx, m)
	if err != nil {
		return out, err
	}
	if out.Permissions == nil {
		out.Permissions = []string{}
	}
	slices.Sort(out.Permissions)
	q := idpsql.New(tx)
	if out.Memberships, err = q.PreviewMemberships(ctx, m.MemberID); err != nil {
		return out, err
	}
	if out.Sources, err = q.PreviewSources(ctx, m.MemberID); err != nil {
		return out, err
	}
	out.ObjectRoles, err = q.PreviewObjectRoles(ctx, m.MemberID)
	return out, err
}

// PreviewGroups esegue il riconciliatore reale in una transazione che termina
// SEMPRE con rollback. Niente login OIDC, chiamate SCIM, inviti o cambio di sessione.
func (s *Service) PreviewGroups(ctx context.Context, tenantID string, in GroupPreviewInput) (GroupPreview, error) {
	var result GroupPreview
	if !ValidID(in.Member) || in.From != "" && in.From == in.To {
		return result, ErrNotFound
	}
	rollback := errors.New("fine anteprima gruppi")
	err := s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		m := auth.Membership{MemberID: in.Member, TenantID: tenantID}
		q := idpsql.New(tx)
		var err error
		m.MemberType, err = q.PreviewMemberType(ctx, in.Member)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if result.Before, err = groupState(ctx, tx, m); err != nil {
			return err
		}
		for i, key := range []string{in.From, in.To} {
			if key == "" {
				continue
			}
			kind, id, _ := strings.Cut(key, ":")
			if !ValidID(id) || slices.Contains(result.Before.Memberships, key) != (i == 0) {
				return ErrNotFound
			}
			switch kind {
			case "idp":
				mapped, err := q.IdPGroupMapped(ctx, id)
				if err != nil {
					return err
				}
				if !mapped {
					return ErrNotFound
				}
			case "local":
				// Una mappatura effimera riproduce il risultato di una directory ipotetica.
				// I gruppi reali gestiti da directory si cambiano solo tramite l'origine IdP.
				valid, err := q.LocalGroupPreviewable(ctx, id)
				if err != nil {
					return err
				}
				if !valid {
					return ErrNotFound
				}
				temporary := db.NewID()
				if err := q.InsertPreviewIdPGroup(ctx, idpsql.InsertPreviewIdPGroupParams{ID: temporary, ExternalID: "preview-" + temporary}); err != nil {
					return err
				}
				if err := q.InsertPreviewMapping(ctx, idpsql.InsertPreviewMappingParams{IdpGroupID: temporary, GroupID: id}); err != nil {
					return err
				}
				id = temporary
			default:
				return ErrNotFound
			}
			if i == 0 {
				err = q.DeletePreviewMembership(ctx, idpsql.DeletePreviewMembershipParams{IdpGroupID: id, MemberID: in.Member})
			} else {
				err = q.InsertPreviewMembership(ctx, idpsql.InsertPreviewMembershipParams{IdpGroupID: id, MemberID: in.Member})
			}
			if err != nil {
				return err
			}
		}
		if in.From != "" || in.To != "" {
			if err := reconcile(ctx, tx, []string{in.Member}); errors.Is(err, ErrLastAdmin) {
				result.NoAdmin = true
			} else if err != nil {
				return err
			}
		}
		if result.After, err = groupState(ctx, tx, m); err != nil {
			return err
		}
		return rollback
	})
	if err == rollback {
		return result, nil
	}
	return GroupPreview{}, err
}
