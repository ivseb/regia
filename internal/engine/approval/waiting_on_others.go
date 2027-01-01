package approval

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
)

// «In attesa di altri»: le firme e le approvazioni che ho chiesto io e che
// aspettano qualcuno. Prima chi mandava un documento in revisione non aveva un posto dove vedere cosa
// stava aspettando, da quando e da chi; il sollecito stava solo sui cancelli di fase.

// WaitingItem è una richiesta di approvazione aperta che l'attore ha chiesto.
type WaitingItem struct {
	RequestID  string     `json:"request_id"`
	ElementID  string     `json:"element_id"`
	ElementKey string     `json:"element_key"`
	Title      string     `json:"title"`
	Stage      string     `json:"stage"`
	Subject    string     `json:"subject"`
	Since      time.Time  `json:"since"`
	DueAt      *time.Time `json:"due_at"`
	Overdue    bool       `json:"overdue"`
	RemindedAt *time.Time `json:"reminded_at"`
	// Who: i nomi di chi deve decidere adesso (persone, gruppi, organi).
	Who []string `json:"who"`
	// OnMe: tra chi deve decidere adesso c'è l'attore stesso (anche per un gruppo, un organo con voto o una
	// delega) e può decidere. Una richiesta che aspetta me non è «in attesa di altri»; ma chi l'ha
	// chiesta di solito non la decide, e allora resta qui: altrimenti non si leggerebbe da nessuna parte.
	OnMe bool `json:"on_me"`
}

// WaitingOn elenca le richieste di approvazione aperte chieste dall'attore (con un elemento, o un trasferimento tra
// due aree: allora senza chiave), dalla più vecchia. Chi le ha chieste può sempre sollecitarle (mayRemind).
func (s *Service) WaitingOn(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]WaitingItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := policysql.New(tx).WaitingRequests(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]WaitingItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, WaitingItem{RequestID: r.RequestID, ElementID: r.ElementID, ElementKey: r.ElementKey, Title: r.Title,
			Stage: r.Stage, Subject: r.Subject, Since: r.RequestedAt, DueAt: r.DueAt, RemindedAt: r.RemindedAt,
			Overdue: r.DueAt != nil && r.DueAt.Before(now)})
	}
	for i := range out {
		members, groups, bodies, err := activeAssignees(ctx, tx, out[i].RequestID)
		if err != nil {
			return nil, err
		}
		if out[i].Who, err = deciderNames(ctx, tx, members, groups, bodies); err != nil {
			return nil, err
		}
		if out[i].OnMe, err = actorAmong(ctx, tx, actor.MemberID, members, groups, bodies); err != nil {
			return nil, err
		}
		if out[i].OnMe && !AdminDecides(actor) {
			if out[i].OnMe, err = mayDecideOwn(ctx, tx, out[i].RequestID, actor.MemberID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// mayDecideOwn: chi ha chiesto l'approvazione può anche deciderla, perché nell'organizzazione c'è una sola persona
// attiva o perché chi apre le richieste può approvarle (excludedWhy).
func mayDecideOwn(ctx context.Context, tx pgx.Tx, requestID, memberID string) (bool, error) {
	return policysql.New(tx).MayDecideOwnRequest(ctx, policysql.MayDecideOwnRequestParams{RequestID: requestID, MemberID: memberID})
}

// actorAmong dice se la persona è tra chi deve decidere: per nome, per un suo gruppo o per un organo in cui vota.
func actorAmong(ctx context.Context, tx pgx.Tx, memberID string, members, groups, bodies []string) (bool, error) {
	for _, m := range members {
		if m == memberID {
			return true, nil
		}
	}
	ok, err := policysql.New(tx).ActorAmongDeciders(ctx, policysql.ActorAmongDecidersParams{MemberID: memberID, Groups: groups, Bodies: bodies})
	return ok != nil && *ok, err
}

// deciderNames dà i nomi leggibili di persone, gruppi e organi (le persone prima, in ordine alfabetico).
func deciderNames(ctx context.Context, tx pgx.Tx, members, groups, bodies []string) ([]string, error) {
	names, err := policysql.New(tx).DeciderNames(ctx, policysql.DeciderNamesParams{Members: members, Groups: groups, Bodies: bodies})
	if names == nil {
		names = []string{}
	}
	return names, err
}

// mayRemindAsProjectManager: per un documento controllato (soggetto kb_document) può sollecitare anche chi
// è project manager o PMO di un elemento che il documento documenta (di solito il progetto del piano
// documentale): è lui che aspetta i documenti, anche se non li ha mandati lui in revisione.
func mayRemindAsProjectManager(ctx context.Context, tx pgx.Tx, memberID, elementID string) (bool, error) {
	if memberID == "" || elementID == "" {
		return false, nil
	}
	return policysql.New(tx).ProjectManagerOfDocumented(ctx, policysql.ProjectManagerOfDocumentedParams{ElementID: elementID, MemberID: memberID})
}

// Powers dice se l'attore può sollecitare e ritirare la richiesta (per chi non legge l'elemento, come
// l'autore di un documento dal portale: la richiesta è sua).
func (s *Service) Powers(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (remind, withdraw bool, err error) {
	w, err := loadWithdraw(ctx, tx, requestID, false)
	if err != nil {
		return false, false, err
	}
	if remind, err = s.mayRemind(ctx, tx, actor, w); err != nil {
		return false, false, err
	}
	withdraw, err = mayWithdraw(ctx, tx, actor, w)
	return remind, withdraw, err
}

// fillWho dà un nome ai passi in attesa che non lo hanno ancora: un passo non ancora attivo non ha gli
// assegnatari calcolati, e la scheda diceva solo «Approvatore del documento». Si legge chi ha oggi il ruolo
// sulla richiesta, come fa la riassegnazione (approverLabelSQL). Una persona o un organo restano com'erano.
func (s *Service) fillWho(ctx context.Context, tx pgx.Tx, reqs []RequestView) error {
	for i := range reqs {
		if reqs[i].Status != "pending" {
			continue
		}
		for j := range reqs[i].Steps {
			st := &reqs[i].Steps[j]
			if st.Decision != "pending" || strings.Contains(st.Approver, " · ") {
				continue
			}
			var label string // SQL testuale: approverLabelSQL è un frammento condiviso (reassign.go)
			if err := tx.QueryRow(ctx, approverLabelSQL, st.ID).Scan(&label); err != nil {
				return err
			}
			if strings.Contains(label, " · ") {
				st.Approver = label
			}
		}
	}
	return nil
}

// SignersNow: i nomi di chi deve decidere adesso una richiesta di approvazione (persone, gruppi, organi).
func (s *Service) SignersNow(ctx context.Context, tx pgx.Tx, requestID string) ([]string, error) {
	members, groups, bodies, err := activeAssignees(ctx, tx, requestID)
	if err != nil {
		return nil, err
	}
	return deciderNames(ctx, tx, members, groups, bodies)
}
