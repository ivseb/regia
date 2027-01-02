package admin

import (
	"context"
	"net/http"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	audithttp "regia/internal/api/audit"
	authhttp "regia/internal/api/auth"
	"regia/internal/api/shared"
	webhookshttp "regia/internal/api/webhooks"
	"regia/internal/engine"
	"regia/internal/engine/webhooks"
	"regia/internal/modules/identityrules"
	"regia/internal/platform/admin"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/secretbox"
)

// AdminInit collega l’amministrazione alle regole di sincronizzazione dei membri e, se presente, al servizio di autenticazione OIDC.
func (s *Server) AdminInit(o shared.Options) {
	off := func() bool { return false }
	if o.Auth != nil {
		off = o.Auth.PasswordLoginDisabled
	}
	s.Administration.Admin = admin.New(o.DB, admin.Options{PasswordOff: off})
	// Reparto e gruppi dell'IdP decidono unità principale e incarichi da regola.
	admin.SetMemberSync(identityrules.Sync)
	admin.SetGroupsNotice(identityrules.WarnGroupsUnreadable)
	if o.Auth != nil {
		// Login OIDC: creazione al primo accesso e gruppi dall'IdP (admin/idp.go).
		o.Auth.SetOIDCHook(s.Administration.Admin)
	}
	s.Administration.Hooks = o.Webhooks
	if s.Administration.Hooks == nil {
		box := o.SecretBox
		if box == nil {
			box = secretbox.Random()
		}
		s.Administration.Hooks = webhooks.New(webhooks.Options{DB: o.DB, Eng: o.Engine, Box: box, AllowPrivate: o.Dev || o.WebhookAllowPrivate,
			BaseURL: o.BaseURL, Log: o.Log})
	}
	s.Administration.InviteMail = o.InviteMail
	s.Administration.BaseURL = strings.TrimRight(o.BaseURL, "/")
}

