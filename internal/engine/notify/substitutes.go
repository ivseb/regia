package notify

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
)

// KindDelegation: sostituti per assenza (docs/development/substitutes.md). Eventi nel payload:
//   - named: chi si assenta ({member}) ti ha nominato sostituto dal {from} al {to};
//   - named_by: chi amministra ({actor}) ti ha nominato sostituto di {member};
//   - revoked: la sostituzione è stata revocata.
//
// Non è legata a un elemento (element_id nullo): apre il Profilo, dove il sostituto vede chi
// sostituisce. Le date nel payload sono AAAA-MM-GG e si scrivono nella lingua di chi riceve.
const KindDelegation = "delegation"

func init() {
	Kinds = append(Kinds, KindDelegation)
	i18n.Register(map[string]i18n.Msg{
		"notify.delegation.named": {It: "{member} ti ha nominato sostituto dal {from} al {to}{scope_suffix}",
			En: "{member} named you as their substitute from {from} to {to}{scope_suffix}"},
		"notify.delegation.named_by": {It: "{actor} ti ha nominato sostituto di {member} dal {from} al {to}{scope_suffix}",
			En: "{actor} named you as {member}'s substitute from {from} to {to}{scope_suffix}"},
		"notify.delegation.revoked": {It: "Non sostituisci più {member} dal {from} al {to}: la sostituzione è stata revocata",
			En: "You no longer substitute for {member} from {from} to {to}: the substitution was revoked"},
		"notify.delegation":            {It: "Sostituzione di {member} dal {from} al {to}", En: "Substitution for {member} from {from} to {to}"},
		"notify.delegation.scope.all":  {It: " (per tutto)", En: " (for everything)"},
		"notify.delegation.scope.none": {It: " (per le approvazioni)", En: " (for approvals)"},
	})
}

// DelegationNotice è una sostituzione da avvisare al sostituto.
type DelegationNotice struct {
	ActorID  string // chi ha nominato o revocato
	FromID   string // chi si assenta
	FromName string
	ToID     string // il sostituto, destinatario
	Scope    string // approvals | all
	From, To string // primo e ultimo giorno, AAAA-MM-GG
}

// DelegationNamed avvisa il sostituto della nomina, nella sua lingua.
func DelegationNamed(ctx context.Context, tx pgx.Tx, n DelegationNotice) error {
	ev := "named"
	if n.ActorID != "" && n.ActorID != n.FromID {
		ev = "named_by"
	}
	return emitDelegation(ctx, tx, ev, n)
}

// DelegationRevoked avvisa il sostituto della revoca (se a revocare non è lui stesso).
func DelegationRevoked(ctx context.Context, tx pgx.Tx, n DelegationNotice) error {
	return emitDelegation(ctx, tx, "revoked", n)
}

func emitDelegation(ctx context.Context, tx pgx.Tx, event string, n DelegationNotice) error {
	if n.ToID == "" || n.ToID == n.ActorID {
		return nil
	}
	p := map[string]any{"event": event, "member_id": n.FromID, "member": n.FromName, "scope": n.Scope, "from": n.From, "to": n.To}
	if event == "named_by" {
		var name string
		if err := tx.QueryRow(ctx, "select display_name from members where id = $1", n.ActorID).Scan(&name); err == nil {
			p["actor"] = name
		}
	}
	_, err := EmitDirect(ctx, tx, KindDelegation, []string{n.ToID}, p)
	return err
}

// describeDelegation è il testo delle notifiche KindDelegation, nella lingua di chi le riceve.
func describeDelegation(lang string, it Item, p i18n.P) string {
	str := func(k string) string { s, _ := it.Payload[k].(string); return s }
	if a := str("actor"); a != "" {
		p["actor"] = a // chi ha nominato: la notifica non ha un autore proprio
	}
	p["from"], p["to"] = dayIn(lang, str("from")), dayIn(lang, str("to"))
	p["scope_suffix"] = i18n.T(lang, "notify.delegation.scope.none")
	if str("scope") == "all" {
		p["scope_suffix"] = i18n.T(lang, "notify.delegation.scope.all")
	}
	return byEvent(lang, "notify.delegation", eventOf(it), p)
}

// dayIn scrive un giorno AAAA-MM-GG nella lingua indicata.
func dayIn(lang, iso string) string {
	d, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	if lang == i18n.En {
		return d.Format("2 Jan 2006")
	}
	return d.Format("02/01/2006")
}

// DelegationLink è il percorso dell'interfaccia che apre la notifica (per le email).
func DelegationLink() string { return "/profile#sostituti" }
