package discovery

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	pgx "github.com/jackc/pgx/v5"

	dai "regia/internal/ai/discovery"
	"regia/internal/api/shared"
	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
	"regia/internal/platform/i18n"
)

// assistRequest è una richiesta all'assistente: ask (una domanda), stop (interromperla), tidy (riscrivere un argomento)
// o prepare (le domande di un incontro). Consent dice che chi chiede sa che il testo va al servizio AI.
type assistRequest struct {
	Tenant   string `json:"tenant"`
	Action   string `json:"action"`
	Consent  bool   `json:"consent"`
	Chat     string `json:"chat"`
	Text     string `json:"text"`
	OwnNotes bool   `json:"own_notes"`
	Company  bool   `json:"company"`
	Item     string `json:"item"`
	// Items sono le voci di cui la persona ha scelto di parlare, Open quelle che ha davanti sullo schermo; Reply dice che
	// il testo è la sua risposta a quelle voci.
	Items []string `json:"items"`
	Open  []string `json:"open"`
	Reply bool     `json:"reply"`
	// Seq è la domanda da interrompere (stop) nella conversazione Chat.
	Seq int `json:"seq"`
}

const (
	assistTime    = 160 * time.Second
	questionRunes = 2000
	historyTurns  = 6
)

// discoveryAssist chiede all'assistente di rispondere a una domanda sul materiale (ask), di riscrivere quello che si
// sa su un argomento (tidy) o di preparare le domande di un incontro (prepare). Niente viene cambiato: ciò che
// propone lo salva una persona. A una domanda l'assistente lavora dopo aver risposto alla pagina, che la rilegge. Una conversazione nuova chiede il consenso (consent) e lo conserva; le altre azioni lo chiedono ogni volta.
func (s *Server) discoveryAssist(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	w.Header().Set("Cache-Control", "private, no-store")
	limit := assistTime
	if s.Assistant != nil {
		limit = s.Assistant.TimeFor(r.Context(), p.TenantID, assistTime)
	}
	ctx, cancel := context.WithTimeout(r.Context(), limit)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(limit + 5*time.Second))
	e, err := s.discoverySession(r.WithContext(ctx), p)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	var in assistRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	if in.Tenant != p.TenantID || !engine.IsUUID(id) || s.Assistant == nil {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	a := &assistRun{s: s, e: e, id: id, in: in, limit: limit, run: &dai.Run{TenantID: p.TenantID, Actor: e.actor, Lang: s.MemberLang(r, p)}}
	switch in.Action {
	case "ask":
		assistReply(s, w, r, http.StatusOK, a.ask)
	case "stop":
		assistReply(s, w, r, http.StatusOK, a.stop)
	case "tidy":
		assistReply(s, w, r, http.StatusOK, a.tidy)
	case "prepare":
		assistReply(s, w, r, http.StatusOK, a.prepare)
	default:
		s.AiError(w, r, engine.ErrNotFound)
	}
}

// assistReply conserva il tipo di risposta di ogni azione e traduce nello stesso modo gli errori di accesso.
func assistReply[T any](s *Server, w http.ResponseWriter, r *http.Request, status int, run func() (T, error)) {
	out, err := run()
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = engine.ErrNotFound
		}
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, status, out)
}

// assistRun è una richiesta all'assistente: prima si legge, poi si chiama il modello, infine si ricontrollano i
// permessi e si registra il costo.
type assistRun struct {
	s   *Server
	e   *discoveryEnv
	id  string
	in  assistRequest
	run *dai.Run
	// limit è quanto si aspetta il modello.
	limit time.Duration
}

// open legge la testata, controlla l'accesso e quanto si può ancora spendere nel mese.
func (a *assistRun) open(tx pgx.Tx, write bool) (discoveryHead, error) {
	h, err := a.e.load(tx, a.id, false)
	if err != nil {
		return h, err
	}
	if h.Archived || write && (h.Access == "read" || !a.in.Consent) {
		return h, engine.ErrForbidden
	}
	state, err := dsc.LoadAssistant(a.e.ctx, tx, a.id)
	a.run.Room = state.Limit - state.Spent
	return h, err
}

