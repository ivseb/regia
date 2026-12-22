package access

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/access/internal/accesssql"
	"regia/internal/platform/db"
)

// Passi dell'import dei conti: normalizzazione delle righe, lettura dei conti noti e scritture raccolte.

// ImportCounts riassume un import: è il contenuto della colonna counts e del registro.
type ImportCounts struct {
	Added     int `json:"added"`
	Removed   int `json:"removed"`
	Changed   int `json:"changed"`
	Unchanged int `json:"unchanged"`
	Unmatched int `json:"unmatched"`
	Verified  int `json:"verified"`
	Total     int `json:"total"`
}

// mergeIncoming normalizza i conti dell'import: righe ripetute diventano un conto solo, con i ruoli uniti.
func mergeIncoming(accounts []AccountIn) (map[string]*AccountIn, []string, error) {
	incoming := map[string]*AccountIn{}
	order := []string{}
	for i := range accounts {
		x := accounts[i]
		x.Account = strings.TrimSpace(x.Account)
		x.Email = strings.ToLower(strings.TrimSpace(x.Email))
		x.Name = strings.Join(strings.Fields(x.Name), " ")
		if x.Account == "" {
			x.Account = x.Email
		}
		if x.Account == "" || len(x.Account) > 300 || len(x.Email) > 320 || len(x.Name) > 300 {
			// Params è la mappa dei parametri di traduzione dell'errore di convalida del nucleo.
			return nil, nil, &engine.ValidationError{Code: "validation.access.account_invalid", Field: "accounts",
				Msg: "conto senza identificativo o con campi troppo lunghi", Params: map[string]any{"row": i + 1}}
		}
		roles := []string{}
		for _, r := range x.Roles {
			if r = strings.TrimSpace(r); r != "" && len(r) <= 200 && !slices.Contains(roles, r) {
				roles = append(roles, r)
			}
		}
		k := strings.ToLower(x.Account)
		if prev, ok := incoming[k]; ok {
			for _, r := range roles {
				if !slices.Contains(prev.Roles, r) {
					prev.Roles = append(prev.Roles, r)
				}
			}
			prev.Privileged = prev.Privileged || x.Privileged
			continue
		}
		x.Roles = roles
		incoming[k] = &x
		order = append(order, k)
	}
	return incoming, order, nil
}

// knownAccounts legge, bloccandoli, i conti già noti dell'applicazione (per chiave in minuscolo).
func knownAccounts(ctx context.Context, tx pgx.Tx, appID string) (map[string]*existing, error) {
	rows, err := accesssql.New(tx).LockAppAccounts(ctx, appID)
	if err != nil {
		return nil, err
	}
	have := map[string]*existing{}
	for _, r := range rows {
		have[strings.ToLower(r.AccountKey)] = &existing{id: r.ID, key: r.AccountKey, email: r.Email, name: r.DisplayName, status: r.Status,
			roles: r.Roles, privileged: r.Privileged, last: r.LastLoginAt, member: r.MemberID}
	}
	return have, nil
}

// membersByEmail abbina le email dell'import alle persone di Regia.
func membersByEmail(ctx context.Context, tx pgx.Tx, incoming map[string]*AccountIn, order []string) (map[string]string, error) {
	emails := []string{}
	for _, k := range order {
		if em := incoming[k].Email; em != "" {
			emails = append(emails, em)
		}
	}
	members := map[string]string{}
	if len(emails) == 0 {
		return members, nil
	}
	rows, err := accesssql.New(tx).MembersByEmail(ctx, emails)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		members[r.Email] = r.ID
	}
	return members, nil
}

// accountWrites raccoglie le scritture di un import: i conti da inserire, aggiornare o togliere e gli eventi dello
// storico. Prima partono i conti, poi gli eventi che citano i conti appena inseriti.
type accountWrites struct {
	app, importID string
	actor         *string
	insert        []accesssql.InsertAppAccountParams
	update        []accesssql.UpdateAppAccountParams
	remove        []string
	events        []accesssql.InsertAccountEventParams
}

func (w *accountWrites) event(accountID *string, key, ev string, roles []string) {
	if roles == nil {
		roles = []string{}
	}
	w.events = append(w.events, accesssql.InsertAccountEventParams{ApplicationID: w.app, AccountID: accountID, AccountKey: key,
		ImportID: &w.importID, Event: ev, Roles: roles, ActorMemberID: w.actor})
}

// merge confronta un conto dell'import con quello noto e accoda le scritture e i conteggi.
func (w *accountWrites) merge(x *AccountIn, cur *existing, members map[string]string, res *ImportResult) {
	var member *string
	if id, ok := members[x.Email]; ok && x.Email != "" {
		member = &id
	} else {
		res.Unmatched++
	}
	if cur == nil {
		id := db.NewID()
		w.insert = append(w.insert, accesssql.InsertAppAccountParams{ID: id, ApplicationID: w.app, AccountKey: x.Account, Email: x.Email,
			DisplayName: x.Name, Roles: x.Roles, Privileged: x.Privileged, LastLoginAt: x.LastLoginAt, MemberID: member})
		w.event(&id, x.Account, "added", x.Roles)
		res.Added++
		return
	}
	added, removed := diff(cur.roles, x.Roles), diff(x.Roles, cur.roles)
	changed := cur.status != "active" || len(added) > 0 || len(removed) > 0 || cur.email != x.Email || cur.name != x.Name ||
		cur.privileged != x.Privileged || !sameStr(cur.member, member)
	id := cur.id
	w.update = append(w.update, accesssql.UpdateAppAccountParams{ID: id, AccountKey: x.Account, Email: x.Email, DisplayName: x.Name,
		Roles: x.Roles, Privileged: x.Privileged, LastLoginAt: x.LastLoginAt, MemberID: member})
	if cur.status != "active" {
		w.event(&id, x.Account, "reappeared", x.Roles)
	} else {
		if len(added) > 0 {
			w.event(&id, x.Account, "roles_added", added)
		}
		if len(removed) > 0 {
			w.event(&id, x.Account, "roles_removed", removed)
		}
	}
	if changed {
		res.Changed++
	} else {
		res.Unchanged++
	}
}

// removeMissing segna rimossi i conti attivi che l'import completo non porta più.
func (w *accountWrites) removeMissing(have map[string]*existing, incoming map[string]*AccountIn, res *ImportResult) {
	for k, cur := range have {
		if _, ok := incoming[k]; ok || cur.status != "active" {
			continue
		}
		id := cur.id
		w.remove = append(w.remove, id)
		w.event(&id, cur.key, "removed", cur.roles)
		res.Removed++
	}
}

// send scrive i conti: inserimenti, aggiornamenti e rimozioni, ciascuno in un solo invio.
func (w *accountWrites) send(ctx context.Context, q *accesssql.Queries) error {
	if len(w.insert) > 0 {
		if err := q.InsertAppAccount(ctx, w.insert).Close(); err != nil {
			return err
		}
	}
	if len(w.update) > 0 {
		if err := q.UpdateAppAccount(ctx, w.update).Close(); err != nil {
			return err
		}
	}
	if len(w.remove) > 0 {
		return q.RemoveAppAccount(ctx, w.remove).Close()
	}
	return nil
}
