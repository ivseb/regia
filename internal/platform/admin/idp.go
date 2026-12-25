package admin

// Identità aziendale (Configurazione → Persone e accessi → Identità aziendale): gli ingressi
// e i gruppi li governa l'IdP. Migrazioni 0102 e 0103, guida in docs/corporate-identity.md.
//
//   - Creazione al primo accesso OIDC, se l'organizzazione la accende: serve un'email
//     verificata con un dominio ammesso, oppure almeno un gruppo dell'IdP mappato qui.
//   - Mappatura esplicita: un gruppo dell'IdP conta solo se è mappato su un gruppo di Regia.
//     Un gruppo di Regia mappato è «governato dall'IdP» e la sua appartenenza non si cambia
//     a mano (ErrIdPManaged).
//   - Fonte dei gruppi: SCIM se l'organizzazione ha un token SCIM attivo, altrimenti il
//     claim dei gruppi a ogni accesso. Claim assente o in overage = nessuna modifica.
//   - Chi entra così non riceve ruoli diretti: solo quelli dei gruppi mappati.

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/idpsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// IdPSettings sono le impostazioni dell'organizzazione.
type IdPSettings struct {
	Provisioning   bool     `json:"provisioning"`
	AllowedDomains []string `json:"allowed_domains"`
	// GroupsClaim: dove stanno i gruppi nell'ID token, nome o percorso (auth.ClaimSpec).
	GroupsClaim string `json:"groups_claim"`
	// GroupsSeparator divide i gruppi quando arrivano in un testo unico; vuoto = arrivano in un elenco.
	GroupsSeparator string `json:"groups_separator"`
	// GroupsUnreadableAt: da quando i gruppi arrivano in una forma che Regia non sa leggere; vuoto = tutto a posto.
	GroupsUnreadableAt *time.Time `json:"groups_unreadable_at"`
	// DepartmentClaim: il claim OIDC con il reparto della persona; vuoto = l'unità principale non
	// arriva dall'IdP al login (con SCIM arriva dall'estensione enterprise).
	DepartmentClaim string     `json:"department_claim"`
	UpdatedAt       *time.Time `json:"updated_at"`
}

