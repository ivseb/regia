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
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/idpsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// IdPSettings sono le impostazioni dell'organizzazione.
type IdPSettings struct {
	Provisioning   bool     `json:"provisioning"`
	AllowedDomains []string `json:"allowed_domains"`
	GroupsClaim    string   `json:"groups_claim"`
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

const defaultGroupsClaim = "groups"

var (
	claimRe  = regexp.MustCompile(`^[A-Za-z0-9_:./-]{1,100}$`)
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
		DepartmentClaim: r.DepartmentClaim, UpdatedAt: &r.UpdatedAt}, nil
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

// SetIdPSettings cambia le impostazioni dell'organizzazione.
func (s *Service) SetIdPSettings(ctx context.Context, a Actor, in IdPSettings) error {
	claim := strings.TrimSpace(in.GroupsClaim)
	if claim == "" {
		claim = defaultGroupsClaim
	}
	if !claimRe.MatchString(claim) {
		return invalid("groups_claim", "nome del claim non valido: lettere, cifre e _ : . / -")
	}
	department := strings.TrimSpace(in.DepartmentClaim)
	if department != "" && !claimRe.MatchString(department) {
		return invalid("department_claim", "nome del claim non valido: lettere, cifre e _ : . / -")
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
			GroupsClaim: claim, DepartmentClaim: department, UpdatedBy: optionalTrim(a.MemberID)}); err != nil {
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
		if err := idpsql.New(tx).InsertManualIdPGroup(ctx, idpsql.InsertManualIdPGroupParams{ID: id, ExternalID: externalID, DisplayName: displayName}); err != nil {
			if isUnique(err) {
				return invalid("external_id", "questo gruppo dell'IdP c'è già")
			}
			return err
		}
		return a.audit(ctx, tx, "idp.group.create", "idp_group", id, nil)
	})
	return id, err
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
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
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
		// Il gruppo diventa governato: chi ci stava a mano e non è nel gruppo dell'IdP esce.
		members, err := q.MappingScopeMembers(ctx, idpsql.MappingScopeMembersParams{GroupID: groupID, IdpGroupID: idpGroupID})
		if err != nil {
			return err
		}
		if err := reconcile(ctx, tx, members); err != nil {
			return err
		}
		return a.audit(ctx, tx, "idp.mapping.create", "idp_group", idpGroupID, idpMappingPayload{Mapping: id, Group: groupID})
	})
	return id, err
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

// SCIMTokenPrefix distingue i token SCIM dai token API personali (myt_).
const SCIMTokenPrefix = "scim_"

// CreateSCIMToken crea un token SCIM e lo restituisce una volta sola.
func (s *Service) CreateSCIMToken(ctx context.Context, a Actor, name string) (string, *SCIMToken, error) {
	name = cleanName(name, 80)
	if name == "" {
		name = "SCIM"
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	secret := SCIMTokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(secret))
	t := &SCIMToken{ID: db.NewID(), Name: name, Hint: secret[:len(SCIMTokenPrefix)+4], CreatedAt: time.Now()}
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		n, err := q.CountActiveSCIMTokens(ctx)
		if err != nil {
			return err
		}
		if n >= 5 {
			return conflict("scim.too_many_tokens", "al massimo 5 token SCIM attivi: revocane uno")
		}
		if err := q.InsertSCIMToken(ctx, idpsql.InsertSCIMTokenParams{ID: t.ID, Name: t.Name, TokenHash: h[:], Hint: t.Hint, CreatedBy: optionalTrim(a.MemberID)}); err != nil {
			return err
		}
		return a.audit(ctx, tx, "scim.token.create", "scim_token", t.ID, nil)
	})
	if err != nil {
		return "", nil, err
	}
	return secret, t, nil
}

// RevokeSCIMToken revoca un token SCIM.
func (s *Service) RevokeSCIMToken(ctx context.Context, a Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		n, err := idpsql.New(tx).RevokeSCIMToken(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return a.audit(ctx, tx, "scim.token.revoke", "scim_token", id, nil)
	})
}

// ErrSCIMToken: token SCIM sconosciuto, revocato o di un'organizzazione non attiva.
var ErrSCIMToken = errors.New("token SCIM non valido o revocato")

// SCIMAuth risolve un token SCIM: restituisce tenant e token.
func (s *Service) SCIMAuth(ctx context.Context, secret string) (tenantID, tokenID string, err error) {
	if !strings.HasPrefix(secret, SCIMTokenPrefix) || len(secret) > 100 {
		return "", "", ErrSCIMToken
	}
	h := sha256.Sum256([]byte(secret))
	err = s.db.Global(ctx, func(tx pgx.Tx) error {
		r, err := idpsql.New(tx).SCIMTokenUse(ctx, h[:])
		tenantID, tokenID = r.TenantID, r.TokenID
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrSCIMToken
	}
	return tenantID, tokenID, err
}

// ---------------------------------------------------------------------
// Login OIDC (auth.OIDCHook)
// ---------------------------------------------------------------------

type provisionTarget struct {
	tenantID   string
	domains    []string
	claim      string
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
			t := provisionTarget{tenantID: sqlval.Deref(r.TenantID), domains: r.AllowedDomains, claim: sqlval.Deref(r.GroupsClaim), mappedKeys: r.MappedKeys}
			ok := slices.Contains(t.domains, domain)
			if !ok {
				groups, _ := id.Groups(t.claim)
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

// syncDepartmentClaim salva il reparto dal claim configurato. Un claim assente non cambia nulla.
func syncDepartmentClaim(ctx context.Context, tx pgx.Tx, memberID, claim string, id *auth.Identity) error {
	if claim == "" || id == nil || id.Claims == nil {
		return nil
	}
	v, ok := id.Claims[claim]
	if !ok {
		return nil
	}
	dept, _ := v.(string)
	dept = strings.TrimSpace(dept)
	if len(dept) > 200 {
		dept = dept[:200]
	}
	return idpsql.New(tx).SetMemberDepartment(ctx, idpsql.SetMemberDepartmentParams{ID: memberID, Department: dept})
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
	groups, present := id.Groups(set.GroupsClaim)
	if !present {
		return nil
	}
	q := idpsql.New(tx)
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
