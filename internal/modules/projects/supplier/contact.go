package supplier

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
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
	if ok, err := core.CanDecide(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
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
	member, err := suppliersql.New(tx).Invitee(ctx, &out.Email)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	case member.Status == "suspended":
		return nil, engine.InvalidCode("validation.projects.contact_suspended", "email", "questa persona è sospesa: chiedi all'amministratore di riattivarla")
	default:
		out.MemberID = member.ID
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
	if ok, err := core.CanDecide(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	if err := s.setContact(ctx, tx, actor, el.ID, memberID); err != nil {
		return nil, err
	}
	name, err := suppliersql.New(tx).ContactName(ctx, memberID)
	if err != nil {
		return nil, err
	}
	payload := struct {
		ContactID string `json:"contact_id"`
		Invited   bool   `json:"invited"`
	}{memberID, invited}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "plan", "supplier", payload, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.supplier.contact_invite", EntityType: core.TypeWorkPackage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	if invited {
		admins, err := suppliersql.New(tx).Admins(ctx, sqlval.OptionalString(actor.MemberID))
		if err != nil {
			return nil, err
		}
		if len(admins) > 0 {
			if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindProject, ElementID: el.ID, ActorID: actor.MemberID, Members: admins}, struct {
				Event    string `json:"event"`
				Member   string `json:"member"`
				MemberID string `json:"member_id"`
			}{"contact_invited", name, memberID}); err != nil {
				return nil, err
			}
		}
	}
	return s.Supplier(ctx, tx, actor, el.ID)
}