// IdPGroup è un gruppo dell'IdP con le sue mappature.
type IdPGroup struct {
	ID          string       `json:"id"`
	ExternalID  string       `json:"external_id"`
	DisplayName string       `json:"display_name"`
	Source      string       `json:"source"`
	Members     int          `json:"members"`
	Mappings    []IdPMapping `json:"mappings"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

// IdPMapping è una mappatura verso un gruppo di Regia.
type IdPMapping struct {
	ID        string `json:"id"`
	GroupID   string `json:"group_id"`
	GroupName string `json:"group_name"`
}

// SCIMToken è un token SCIM come appare nell'elenco (mai il segreto).
type SCIMToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Hint       string     `json:"hint"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

// IdPOverview è la risposta di GET /admin/idp.
type IdPOverview struct {
	Settings   IdPSettings `json:"settings"`
	Groups     []IdPGroup  `json:"groups"`
	SCIMTokens []SCIMToken `json:"scim_tokens"`
	// SCIMActive: c'è un token SCIM attivo, quindi il claim dei gruppi al login si ignora.
	SCIMActive bool `json:"scim_active"`
	// AllMembersRoles: «Tutti i membri» ha ruoli di tenant, che arrivano anche agli esterni.
	AllMembersRoles []string `json:"all_members_roles"`
	// OnlyViewer: membri con il solo «Lettore» diretto (il vecchio default degli inviti).
	OnlyViewer int `json:"only_viewer"`
}

const (
	defaultGroupsClaim = "groups"
	maxClaimPath       = 200
)

// groupsSeparators sono i separatori ammessi per i gruppi in un testo unico.
var groupsSeparators = []string{"", ",", ";", "|", " "}

var (
	claimRe  = regexp.MustCompile(`^[A-Za-z0-9_:./-]+(\[\])?(\.[A-Za-z0-9_:./-]+(\[\])?)*$`)
	domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
)

func readSettings(ctx context.Context, tx pgx.Tx) (IdPSettings, error) {
	out := IdPSettings{AllowedDomains: []string{}, GroupsClaim: defaultGroupsClaim}
	r, err := idpsql.New(tx).IdPSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	return IdPSettings{Provisioning: r.Provisioning, AllowedDomains: r.AllowedDomains, GroupsClaim: r.GroupsClaim,
		GroupsSeparator: r.GroupsSeparator, GroupsUnreadableAt: r.GroupsUnreadableAt, DepartmentClaim: r.DepartmentClaim, UpdatedAt: &r.UpdatedAt}, nil
}

func scimActive(ctx context.Context, tx pgx.Tx) (bool, error) {
	return idpsql.New(tx).SCIMActive(ctx)
}

// IdP restituisce impostazioni, gruppi dell'IdP con le mappature e token SCIM.
func (s *Service) IdP(ctx context.Context, tenantID string) (*IdPOverview, error) {
	out := &IdPOverview{Groups: []IdPGroup{}, SCIMTokens: []SCIMToken{}, AllMembersRoles: []string{}}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		if out.Settings, err = readSettings(ctx, tx); err != nil {
			return err
		}
		if out.SCIMActive, err = scimActive(ctx, tx); err != nil {
			return err
		}
		q := idpsql.New(tx)
		groups, err := q.IdPGroups(ctx)
		if err != nil {
			return err
		}
		for _, r := range groups {
			g := IdPGroup{ID: r.ID, ExternalID: r.ExternalID, DisplayName: r.DisplayName, Source: r.Source, UpdatedAt: r.UpdatedAt,
				Members: int(r.Members), Mappings: []IdPMapping{}}
			_ = json.Unmarshal(r.Mappings, &g.Mappings)
			out.Groups = append(out.Groups, g)
		}
		tokens, err := q.ActiveSCIMTokens(ctx)
		if err != nil {
			return err
		}
		out.SCIMTokens = make([]SCIMToken, len(tokens))
		for i, t := range tokens {
			out.SCIMTokens[i] = SCIMToken(t)
		}
		if out.AllMembersRoles, err = q.AllMembersRoleNames(ctx); err != nil {
			return err
		}
		only, err := q.CountOnlyViewers(ctx)
		out.OnlyViewer = int(only)
		return err
	})
	return out, err
}

// idpSettingsPayload è il registro del cambio delle impostazioni dell'identità aziendale.
type idpSettingsPayload struct {
	Provisioning bool   `json:"provisioning"`
	From         bool   `json:"from"`
	Domains      int    `json:"domains"`
	GroupsClaim  string `json:"groups_claim"`
}

// idpGroupDeletedPayload è il registro della cancellazione di un gruppo dell'IdP.
type idpGroupDeletedPayload struct {
	Members int `json:"members"`
}

// idpMappingPayload è il registro della creazione o della cancellazione di una mappatura.
type idpMappingPayload struct {
	Mapping string `json:"mapping"`
	Group   string `json:"group"`
}

func validClaim(path string) bool { return len(path) <= maxClaimPath && claimRe.MatchString(path) }

func invalidClaim(field string) error {
	return &Error{Status: 422, Code: "validation.idp.claim", Field: field,
		Msg: "Nome o percorso del campo non valido. Esempi: groups, realm_access.roles, groups[].name."}
}