func (s *Server) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/members", shared.AdminOnly(s.adminMembers))
	mux.HandleFunc("GET /api/v1/admin/object-access/{ref}", shared.AdminOnly(s.adminObjectAccess))
	mux.HandleFunc("POST /api/v1/admin/members", shared.AdminSession(s.adminAddMember))
	mux.HandleFunc("GET /api/v1/admin/members/{id}", shared.AdminOnly(s.adminMember))
	mux.HandleFunc("GET /api/v1/admin/members/{id}/access", shared.AdminOnly(s.adminMemberAccess))
	mux.HandleFunc("PATCH /api/v1/admin/members/{id}", shared.AdminSession(s.adminUpdateMember))
	mux.HandleFunc("POST /api/v1/admin/members/{id}/suspend", shared.AdminSession(s.adminSuspend))
	mux.HandleFunc("POST /api/v1/admin/members/{id}/reactivate", shared.AdminSession(s.adminReactivate))
	mux.HandleFunc("POST /api/v1/admin/members/{id}/invitation", shared.AdminSession(s.adminResendInvite))
	mux.HandleFunc("POST /api/v1/admin/members/{id}/password-link", shared.AdminSession(s.adminPasswordLink))
	mux.HandleFunc("POST /api/v1/admin/members/{id}/mfa-reset", shared.AdminSession(s.adminResetMFA))

	mux.HandleFunc("GET /api/v1/admin/roles", shared.AdminOnly(s.adminRoles))
	mux.HandleFunc("GET /api/v1/admin/roles/{id}/reach", shared.AdminOnly(s.adminRoleReach))
	mux.HandleFunc("POST /api/v1/admin/roles", shared.AdminSession(s.adminCreateRole))
	mux.HandleFunc("PATCH /api/v1/admin/roles/{id}", shared.AdminSession(s.adminUpdateRole))
	mux.HandleFunc("DELETE /api/v1/admin/roles/{id}", shared.AdminSession(s.adminDeleteRole))
	mux.HandleFunc("PUT /api/v1/admin/roles/{id}/menu-areas", shared.AdminSession(s.adminRoleMenuAreas))
	mux.HandleFunc("POST /api/v1/admin/roles/{id}/notices/{kind}/seen", shared.AdminSession(s.adminRoleNoticeSeen))
	mux.HandleFunc("POST /api/v1/admin/roles/{id}/assignments", shared.AdminSession(s.adminAssign))
	mux.HandleFunc("DELETE /api/v1/admin/role-assignments/{id}", shared.AdminSession(s.adminUnassign))

	mux.HandleFunc("GET /api/v1/admin/groups", shared.AdminOnly(s.adminGroups))
	mux.HandleFunc("POST /api/v1/admin/groups", shared.AdminSession(s.adminCreateGroup))
	mux.HandleFunc("PATCH /api/v1/admin/groups/{id}", shared.AdminSession(s.adminUpdateGroup))
	mux.HandleFunc("DELETE /api/v1/admin/groups/{id}", shared.AdminSession(s.adminDeleteGroup))
	mux.HandleFunc("PUT /api/v1/admin/groups/{id}/unit", shared.AdminSession(s.adminSetGroupUnit))
	mux.HandleFunc("GET /api/v1/admin/groups/{id}/unit-preview", shared.AdminOnly(s.adminPreviewGroupUnit))
	mux.HandleFunc("POST /api/v1/admin/groups/import/preview", shared.AdminSession(s.adminGroupImportPreview))
	mux.HandleFunc("POST /api/v1/admin/groups/import/confirm", shared.AdminSession(s.adminGroupImportConfirm))
	mux.HandleFunc("POST /api/v1/admin/groups/{id}/members", shared.AdminSession(s.adminAddGroupMember))
	mux.HandleFunc("DELETE /api/v1/admin/groups/{id}/members/{member}", shared.AdminSession(s.adminRemoveGroupMember))

	mux.HandleFunc("GET /api/v1/admin/stakeholder-roles", shared.AdminOnly(s.adminStakeholderRoles))
	mux.HandleFunc("POST /api/v1/admin/stakeholder-roles", shared.AdminSession(s.adminCreateStakeholderRole))
	mux.HandleFunc("PATCH /api/v1/admin/stakeholder-roles/{id}", shared.AdminSession(s.adminRenameStakeholderRole))
	mux.HandleFunc("PUT /api/v1/admin/stakeholder-roles/{id}/capabilities", shared.AdminSession(s.adminStakeholderRoleCapabilities))

	s.separationRoutes(mux)
	s.idpRoutes(mux)

	mux.HandleFunc("GET /api/v1/admin/security", shared.AdminOnly(s.adminSecurity))
	mux.HandleFunc("PUT /api/v1/admin/security", shared.AdminSession(s.adminSetSecurity))

	mux.HandleFunc("GET /api/v1/audit/verify", shared.Can(rbac.AuditRead, s.auditVerify))
	mux.HandleFunc("GET /api/v1/audit/export", shared.Can(rbac.AuditRead, (&audithttp.Server{State: s.State}).AuditExport))

	(&authhttp.Server{State: s.State}).MfaRoutes(mux)
	(&webhookshttp.Server{State: s.State}).WebhookRoutes(mux)
}

// LinkView è un link monouso da consegnare: percorso dell'interfaccia e, con
// REGIA_BASE_URL, l'indirizzo completo. Non è mai salvato in chiaro.
func (s *Server) LinkView(l *admin.Link) *LinkJSON {
	if l == nil {
		return nil
	}
	path := "/invite/" + l.Token
	if l.Kind == "password" {
		path = "/password/" + l.Token
	}
	out := &LinkJSON{Kind: l.Kind, Path: path, ExpiresAt: l.ExpiresAt}
	if s.Administration.BaseURL != "" {
		out.URL = s.Administration.BaseURL + path
	}
	return out
}

