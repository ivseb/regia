package change

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/change/internal/changemgmtsql"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/audit"
)

// ScopeTarget è un bersaglio del perimetro di un change: l'applicazione, con servizio, versione e ambiente se noti, a cui l'autorizzazione si riferisce.
type ScopeTarget struct {
	Digest      string `json:"digest,omitempty"`
	Title       string `json:"title,omitempty"`
	Application string `json:"application"`
	Service     string `json:"service,omitempty"`
	Version     string `json:"version,omitempty"`
	Environment string `json:"environment,omitempty"`
	Origin      string `json:"origin,omitempty"`
}

// ScopeRevision è una revisione passata del perimetro, con chi l'ha presentata e quando, e quando è stata concessa l'autorizzazione.
type ScopeRevision struct {
	Admin     bool          `json:"admin,omitempty"`
	Revision  int           `json:"revision"`
	Legacy    bool          `json:"legacy"`
	Submitted time.Time     `json:"submitted_at"`
	Granted   *time.Time    `json:"granted_at,omitempty"`
	By        string        `json:"by,omitempty"`
	Reason    string        `json:"reason,omitempty"`
	Targets   []ScopeTarget `json:"targets"`
}

// Scope è il perimetro dell'autorizzazione di un change: i bersagli correnti e la storia delle revisioni. Review non è vuoto
// se il perimetro è da riesaminare. MayReset e MayConfirm dicono se chi guarda può riaprire la preparazione o confermare;
// Stamp cambia a ogni modifica e serve a non decidere su dati superati.
type Scope struct {
	Revision   int             `json:"revision"`
	Review     string          `json:"review,omitempty"`
	Targets    []ScopeTarget   `json:"targets"`
	History    []ScopeRevision `json:"history"`
	MayReset   bool            `json:"may_reset"`
	MayConfirm bool            `json:"may_confirm"`
	Stamp      string          `json:"stamp"`
	request    string
}

func beginScope(ctx context.Context, tx pgx.Tx, id, member string) error {
	return changemgmtsql.New(tx).BeginScope(ctx, changemgmtsql.BeginScopeParams{ID: id, Member: member})
}

// guardScope rifiuta la firma se il perimetro è cambiato dopo l'invio dell'autorizzazione. Il controllo vale per ciascuna firma, anche prima del quorum.
func guardScope(ctx context.Context, tx pgx.Tx, element, stage string) error {
	if stage != PhaseInAuthorization || element == "" {
		return nil
	}
	stale, err := changemgmtsql.New(tx).ScopeStale(ctx, &element)
	if err != nil {
		return err
	}
	if stale {
		return engine.Invalid("scope", "Il perimetro del change è cambiato. Ritira la richiesta e invia la nuova revisione prima di decidere.")
	}
	return nil
}

// scope compone il perimetro del change con la storia delle revisioni. La proiezione degli id usa sempre i diritti di oggi, anche per la storia.
func (s *Service) scope(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, id string) (*Scope, error) {
	v := &Scope{History: []ScopeRevision{}, Targets: []ScopeTarget{}}
	rows, err := changemgmtsql.New(tx).ScopeVersions(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		r := ScopeRevision{Revision: int(row.Revision), Legacy: row.Legacy, Submitted: row.SubmittedAt, By: row.By, Admin: row.Admin, Reason: row.Reason}
		if row.GrantedAt.Valid {
			r.Granted = &row.GrantedAt.Time
		}
		if err := json.Unmarshal(row.Targets, &r.Targets); err != nil {
			return nil, err
		}
		v.Revision, v.Review, v.Stamp = int(row.CurrentRevision), row.Review, row.Stamp
		if r.Revision == 0 {
			v.Targets = r.Targets
		} else {
			v.History = append(v.History, r)
		}
	}
	if v.Review == "" || el.State == PhaseRegistered || el.State == PhaseRejected || el.State == PhaseCancelled {
		v.Review = ""
		return v, nil
	}
	if engine.ActsAsAdmin(a) && el.State != PhaseInAuthorization {
		v.MayConfirm = true
	}
	if el.State == PhaseInAuthorization && s.ap != nil {
		if v.request, err = changemgmtsql.New(tx).PendingApprovalRequest(ctx, changemgmtsql.PendingApprovalRequestParams{ElementID: &el.ID, Stage: PolicyStage}); err != nil {
			return nil, err
		}
		if v.request != "" {
			_, v.MayReset, err = s.ap.Powers(ctx, tx, a, v.request)
		}
	} else if el.State == PhaseAuthorized || el.State == PhaseInExecution {

		v.MayReset, err = engine.HasRole(ctx, tx, el.ID, a.MemberID, []string{RoleChangeManager})
		v.MayReset = v.MayReset || v.MayConfirm
	}
	return v, err
}

// ReviewInput è la richiesta di riesame del perimetro: Revision e Stamp devono essere quelli letti, Reason (al più 500 caratteri) è obbligatoria.
// Con Confirm l'amministratore conferma l'autorizzazione già data invece di riaprire la preparazione.
type ReviewInput struct {
	Revision int    `json:"revision"`
	Stamp    string `json:"stamp"`
	Reason   string `json:"reason"`
	Confirm  bool   `json:"confirm"`
}

// Review riapre la preparazione. Solo l'amministratore può assumersi una nuova
// decisione motivata su un change già autorizzato, senza riutilizzare la firma.
func (s *Service) Review(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in ReviewInput) (*View, error) {
	el, id, err := s.resolve(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len([]rune(in.Reason)) > 500 {
		return nil, engine.Invalid("reason", "Indica la motivazione in un massimo di 500 caratteri.")
	}
	if err = changemgmtsql.New(tx).LockChangeForReview(ctx, id); err != nil {
		return nil, err
	}
	el, _, err = s.resolve(ctx, tx, a, el.ID)
	if err != nil {
		return nil, err
	}
	cur, err := s.scope(ctx, tx, a, el, id)
	if err != nil {
		return nil, err
	}
	if cur.Review == "" || cur.Revision != in.Revision || cur.Stamp != in.Stamp {
		return nil, engine.Invalid("scope", "Perimetro aggiornato. Ricarica e verifica i dati.")
	}
	if in.Confirm {
		if !cur.MayConfirm {
			return nil, engine.ErrForbidden
		}
		err = devsecops.SetChangeAuthorized(ctx, tx, a, id, devsecops.ChangeViaOwner, "amministratore")
	} else {
		if !cur.MayReset {
			return nil, engine.ErrForbidden
		}
		if cur.request != "" {
			err = s.ap.Withdraw(ctx, tx, a, cur.request, in.Reason)
		} else {
			err = s.eng.ReturnForReview(ctx, tx, a, el.ID, el.State, PhaseRegistered, in.Reason)
		}
	}
	if err != nil {
		return nil, err
	}
	if err = audit.AppendPayload(ctx, tx, audit.Event{Action: "devsecops.change.scope_review", EntityType: TypeKey, EntityID: el.ID, ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP},
		scopeReviewAudit{Revision: in.Revision, Reason: in.Reason, ByAdmin: in.Confirm, Stamp: cur.Stamp}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, a, el.ID)
}