// SetIdPSettings cambia le impostazioni dell'organizzazione.
func (s *Service) SetIdPSettings(ctx context.Context, a Actor, in IdPSettings) error {
	claim := strings.TrimSpace(in.GroupsClaim)
	if claim == "" {
		claim = defaultGroupsClaim
	}
	if !validClaim(claim) {
		return invalidClaim("groups_claim")
	}
	if !slices.Contains(groupsSeparators, in.GroupsSeparator) {
		return invalid("groups_separator", "separatore non previsto")
	}
	department := strings.TrimSpace(in.DepartmentClaim)
	if department != "" && !validClaim(department) {
		return invalidClaim("department_claim")
	}
	domains := []string{}
	for _, d := range in.AllowedDomains {
		d = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(d), "@")))
		if d == "" {
			continue
		}
		if !domainRe.MatchString(d) || len(d) > 253 {
			return invalid("allowed_domains", "dominio non valido: "+d)
		}
		if !slices.Contains(domains, d) {
			domains = append(domains, d)
		}
	}
	if len(domains) > 50 {
		return invalid("allowed_domains", "al massimo 50 domini")
	}
	slices.Sort(domains)
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		before, err := readSettings(ctx, tx)
		if err != nil {
			return err
		}
		if err := idpsql.New(tx).UpsertIdPSettings(ctx, idpsql.UpsertIdPSettingsParams{Provisioning: in.Provisioning, AllowedDomains: domains,
			GroupsClaim: claim, GroupsSeparator: in.GroupsSeparator, DepartmentClaim: department, UpdatedBy: optionalTrim(a.MemberID)}); err != nil {
			return err
		}
		return a.audit(ctx, tx, "tenant.idp.update", "tenant", a.TenantID, idpSettingsPayload{
			Provisioning: in.Provisioning, From: before.Provisioning, Domains: len(domains), GroupsClaim: claim})
	})
}

// CreateIdPGroup aggiunge a mano un gruppo dell'IdP (per mapparlo prima del primo accesso).
func (s *Service) CreateIdPGroup(ctx context.Context, a Actor, externalID, displayName string) (string, error) {
	externalID = strings.TrimSpace(externalID)
	displayName = cleanName(displayName, 200)
	if externalID == "" || len(externalID) > 300 {
		return "", invalid("external_id", "serve l'identificativo con cui l'IdP nomina il gruppo")
	}
	id := db.NewID()
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		return insertIdPGroup(ctx, tx, a, id, externalID, displayName)
	})
	return id, err
}

func insertIdPGroup(ctx context.Context, tx pgx.Tx, a Actor, id, externalID, displayName string) error {
	if err := idpsql.New(tx).InsertManualIdPGroup(ctx, idpsql.InsertManualIdPGroupParams{ID: id, ExternalID: externalID, DisplayName: displayName}); err != nil {
		if isUnique(err) {
			return invalid("external_id", "questo gruppo dell'IdP c'è già")
		}
		return err
	}
	return a.audit(ctx, tx, "idp.group.create", "idp_group", id, nil)
}

// DeleteIdPGroup toglie un gruppo dell'IdP scritto a mano o visto nel claim (quelli di
// SCIM li toglie l'IdP). Le mappature cadono e i gruppi governati si riallineano.
func (s *Service) DeleteIdPGroup(ctx context.Context, a Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		source, err := q.IdPGroupSourceForUpdate(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if source == "scim" {
			return conflict("idp.group_scim", "il gruppo arriva da SCIM: lo toglie l'IdP")
		}
		groups, members, err := mappingScope(ctx, tx, id, "")
		if err != nil {
			return err
		}
		if err := a.canGrantGroups(ctx, tx, groups); err != nil {
			return err
		}
		if err := q.DeleteIdPGroup(ctx, id); err != nil {
			return err
		}
		if err := reconcile(ctx, tx, members); err != nil {
			return err
		}
		return a.audit(ctx, tx, "idp.group.delete", "idp_group", id, idpGroupDeletedPayload{Members: len(members)})
	})
}

// mappingScope: gruppi di Regia mappati dal gruppo dell'IdP (o solo groupID) e membri del
// gruppo dell'IdP, cioè chi cambia appartenenza se la mappatura cambia.
func mappingScope(ctx context.Context, tx pgx.Tx, idpGroupID, groupID string) (groups, members []string, err error) {
	q := idpsql.New(tx)
	if groupID != "" {
		groups = []string{groupID}
	} else if groups, err = q.MappedGroupIDs(ctx, idpGroupID); err != nil {
		return nil, nil, err
	}
	members, err = q.IdPGroupMemberIDs(ctx, idpGroupID)
	return groups, members, err
}