// MailLink prova a inviare il link per email (solo con SMTP e REGIA_BASE_URL), nella lingua
// della persona invitata (la sua scelta, poi quella del tenant).
func (s *Server) MailLink(ctx context.Context, p *auth.Principal, memberID, email string, l *admin.Link) bool {
	if s.Administration.InviteMail == nil || s.Administration.BaseURL == "" || l == nil || email == "" {
		return false
	}
	lang := i18n.Default
	_ = s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		lang, err = i18n.MemberLang(ctx, tx, memberID)
		return err
	})
	view := s.LinkView(l)
	expires := l.ExpiresAt.Format("02/01/2006 15:04")
	if lang == i18n.En {
		expires = l.ExpiresAt.Format("Jan 2, 2006 15:04")
	}
	params := i18n.P{"tenant": tenantName(p), "expires": expires, "url": view.URL}
	subject, body := i18n.T(lang, "mail.invite.subject", params), i18n.T(lang, "mail.invite.body", params)
	if l.Kind == "password" {
		subject, body = i18n.T(lang, "mail.password.subject", params), i18n.T(lang, "mail.password.body", params)
	}
	if err := s.Administration.InviteMail.Send(ctx, email, subject, body); err != nil {
		s.Log.Warn("invio del link per email", "error", err, "request_id", shared.RequestID(ctx))
		return false
	}
	return true
}

func tenantName(p *auth.Principal) string {
	for _, m := range p.Tenants {
		if m.TenantID == p.TenantID {
			return m.Name
		}
	}
	return "Regia"
}

// adminMembers elenca le persone dell'organizzazione: q cerca nel nome e nell'email, unit prende un reparto con ciò che gli sta sotto, group un gruppo («none»: in nessun gruppo), status lo stato, sort l'ordine (name, unit o last_login; con «-» davanti, decrescente). Oltre mille persone more è vero e l'elenco è tagliato.
// La risposta indica anche la persona che chiama, se l'accesso con password è disattivato (solo SSO) e se l'invio degli inviti per posta è disponibile.
func (s *Server) adminMembers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := admin.MemberFilter{Q: q.Get("q"), Unit: q.Get("unit"), Group: q.Get("group"), Status: q.Get("status")}
	f.Sort, f.Desc = shared.SortParam(r)
	items, more, err := s.Administration.Admin.ListMembers(r.Context(), p.TenantID, f)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, membersResponse{Items: items, More: more, Me: p.MemberID, SSOOnly: s.Auth.PasswordLoginDisabled(),
		EmailAvailable: s.Administration.InviteMail != nil && s.Administration.BaseURL != ""})
}

// adminMember restituisce la scheda amministrativa di una persona.
func (s *Server) adminMember(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	m, err := s.Administration.Admin.GetMember(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, m)
}

// adminMemberAccess spiega da dove arrivano i permessi effettivi di un membro.
func (s *Server) adminMemberAccess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	out, err := s.Administration.Admin.ExplainAccess(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// adminAddMember aggiunge una persona all'organizzazione e restituisce il link di invito.
// Il link non viene memorizzato dai browser (`no-store`); `emailed` dice se è stato spedito per posta.
func (s *Server) adminAddMember(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in admin.NewMember
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	out, err := s.Administration.Admin.AddMember(r.Context(), shared.AdminActor(r, p), in)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusCreated, memberCreatedResponse{MemberID: out.MemberID, NewAccount: out.NewAccount,
		Link: s.LinkView(out.Link), Emailed: s.MailLink(r.Context(), p, out.MemberID, strings.ToLower(strings.TrimSpace(in.Email)), out.Link)})
}

