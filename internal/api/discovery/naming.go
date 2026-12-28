package discovery

import (
	"context"
	"errors"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	dai "regia/internal/ai/discovery"
	"regia/internal/ai/queue"
	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
	"regia/internal/platform/i18n"
)

const (
	namingTime = 10 * time.Minute
	// namingTries: dopo due tentativi resta il nome provvisorio, che si cambia a mano.
	namingTries = 2
)

// namingSlot: una proposta alla volta, perché è breve e non deve togliere posto alle letture.
var namingSlot = make(chan struct{}, 1)

// intentRequest è il nome o il problema scritti da una persona; assente ciò che non ha cambiato. Was sono i testi che aveva
// davanti: se nel frattempo un'altra persona li ha riscritti, il salvataggio si ferma.
type intentRequest struct {
	Title    *string `json:"title"`
	Goal     *string `json:"goal"`
	WasTitle string  `json:"was_title"`
	WasGoal  string  `json:"was_goal"`
}

// editIntent salva nome e problema. Una proposta di Regia arrivata mentre si scriveva non è un conflitto: vale la persona.
func editIntent(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *intentRequest) error {
	if in.Title == nil && in.Goal == nil {
		return engine.InvalidValue("title", "Indica che cosa cambia.")
	}
	if in.Title != nil {
		*in.Title = strings.TrimSpace(*in.Title)
		if !dsc.Valid(*in.Title, 160) {
			return engine.InvalidValue("title", "Indica il nome.")
		}
		if h.TitleBy == "person" && h.Title != in.WasTitle {
			return engine.ErrConflict
		}
	}
	if in.Goal != nil {
		*in.Goal = strings.TrimSpace(*in.Goal)
		if !dsc.Valid(*in.Goal, 2400) {
			return engine.InvalidValue("text", "Indica il problema.")
		}
		if h.GoalBy == "person" && h.Goal != in.WasGoal {
			return engine.ErrConflict
		}
	}
	return dsc.SetIntent(e.ctx, tx, h.ID, in.Title, in.Goal)
}

// nameSoon propone subito i nomi che mancano, senza aspettare il prossimo giro.
func (s *Server) nameSoon(ctx context.Context) {
	go func() {
		if err := s.nameDue(context.WithoutCancel(ctx)); err != nil {
			s.Log.Warn("nome delle Discovery", "error", err)
		}
	}()
}

// nameDue propone i nomi in attesa, uno alla volta; ognuno si prova una volta per giro.
func (s *Server) nameDue(ctx context.Context) error {
	if s.Assistant == nil {
		return nil
	}
	select {
	case namingSlot <- struct{}{}:
		defer func() { <-namingSlot }()
	default:
		return nil
	}
	seen, down := map[string]bool{}, map[string]bool{}
	for ctx.Err() == nil {
		due, err := dsc.DueNames(ctx, s.DB.Owner)
		if err != nil {
			return err
		}
		worked := false
		for _, d := range due {
			if seen[d.DiscoveryID] || down[d.TenantID] {
				continue
			}
			seen[d.DiscoveryID], worked = true, true
			err := s.nameOne(ctx, d)
			if errors.Is(err, errAiDown) {
				down[d.TenantID] = true
			} else if err != nil {
				return err
			}
		}
		if !worked {
			return nil
		}
	}
	return nil
}

// nameOne propone il nome di una Discovery a nome di chi l'ha cominciata.
func (s *Server) nameOne(ctx context.Context, d dsc.DueName) error {
	ctx, cancel := context.WithTimeout(queue.Background(ctx), namingTime)
	defer cancel()
	if d.Tries >= namingTries {
		return dsc.GiveUpName(ctx, s.DB.Owner, d)
	}
	actor, lang, err := s.Assistant.MemberActor(ctx, d.TenantID, d.MemberID)
	if errors.Is(err, ai.ErrForbidden) {
		return dsc.GiveUpName(ctx, s.DB.Owner, d)
	}
	if err != nil {
		return err
	}
	e := &discoveryEnv{ctx: i18n.WithLang(ctx, lang), actor: actor, p: &auth.Principal{TenantID: d.TenantID, MemberID: d.MemberID, AccountID: actor.AccountID, MemberType: "standard"}}
	run := &dai.Run{TenantID: d.TenantID, Actor: actor, Lang: lang}
	in, ok, err := s.claimName(e, d, run)
	if err != nil && ignoreGone(err) == nil {
		return dsc.GiveUpName(ctx, s.DB.Owner, d)
	}
	if err != nil || !ok {
		return err
	}
	defer s.keepLease(ctx, func(ctx context.Context) error { return dsc.KeepName(ctx, s.DB.Owner, d) })()
	found, failure := s.discoveryAI().Name(e.ctx, run, in)
	e.ctx = context.WithoutCancel(e.ctx)
	return s.finishName(e, d, run, found, failure)
}

// claimName prende la proposta e raccoglie il racconto o, se manca, i testi comuni.
func (s *Server) claimName(e *discoveryEnv, d dsc.DueName, run *dai.Run) (in dai.NamingInput, ok bool, err error) {
	err = s.discoveryTx(e, false, func(tx pgx.Tx) error {
		h, err := e.writable(tx, d.DiscoveryID, false)
		if err != nil {
			return err
		}
		if ok, err = dsc.ClaimName(e.ctx, tx, d.DiscoveryID); err != nil || !ok {
			return err
		}
		if in.Goal = h.Goal; in.Goal == "" {
			sources, err := dsc.SourcesForAssistant(e.ctx, tx, d.DiscoveryID, false)
			if err != nil {
				return err
			}
			for _, src := range sources {
				in.Texts = append(in.Texts, dai.NamingText{Title: src.Title, Body: src.Body})
			}
		}
		state, err := dsc.LoadAssistant(e.ctx, tx, d.DiscoveryID)
		run.Room = state.Limit - state.Spent
		return err
	})
	return in, ok && err == nil, err
}

// finishName salva la proposta con il suo costo. Se il servizio AI non risponde si riprova più tardi; una risposta
// inutilizzabile si ritenta al giro dopo.
func (s *Server) finishName(e *discoveryEnv, d dsc.DueName, run *dai.Run, found dai.Naming, failure error) error {
	err := s.discoveryTx(e, false, func(tx pgx.Tx) error {
		if run.Cost > 0 || run.Tokens > 0 {
			if err := dsc.AddUse(e.ctx, tx, d.DiscoveryID, "name", run.Cost, run.Tokens); err != nil {
				return err
			}
		}
		if failure != nil {
			return nil
		}
		ok, err := dsc.ProposeIntent(e.ctx, tx, d.DiscoveryID, found.Title, found.Goal)
		if err != nil || !ok {
			return err
		}
		return e.auditDiscovery(tx, d.DiscoveryID, "ai.name", assistantAudit{Tokens: run.Tokens})
	})
	switch {
	case ignoreGone(err) != nil:
		return err
	case failure == nil:
		return nil
	case waitsForAI(failure, run):
		if err := dsc.PauseName(e.ctx, s.DB.Owner, d); err != nil {
			return err
		}
		return errAiDown
	case errors.Is(failure, dai.ErrAnswer) && d.Tries+1 < namingTries:
		return nil
	default:
		return dsc.GiveUpName(e.ctx, s.DB.Owner, d)
	}
}
