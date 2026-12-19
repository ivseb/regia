package projects

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Contatto del fornitore. Il selettore proponeva solo le persone già
// attive nell'organizzazione e un esterno nuovo lo invitava solo l'amministratore, senza che il
// pannello lo dicesse. Ora chi decide sul work package (il PM o il PMO, canDecide) invita il
// contatto scrivendo nome ed email: la persona entra come membro invitato senza alcun ruolo
// d'organizzazione, con il solo ruolo di contatto del fornitore su quel work package (e sui suoi SAL
// e deliverable), e gli amministratori ricevono un avviso per scadenza e gruppi.
//
// L'account e l'invito li crea il pacchetto admin (AddMember, nel server): qui ci sono il controllo
// prima (ContactInviteCheck) e il collegamento dopo (LinkInvitedContact).

// InviteCheck è l'esito del controllo: il work package e, se l'email è già di una persona
// dell'organizzazione, quella persona (non serve un invito nuovo).
type InviteCheck struct {
	WorkPackageID string
	Email         string
	Name          string
	MemberID      string
}

// ContactInviteCheck controlla chi invita e i dati dell'invito.
func (s *Service) ContactInviteCheck(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, email, name string) (*InviteCheck, error) {
	el, projectID, err := s.supplierWP(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canDecide(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	email = strings.TrimSpace(email)
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return nil, engine.InvalidCode("validation.projects.contact_email", "email", "indirizzo email non valido")
	}
	name = strings.TrimSpace(name)
	if len([]rune(name)) > 120 {
		return nil, engine.TooLong("display_name", 120, "nome troppo lungo (massimo 120 caratteri)")
	}
	out := &InviteCheck{WorkPackageID: el.ID, Email: strings.ToLower(email), Name: name}
	var id, status string
	err = tx.QueryRow(ctx, "select id::text, status from members where lower(email) = $1 and status <> 'anonymized' limit 1", out.Email).Scan(&id, &status)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	case status == "suspended":
		return nil, engine.InvalidCode("validation.projects.contact_suspended", "email", "questa persona è sospesa: chiedi all'amministratore di riattivarla")
	default:
		out.MemberID = id
	}
	return out, nil
}

// LinkInvitedContact fa della persona (appena invitata, o già presente) il contatto del fornitore
// del work package. Invited: l'invito è nuovo, e gli amministratori ne ricevono l'avviso.
func (s *Service) LinkInvitedContact(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, memberID string, invited bool) (*SupplierView, error) {
	el, projectID, err := s.supplierWP(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canDecide(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	if err := s.setContact(ctx, tx, actor, el.ID, memberID); err != nil {
		return nil, err
	}
	var name string
	if err := tx.QueryRow(ctx, "select display_name from members where id = $1", memberID).Scan(&name); err != nil {
		return nil, err
	}
	payload := map[string]any{"contact_id": memberID, "invited": invited}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "plan", "supplier", payload, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "plan.supplier.contact_invite", EntityType: TypeWorkPackage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return nil, err
	}
	if invited {
		rows, err := tx.Query(ctx, `select m.id::text from members m where m.status = 'active' and ($1::uuid is null or m.id <> $1::uuid) and exists (
			select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'tenant.admin']
			  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))`, sqlval.Nullable(actor.MemberID))
		if err != nil {
			return nil, err
		}
		admins, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		if len(admins) > 0 {
			if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindProject, ElementID: el.ID, ActorID: actor.MemberID, Members: admins,
				Payload: map[string]any{"event": "contact_invited", "member": name, "member_id": memberID}}); err != nil {
				return nil, err
			}
		}
	}
	return s.Supplier(ctx, tx, actor, el.ID)
}