// adminUpdateMember modifica nome visualizzato e tipo di una persona; i campi non indicati restano come sono.
func (s *Server) adminUpdateMember(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		DisplayName *string `json:"display_name"`
		MemberType  *string `json:"member_type"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.UpdateMember(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), in.DisplayName, in.MemberType); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminSuspend sospende una persona.
func (s *Server) adminSuspend(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.Suspend(r.Context(), shared.AdminActor(r, p), r.PathValue("id")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminReactivate riattiva una persona sospesa.
func (s *Server) adminReactivate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.Reactivate(r.Context(), shared.AdminActor(r, p), r.PathValue("id")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) memberEmail(r *http.Request, p *auth.Principal, id string) string {
	m, err := s.Administration.Admin.GetMember(r.Context(), p.TenantID, id)
	if err != nil {
		return ""
	}
	return m.Email
}

// adminResendInvite genera un nuovo link di invito per una persona e prova a spedirlo per posta.
func (s *Server) adminResendInvite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	l, err := s.Administration.Admin.ResendInvitation(r.Context(), shared.AdminActor(r, p), r.PathValue("id"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, linkResponse{Link: s.LinkView(l), Emailed: s.MailLink(r.Context(), p, r.PathValue("id"), s.memberEmail(r, p, r.PathValue("id")), l)})
}

// adminPasswordLink genera un link per reimpostare la password di una persona e prova a spedirlo per posta.
func (s *Server) adminPasswordLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	l, err := s.Administration.Admin.PasswordLink(r.Context(), shared.AdminActor(r, p), r.PathValue("id"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, linkResponse{Link: s.LinkView(l), Emailed: s.MailLink(r.Context(), p, r.PathValue("id"), s.memberEmail(r, p, r.PathValue("id")), l)})
}

// adminResetMFA azzera l'autenticazione a più fattori di una persona, che dovrà configurarla di nuovo.
func (s *Server) adminResetMFA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.ResetMFA(r.Context(), shared.AdminActor(r, p), r.PathValue("id")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminRoles elenca i ruoli dell'organizzazione insieme al catalogo dei permessi assegnabili.
func (s *Server) adminRoles(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Administration.Admin.ListRoles(r.Context(), p.TenantID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, rolesResponse{Items: items, Permissions: rbac.Catalog()})
}

// adminRoleReach dice quante persone hanno il ruolo e quali unità lo danno: chi lo elimina lo vede prima.
func (s *Server) adminRoleReach(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	out, err := s.Administration.Admin.RoleReach(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// adminCreateRole crea un ruolo e restituisce il suo id.
func (s *Server) adminCreateRole(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in admin.RoleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.Administration.Admin.CreateRole(r.Context(), shared.AdminActor(r, p), in)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, createdID{ID: id})
}

// adminUpdateRole modifica un ruolo.
func (s *Server) adminUpdateRole(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in admin.RoleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.UpdateRole(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), in); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminDeleteRole elimina un ruolo.
func (s *Server) adminDeleteRole(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.DeleteRole(r.Context(), shared.AdminActor(r, p), r.PathValue("id")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminRoleNoticeSeen: l'amministratore ha visto l'avviso sul ruolo (letture tenute dai ruoli dell'organizzazione).
func (s *Server) adminRoleNoticeSeen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.SeenRoleNotice(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), r.PathValue("kind")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminRoleMenuAreas sceglie le aree del menu di chi ha il ruolo; `areas` nullo torna alla proposta di Regia.
func (s *Server) adminRoleMenuAreas(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Areas []string `json:"areas"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.SetRoleMenuAreas(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), in.Areas); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminAssign assegna un ruolo a una persona o a un gruppo, con scadenza facoltativa (`expires_at`).
// Restituisce l'id dell'assegnazione ed eventuali avvisi; una data di scadenza non valida dà 422.
func (s *Server) adminAssign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID  string  `json:"member_id"`
		GroupID   string  `json:"group_id"`
		ExpiresAt *string `json:"expires_at"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	until, ok := shared.ParseExpiry(in.ExpiresAt)
	if !ok {
		shared.ProblemField(w, r, http.StatusUnprocessableEntity, "validation.access.bad_date", "data non valida", "expires_at")
		return
	}
	id, warnings, err := s.Administration.Admin.AssignUntil(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), in.MemberID, in.GroupID, until, engine.ByAdminReasonOf(r.Context()))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, assignedResponse{ID: id, Warnings: warnings})
}

// adminUnassign toglie un'assegnazione di ruolo.
func (s *Server) adminUnassign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.Unassign(r.Context(), shared.AdminActor(r, p), r.PathValue("id")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminGroups elenca i gruppi dell'organizzazione.
func (s *Server) adminGroups(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Administration.Admin.ListGroups(r.Context(), p.TenantID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, groupsResponse{Items: items})
}

// adminCreateGroup crea un gruppo e restituisce il suo id.
func (s *Server) adminCreateGroup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in admin.GroupInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.Administration.Admin.CreateGroup(r.Context(), shared.AdminActor(r, p), in)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, createdID{ID: id})
}

// adminUpdateGroup modifica un gruppo.
func (s *Server) adminUpdateGroup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in admin.GroupInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.UpdateGroup(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), in); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminDeleteGroup elimina un gruppo.
func (s *Server) adminDeleteGroup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.DeleteGroup(r.Context(), shared.AdminActor(r, p), r.PathValue("id")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminAddGroupMember aggiunge una persona a un gruppo.
func (s *Server) adminAddGroupMember(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.AddGroupMember(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), in.MemberID); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminRemoveGroupMember toglie una persona da un gruppo.
func (s *Server) adminRemoveGroupMember(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.RemoveGroupMember(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), r.PathValue("member")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminStakeholderRoles elenca i ruoli di coinvolgimento (stakeholder) delle persone sugli elementi, con i tipi di organo disponibili (`body_kinds`).
func (s *Server) adminStakeholderRoles(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Administration.Admin.ListStakeholderRoles(r.Context(), p.TenantID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	opts, err := s.Administration.Admin.StakeholderRoleBodyKinds(r.Context(), p.TenantID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, stakeholderRolesResponse{Items: items, BodyKinds: opts.BodyKinds})
}

// adminStakeholderRoleCapabilities: che cosa il ruolo può fare e chi lo nomina (engine.RoleCaps).
func (s *Server) adminStakeholderRoleCapabilities(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.RoleCaps
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.SetStakeholderRoleCapabilities(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), in); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminCreateStakeholderRole crea un ruolo di coinvolgimento, con chiave e nome.
func (s *Server) adminCreateStakeholderRole(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.Administration.Admin.CreateStakeholderRole(r.Context(), shared.AdminActor(r, p), in.Key, in.Name)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, createdID{ID: id})
}

// adminRenameStakeholderRole rinomina un ruolo di coinvolgimento.
func (s *Server) adminRenameStakeholderRole(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Name string `json:"name"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.RenameStakeholderRole(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), in.Name); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminSecurity restituisce le impostazioni di sicurezza dell'organizzazione, tra cui la politica dell'autenticazione a più fattori.
func (s *Server) adminSecurity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	sec, err := s.Administration.Admin.GetSecurity(r.Context(), p.TenantID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, sec)
}