// close registra il costo anche quando il modello non ha risposto bene; poi ricontrolla i permessi e salva con done.
func (a *assistRun) close(kind string, sources int, failure error, done func(pgx.Tx) error) error {
	a.e.ctx = context.WithoutCancel(a.e.ctx)
	if a.run.Tokens > 0 {
		err := a.s.discoveryTx(a.e, false, func(tx pgx.Tx) error {
			return dsc.AddUse(a.e.ctx, tx, a.id, kind, a.run.Cost, a.run.Tokens)
		})
		if err != nil {
			return err
		}
	}
	if failure != nil {
		return failure
	}
	return a.s.discoveryTx(a.e, false, func(tx pgx.Tx) error {
		if err := a.e.checkDiscoveryRights(tx); err != nil {
			return err
		}
		if _, err := a.e.load(tx, a.id, false); err != nil {
			return err
		}
		if done != nil {
			if err := done(tx); err != nil {
				return err
			}
		}
		return a.e.auditDiscovery(tx, a.id, "ai."+kind, assistantAudit{Tokens: a.run.Tokens, Sources: sources})
	})
}

// talk prepara le voci di cui si può ragionare e la bozza rimasta in sospeso.
func (a *assistRun) talk(tx pgx.Tx, past []dsc.Exchange) (*talkBook, error) {
	picture, err := dsc.LoadPicture(a.e.ctx, tx, a.id)
	if err != nil {
		return nil, err
	}
	notebook, err := dsc.LoadNotebook(a.e.ctx, tx, a.id)
	if err != nil {
		return nil, err
	}
	book := newTalkBook(picture, notebook.Decisions, a.e.p.DisplayName)
	book.talk.Focus, book.talk.Open, book.talk.Draft = book.codesOf(a.in.Items), book.codesOf(a.in.Open), book.draftOf(past)
	book.talk.Reply = a.in.Reply && len(book.talk.Focus) > 0
	return book, nil
}

// gather sceglie che cosa far leggere: il quaderno, le fonti e, se la conversazione lo prevede, ciò che Regia sa.
// Con talking le voci del quadro arrivano già a parte.
func (a *assistRun) gather(tx pgx.Tx, h discoveryHead, talking bool) (docs askDocs, page string, err error) {
	book, err := dsc.LoadNotebook(a.e.ctx, tx, a.id)
	if err != nil {
		return docs, "", err
	}
	sources, err := dsc.SourcesForAssistant(a.e.ctx, tx, a.id, a.in.OwnNotes)
	if err != nil {
		return docs, "", err
	}
	if a.in.Item != "" {
		page = pageTitle(book, sources, a.in.Item)
	}
	if !talking {
		picture, err := dsc.LoadPicture(a.e.ctx, tx, a.id)
		if err != nil {
			return docs, "", err
		}
		docs.addPicture(picture, i18n.T(i18n.Lang(a.e.ctx), "discovery.picture.name"))
	}
	docs.addNotebook(book)
	docs.addSources(sources, a.in.Item, dsc.Topics(a.in.Text))
	if a.in.Company {
		texts := make([]string, len(sources))
		for i, src := range sources {
			texts[i] = src.Title + " " + src.Body
		}
		company, err := a.s.companyFor(tx, a.e, h, a.in.Text, texts)
		if err != nil {
			return docs, "", err
		}
		docs.addCompany(company.Docs)
	}
	if len(docs.docs) == 0 {
		return docs, "", engine.InvalidValue("sources", "Non c’è ancora niente da leggere: scrivi una nota o carica un file.")
	}
	return docs, page, nil
}

func pageTitle(book dsc.Notebook, sources []dsc.AssistantSource, item string) string {
	if i := slices.IndexFunc(book.Topics, func(t dsc.Topic) bool { return t.ID == item }); i >= 0 {
		return book.Topics[i].Title
	}
	if i := slices.IndexFunc(sources, func(src dsc.AssistantSource) bool { return src.ID == item }); i >= 0 {
		return sources[i].Title
	}
	return ""
}

// checkDiscoveryRights: un ruolo o l’appartenenza possono essere revocati mentre il fornitore lavora.
func (e *discoveryEnv) checkDiscoveryRights(tx pgx.Tx) error {
	active, err := dsc.CurrentMemberStillActive(e.ctx, tx)
	if err != nil {
		return err
	}
	if !active {
		return engine.ErrForbidden
	}
	now, err := auth.MemberPermissions(e.ctx, tx, auth.Membership{TenantID: e.p.TenantID, MemberID: e.p.MemberID, MemberType: e.p.MemberType})
	if err != nil {
		return err
	}
	for _, perm := range e.actor.Permissions {
		if !slices.Contains(now, perm) {
			return engine.ErrForbidden
		}
	}
	return nil
}