// CreateMapping mappa un gruppo dell'IdP su un gruppo di Regia. Chi la crea deve poter
// dare i ruoli del gruppo di Regia; da quel momento il gruppo è governato dall'IdP.
func (s *Service) CreateMapping(ctx context.Context, a Actor, idpGroupID, groupID string) (string, error) {
	if !ValidID(idpGroupID) || !ValidID(groupID) {
		return "", invalid("group_id", "gruppo inesistente")
	}
	id := db.NewID()
	err := s.tx(ctx, a, func(tx pgx.Tx) error { return mapGroup(ctx, tx, a, id, idpGroupID, groupID) })
	return id, err
}

func mapGroup(ctx context.Context, tx pgx.Tx, a Actor, id, idpGroupID, groupID string) error {
	q := idpsql.New(tx)
	system, err := q.GroupIsSystem(ctx, groupID)
	if err != nil {
		return invalid("group_id", "gruppo di Regia inesistente")
	}
	if system {
		return conflict("group.system", "«Tutti i membri» comprende già ogni membro: scegli un altro gruppo")
	}
	if err := a.canGrantGroups(ctx, tx, []string{groupID}); err != nil {
		return err
	}
	if err := q.InsertMapping(ctx, idpsql.InsertMappingParams{ID: id, IdpGroupID: idpGroupID, GroupID: groupID, CreatedBy: optionalTrim(a.MemberID)}); err != nil {
		if isUnique(err) {
			return conflict("idp.mapping_exists", "la mappatura c'è già")
		}
		if isFK(err) {
			return invalid("idp_group_id", "gruppo dell'IdP inesistente")
		}
		return err
	}
	// Un gruppo ha una sola provenienza: quella dell'unità lascia il posto al gruppo aziendale.
	if err := q.ClearGroupUnit(ctx, groupID); err != nil {
		return err
	}
	// Il gruppo diventa governato: chi ci stava a mano e non è nel gruppo dell'IdP esce.
	members, err := q.MappingScopeMembers(ctx, idpsql.MappingScopeMembersParams{GroupID: groupID, IdpGroupID: idpGroupID})
	if err != nil {
		return err
	}
	if err := reconcile(ctx, tx, members); err != nil {
		return err
	}
	return a.audit(ctx, tx, "idp.mapping.create", "idp_group", idpGroupID, idpMappingPayload{Mapping: id, Group: groupID})
}

// DeleteMapping toglie una mappatura (chi la toglie deve poter dare i ruoli del gruppo).
func (s *Service) DeleteMapping(ctx context.Context, a Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		mapping, err := q.MappingByID(ctx, id)
		if err != nil {
			return notFound(err)
		}
		idpGroupID, groupID := mapping.IdpGroupID, sqlval.Deref(mapping.GroupID)
		if err := a.canGrantGroups(ctx, tx, []string{groupID}); err != nil {
			return err
		}
		_, members, err := mappingScope(ctx, tx, idpGroupID, groupID)
		if err != nil {
			return err
		}
		if err := q.DeleteMapping(ctx, id); err != nil {
			return err
		}
		// Se il gruppo resta governato da altre mappature si riallinea; altrimenti torna
		// manuale e chi c'era resta (si toglie a mano, se serve).
		still, err := q.GroupHasMapping(ctx, groupID)
		if err != nil {
			return err
		}
		if still {
			if err := reconcile(ctx, tx, members); err != nil {
				return err
			}
		}
		return a.audit(ctx, tx, "idp.mapping.delete", "idp_group", idpGroupID, idpMappingPayload{Mapping: id, Group: groupID})
	})
}

// reconcile riallinea i gruppi governati per i membri indicati e controlla, prima del
// commit, che resti un amministratore.
func reconcile(ctx context.Context, tx pgx.Tx, members []string) error {
	changed := false
	q := idpsql.New(tx)
	for _, m := range members {
		n, err := q.ReconcileCount(ctx, m)
		if err != nil {
			return err
		}
		changed = changed || n > 0
	}
	if changed {
		if err := ensureAdmin(ctx, tx); err != nil {
			return err
		}
	}
	return syncMembers(ctx, tx, members)
}

// ---------------------------------------------------------------------
// Token SCIM
// ---------------------------------------------------------------------
// Login OIDC (auth.OIDCHook)
