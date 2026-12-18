package auth

import (
	"context"
	"errors"
	"net/netip"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Simulare un utente (docs/impersonate-user.md). Chi amministra l'organizzazione entra nei panni di
// un'altra persona, per mostrare che cosa vede e che cosa può fare, e torna se stesso con un clic.
//
// Come funziona:
//   - la sessione resta di chi amministra; sessions.impersonated_account_id dice chi sta simulando;
//   - a ogni richiesta Authenticate ricontrolla che chi simula sia ancora amministratore e che la
//     persona sia ancora attiva nell'organizzazione: se non lo è, la simulazione finisce da sola;
//   - il Principal è quello della persona simulata, chiuso nell'organizzazione attiva (niente altre
//     organizzazioni, niente poteri di piattaforma), con Impersonator che dice chi c'è dietro;
//   - ogni evento di audit scritto durante la simulazione riporta chi simulava (audit.WithImpersonator);
//   - non si tocca l'identità della persona: secondo fattore, token, consensi OAuth e cambio di
//     organizzazione sono chiusi (api/impersonate.go, «personal»).
//
// Non toglie nulla all'amministratore: è un modo in più di guardare Regia, non un limite.

var (
	// ErrImpersonating: l'operazione riguarda l'identità di chi è entrato e non si fa simulando un altro.
	ErrImpersonating = errors.New("stai simulando un'altra persona: torna te stesso per farlo")
	// ErrImpersonateForbidden: solo chi amministra l'organizzazione, con una sessione, simula un utente.
	ErrImpersonateForbidden = errors.New("solo chi amministra l'organizzazione può simulare un utente")
	// ErrImpersonateTarget: la persona non si può simulare (non è attiva o non ha ancora un accesso).
	ErrImpersonateTarget = errors.New("la persona non è attiva o non ha ancora un accesso")
	// ErrImpersonateSelf: simulare se stessi non ha senso.
	ErrImpersonateSelf = errors.New("sei già tu: scegli un'altra persona")
)

// Impersonator è chi c'è davvero dietro una sessione che simula un'altra persona.
type Impersonator struct {
	AccountID   string
	MemberID    string
	Email       string
	DisplayName string
}

// Real è chi ha aperto la sessione: l'amministratore durante una simulazione, altrimenti la
// persona stessa. Serve dove conta l'identità vera (audit dell'avvio e della fine, permesso di simulare).
func (p *Principal) Real() (accountID, memberID string) {
	if p.Impersonator != nil {
		return p.Impersonator.AccountID, p.Impersonator.MemberID
	}
	return p.AccountID, p.MemberID
}

// CanImpersonate dice se la sessione può simulare un utente: chi amministra l'organizzazione attiva,
// con il cookie (non con un token). Durante una simulazione vale ancora: Authenticate ha già
// ricontrollato che chi simula sia amministratore, quindi si passa da una persona all'altra.
func (p *Principal) CanImpersonate() bool {
	if p.TokenID != "" || p.TenantID == "" {
		return false
	}
	return p.Impersonator != nil || rbac.Has(p.Permissions, rbac.TenantAdmin)
}

// impersonated trasforma il Principal di chi amministra (real, già caricato da Authenticate) in
// quello della persona simulata. Se la simulazione non vale più la toglie dalla sessione e
// restituisce real: la richiesta prosegue come amministratore.
func (s *Service) impersonated(ctx context.Context, real *Principal, targetAccount string) (*Principal, error) {
	drop := func() (*Principal, error) {
		err := s.db.Global(ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "update sessions set impersonated_account_id = null, impersonation_read_only = false where id = $1", real.SessionID)
			return err
		})
		return real, err
	}
	if targetAccount == "" || real.TenantID == "" || !rbac.Has(real.Permissions, rbac.TenantAdmin) || targetAccount == real.AccountID {
		return drop()
	}
	p := &Principal{
		Preview: real.Preview, SessionID: real.SessionID, AccountID: targetAccount, AuthMethod: real.AuthMethod, MFA: real.MFA,
		Impersonator: &Impersonator{AccountID: real.AccountID, MemberID: real.MemberID, Email: real.Email, DisplayName: real.DisplayName},
	}
	var target *Membership
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "select email, display_name from accounts where id = $1", targetAccount).
			Scan(&p.Email, &p.DisplayName); err != nil {
			return err
		}
		all, err := memberships(ctx, tx, targetAccount)
		if err != nil {
			return err
		}
		// Solo l'organizzazione in cui si simula: le altre della persona non si vedono e non si aprono.
		for i := range all {
			if all[i].TenantID == real.TenantID && all[i].Active() {
				target = &all[i]
			}
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return drop()
	}
	if err != nil {
		return nil, err
	}
	if target == nil {
		return drop()
	}
	p.Tenants = []Membership{*target}
	if err := s.loadTenant(ctx, p, *target); err != nil {
		return nil, err
	}
	return p, nil
}

// StartImpersonation fa simulare alla sessione la persona indicata (un membro dell'organizzazione
// attiva). Durante una simulazione passa direttamente a un'altra persona. L'evento va nell'audit
// dell'organizzazione, a nome di chi amministra.
func (s *Service) StartImpersonation(ctx context.Context, p *Principal, memberID string, readOnly bool, ip netip.Addr) error {
	if p.Preview || !p.CanImpersonate() {
		return ErrImpersonateForbidden
	}
	if !uuidRe.MatchString(memberID) {
		return ErrImpersonateTarget
	}
	realAccount, realMember := p.Real()
	if memberID == realMember {
		return ErrImpersonateSelf
	}
	return s.db.InTenant(ctx, p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var account *string
		err := tx.QueryRow(ctx, `select account_id::text from members
			where id = $1 and status = 'active' and (access_until is null or access_until > now())`, memberID).Scan(&account)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && account == nil) {
			return ErrImpersonateTarget
		}
		if err != nil {
			return err
		}
		if *account == realAccount {
			return ErrImpersonateSelf
		}
		if _, err := tx.Exec(ctx, "update sessions set impersonated_account_id = $1, impersonation_read_only = $3 where id = $2", *account, p.SessionID, readOnly); err != nil {
			return err
		}
		return audit.Append(audit.WithImpersonator(ctx, ""), tx, audit.Event{Action: "auth.impersonation.start", EntityType: "member", EntityID: memberID,
			Payload: map[string]any{"read_only": readOnly}, ActorAccountID: realAccount, ActorMemberID: realMember, IP: ip})
	})
}

// StopImpersonation chiude la simulazione: la sessione torna quella di chi amministra.
// Senza una simulazione in corso non fa nulla.
func (s *Service) StopImpersonation(ctx context.Context, p *Principal, ip netip.Addr) error {
	if p.Impersonator == nil {
		return nil
	}
	return s.db.InTenant(ctx, p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "update sessions set impersonated_account_id = null, impersonation_read_only = false where id = $1", p.SessionID); err != nil {
			return err
		}
		return audit.Append(audit.WithImpersonator(ctx, ""), tx, audit.Event{Action: "auth.impersonation.stop", EntityType: "member", EntityID: p.MemberID,
			Payload: map[string]any{"read_only": p.Preview}, ActorAccountID: p.Impersonator.AccountID, ActorMemberID: p.Impersonator.MemberID, IP: ip})
	})
}
