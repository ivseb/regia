package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Passaggi riservati a un ruolo (Reserved, transitions.go).
//
// Un passaggio con ruoli indicati lo esegue chi ha uno di quei ruoli sull'elemento. Prima chi non
// l'aveva non vedeva nulla: né il pulsante né a chi spettasse, e chi amministra, che pure può forzarlo
// (mayRun), non aveva modo di farlo dalla scheda. Ora la scheda li riceve a parte:
//
//   - chi amministra l'organizzazione li forza, come la decisione d'ufficio delle approvazioni: la
//     scheda chiede la motivazione (CommentRequired), i gate e le condizioni restano validi, l'audit
//     segna «override» con la motivazione. Il server non la pretende: script e integrazioni che
//     forzano da amministratore senza commento continuano a funzionare;
//   - gli altri leggono a chi spetta il passaggio.
//
// Restano fuori da Available: «Da fare», le board e le automazioni continuano a proporre a ciascuno
// solo i passaggi suoi.

// reservedFor descrive a chi spetta un passaggio: i ruoli con chi li ricopre sull'elemento
// («Responsabile dell'incidente · Anna Moretti; Team»).
func reservedFor(ctx context.Context, tx pgx.Tx, elementID string, roles []string) (string, error) {
	var out string
	err := tx.QueryRow(ctx, `
		select coalesce(string_agg(x.label, '; ' order by x.ord), '') from (
			select k.ord, coalesce(r.name, k.key) || coalesce(' · ' || (
				select string_agg(coalesce(m.display_name, 'gruppo ' || g.name, u.name), ', ' order by coalesce(m.display_name, g.name, u.name))
				from role_assignments sh
				left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
				left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
				left join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.holder_unit_id
				where sh.element_id = $1 and sh.role_id = r.id and assignment_active(sh.valid_from, sh.expires_at)), '') as label
			from unnest($2::text[]) with ordinality k(key, ord)
			left join roles r on r.key = k.key
		) x`, elementID, roles).Scan(&out)
	return out, err
}