// adminSetSecurity imposta la politica dell'autenticazione a più fattori dell'organizzazione.
// Restituisce le impostazioni aggiornate e quante sessioni sono state chiuse per applicarla.
func (s *Server) adminSetSecurity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MFAPolicy string `json:"mfa_policy"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	closed, err := s.Administration.Admin.SetSecurity(r.Context(), shared.AdminActor(r, p), in.MFAPolicy)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	sec, err := s.Administration.Admin.GetSecurity(r.Context(), p.TenantID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, securityResponse{Security: sec, SessionsClosed: closed})
}

// auditVerify ricalcola la catena di hash del tenant e dice se è integra.
func (s *Server) auditVerify(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out struct {
		Entries   int64   `json:"entries"`
		BrokenSeq *int64  `json:"broken_seq"`
		LastSeq   *int64  `json:"last_seq"`
		LastHash  *string `json:"last_hash"`
		Intact    bool    `json:"intact"`
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		c, err := audit.VerifyChain(r.Context(), tx)
		out.Entries, out.BrokenSeq, out.LastSeq, out.LastHash = c.Entries, c.BrokenSeq, c.LastSeq, c.LastHash
		return err
	})
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	out.Intact = out.BrokenSeq == nil
	shared.WriteJSON(w, http.StatusOK, out)
}
