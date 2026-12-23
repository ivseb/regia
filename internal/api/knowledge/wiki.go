package knowledge

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/ai/queue"
	"regia/internal/ai/wiki"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/knowledge"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

func (s *Server) wikiRoutes(mux *http.ServeMux) {
	const b = "/api/v1/wiki"
	mux.HandleFunc("GET "+b, shared.InTenant(s.wikiHome))
	mux.HandleFunc("GET "+b+"/log", shared.InTenant(s.wikiLog))
	mux.HandleFunc("GET "+b+"/export", shared.InTenant(s.wikiExport))
	mux.HandleFunc("PUT "+b+"/settings", shared.InTenant(s.wikiSettings))
	mux.HandleFunc("POST "+b+"/refresh", shared.InTenant(s.wikiRefresh))
	mux.HandleFunc("POST "+b+"/add", shared.InTenant(s.wikiAdd))
	mux.HandleFunc("POST "+b+"/pages", shared.InTenant(s.wikiCreate))
	mux.HandleFunc("GET "+b+"/pages/{id}", shared.InTenant(s.wikiGet))
	mux.HandleFunc("PUT "+b+"/pages/{id}", shared.InTenant(s.wikiSave))
	mux.HandleFunc("DELETE "+b+"/pages/{id}", shared.InTenant(s.wikiDelete))
	mux.HandleFunc("GET "+b+"/pages/{id}/history", shared.InTenant(s.wikiHistory))
	mux.HandleFunc("GET "+b+"/pages/{id}/versions/{n}", shared.InTenant(s.wikiVersion))
	mux.HandleFunc("POST "+b+"/pages/{id}/restore", shared.InTenant(s.wikiRestore))
	mux.HandleFunc("POST "+b+"/pages/{id}/share", shared.InTenant(s.wikiShare))
	mux.HandleFunc("POST "+b+"/pages/{id}/shares", shared.InTenant(s.wikiAddShares))
	mux.HandleFunc("DELETE "+b+"/pages/{id}/shares/{share}", shared.InTenant(s.wikiRemoveShare))
	mux.HandleFunc("GET "+b+"/pages/{id}/export", shared.InTenant(s.wikiExportPage))
	mux.HandleFunc("POST "+b+"/pages/{id}/promote", shared.InTenant(s.wikiPromote))
	mux.HandleFunc("POST "+b+"/revisions/{id}/undo", shared.InTenant(s.wikiUndo))
}

// wikiTx esegue fn nella transazione della persona e scrive la risposta.
func (s *Server) wikiTx(w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (any, error)) {
	if p.MemberID == "" {
		shared.WriteProblem(w, r, http.StatusForbidden, "wiki.no_member", "la wiki è di chi lavora nell'organizzazione")
		return
	}
	var out any
	err := s.Assistant.WikiTx(r.Context(), p.TenantID, p.MemberID, readOnly, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	if err != nil {
		s.wikiError(w, r, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	shared.WriteJSON(w, status, out)
}

func (s *Server) wikiError(w http.ResponseWriter, r *http.Request, err error) {
	var we *wiki.Error
	if errors.As(err, &we) {
		shared.ProblemField(w, r, we.Status, we.Code, we.Msg, we.Field)
		return
	}
	s.AiError(w, r, err)
}

type wikiAI struct {
	// Ready: l'aggiornamento con l'AI si può fare (AI accesa, modello con strumenti).
	Ready  bool `json:"ready"`
	Masked bool `json:"masked"`
}

func (s *Server) wikiHomeView(ctx context.Context, tx pgx.Tx, actor engine.Actor) (any, error) {
	pages, err := wiki.List(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	shared := []wiki.Summary{}
	if actor.Has("element.read") {
		if shared, err = wiki.SharedWithMe(ctx, tx, actor.MemberID); err != nil {
			return nil, err
		}
	}
	st, err := wiki.GetState(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	ready, err := s.Assistant.WikiReady(ctx, tx)
	if err != nil {
		return nil, err
	}
	status, err := s.Assistant.StatusFor(ctx, tx)
	if err != nil {
		return nil, err
	}
	return wikiHome{AI: wikiAI{Ready: ready, Masked: status.Masked}, ContextTokens: ai.WikiContextChars / 4, Pages: pages, Shared: shared, State: st}, nil
}

// wikiHome restituisce la wiki personale di chi chiama: le sue pagine, quelle condivise con lui, lo stato e la disponibilità dell'assistente.
func (s *Server) wikiHome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.wikiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.wikiHomeView(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// wikiLog elenca le ultime 100 modifiche alla wiki personale, le più recenti per prime.
func (s *Server) wikiLog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.wikiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		list, err := wiki.Log(r.Context(), tx, p.MemberID, 100)
		return listOf(list), err
	})
}

// wikiReadable legge una pagina della persona o condivisa con lei. Le pagine condivise le
// leggono le persone che lavorano negli spazi, non i richiedenti del portale (lo dice anche la
// RLS della migrazione 0160).
func wikiReadable(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*wiki.Page, error) {
	pg, err := wiki.Get(ctx, tx, actor.MemberID, id)
	if err != nil {
		return nil, err
	}
	if !pg.Mine && !actor.Has("element.read") {
		return nil, wiki.ErrNotFound
	}
	return pg, nil
}

// wikiPageView è la pagina con gli elementi citati, risolti con i permessi di chi legge; per il
// proprietario anche le persone e i gruppi con cui l'ha condivisa.
func (s *Server) wikiPageView(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (any, error) {
	pg, err := wikiReadable(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	refs, err := wiki.Refs(ctx, tx, s.Engine, actor, pg.Body)
	if err != nil {
		return nil, err
	}
	if !pg.Mine {
		return wikiPageDetail{Page: pg, Refs: refs}, nil
	}
	shares, err := wiki.Shares(ctx, tx, actor.MemberID, pg.ID)
	if err != nil {
		return nil, err
	}
	return wikiOwnPageDetail{Page: pg, Refs: refs, Shares: shares}, nil
}

// wikiGet restituisce una pagina della wiki personale.
func (s *Server) wikiGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.wikiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.wikiPageView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

type wikiSaveIn struct {
	Title       string `json:"title"`
	Body        string `json:"body"`
	BaseVersion int    `json:"base_version"`
	Note        string `json:"note"`
}

// wikiCreate crea una pagina nella wiki personale.
func (s *Server) wikiCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in wikiSaveIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.wikiTx(w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		pg, err := wiki.Save(r.Context(), tx, p.MemberID, wiki.SaveInput{Title: in.Title, Body: in.Body, Author: wiki.AuthorPerson, Note: in.Note})
		if err != nil {
			return nil, err
		}
		return s.wikiPageView(r.Context(), tx, shared.ActorOf(r, p), pg.ID)
	})
}

// wikiSave modifica una pagina della wiki personale; con la versione di partenza (base_version) rileva le modifiche concorrenti.
func (s *Server) wikiSave(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in wikiSaveIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.wikiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		pg, err := wiki.Save(r.Context(), tx, p.MemberID, wiki.SaveInput{ID: r.PathValue("id"), Title: in.Title, Body: in.Body,
			BaseVersion: in.BaseVersion, Author: wiki.AuthorPerson, Note: in.Note})
		if err != nil {
			return nil, err
		}
		return s.wikiPageView(r.Context(), tx, shared.ActorOf(r, p), pg.ID)
	})
}

// wikiDelete toglie una pagina dalla wiki personale; resta nella storia e si ripristina con l'annullamento.
func (s *Server) wikiDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.wikiTx(w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, wiki.Delete(r.Context(), tx, p.MemberID, r.PathValue("id"))
	})
}

// wikiHistory elenca le revisioni di una pagina della wiki personale.
func (s *Server) wikiHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.wikiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		list, err := wiki.History(r.Context(), tx, p.MemberID, r.PathValue("id"))
		return listOf(list), err
	})
}

// wikiVersion confronta una versione di una pagina della wiki personale con la precedente.
func (s *Server) wikiVersion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		s.wikiError(w, r, wiki.ErrNotFound)
		return
	}
	s.wikiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return wiki.Diff(r.Context(), tx, p.MemberID, r.PathValue("id"), n)
	})
}

// wikiRestore riporta una pagina della wiki personale allo stato di una versione precedente.
func (s *Server) wikiRestore(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Version int `json:"version"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.wikiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		pg, err := wiki.Restore(r.Context(), tx, p.MemberID, r.PathValue("id"), in.Version, wiki.OpRestore, wiki.AuthorPerson,
			"Ripristinata la versione "+strconv.Itoa(in.Version))
		if err != nil {
			return nil, err
		}
		return wikiPageEnvelope{pg}, nil
	})
}

// wikiUndo annulla una modifica alla wiki personale; deve essere l'ultima della sua pagina.
func (s *Server) wikiUndo(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.wikiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		pg, err := wiki.Undo(r.Context(), tx, p.MemberID, r.PathValue("id"), wiki.AuthorPerson)
		if err != nil {
			return nil, err
		}
		return wikiPageEnvelope{pg}, nil
	})
}

// wikiShare condivide o smette di condividere una pagina della wiki personale.
func (s *Server) wikiShare(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Shared bool `json:"shared"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.wikiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if _, err := wiki.SetShared(r.Context(), tx, p.MemberID, r.PathValue("id"), in.Shared); err != nil {
			return nil, err
		}
		return s.wikiPageView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// wikiAddShares condivide la pagina con le persone e i gruppi scelti, in sola lettura.
func (s *Server) wikiAddShares(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Members []string `json:"members"`
		Groups  []string `json:"groups"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.wikiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if err := wiki.AddShares(r.Context(), tx, p.MemberID, r.PathValue("id"), in.Members, in.Groups); err != nil {
			return nil, err
		}
		return s.wikiPageView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// wikiRemoveShare toglie l'accesso a una persona o a un gruppo.
func (s *Server) wikiRemoveShare(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.wikiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if err := wiki.RemoveShare(r.Context(), tx, p.MemberID, r.PathValue("id"), r.PathValue("share")); err != nil {
			return nil, err
		}
		return s.wikiPageView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// wikiPromote crea una pagina Knowledge dalla pagina della wiki, con i permessi della persona
// sullo spazio scelto. La pagina della wiki resta com'è; quella Knowledge vive da sola.
func (s *Server) wikiPromote(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Space string `json:"space"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.wikiTx(w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		ctx, actor := r.Context(), shared.ActorOf(r, p)
		pg, err := wiki.Get(ctx, tx, p.MemberID, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		if !pg.Mine {
			return nil, wiki.ErrNotOwner
		}
		if strings.TrimSpace(in.Space) == "" {
			return nil, &wiki.Error{Status: 422, Code: "wiki.space_required", Field: "space", Msg: "scegli lo spazio Knowledge"}
		}
		kp, err := s.Knowledge.CreatePage(ctx, tx, actor, strings.TrimSpace(in.Space), knowledge.CreateInput{Title: pg.Title, Body: pg.Body,
			Note: "Dalla wiki personale"})
		if err != nil {
			return nil, err
		}
		if err := wiki.SetPromoted(ctx, tx, p.MemberID, pg.ID, kp.Page.Key); err != nil {
			return nil, err
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "wiki.promote", EntityType: "element", EntityID: kp.Page.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
			WikiPage string `json:"wiki_page"`
		}{pg.ID}); err != nil {
			return nil, err
		}
		return wikiPromoted{kp.Page.Key}, nil
	})
}

// wikiAdd aggiunge alla wiki personale un elemento o un testo, con i permessi di chi chiama.
func (s *Server) wikiAdd(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in wiki.AddInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.wikiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		pg, err := wiki.Add(r.Context(), tx, s.Engine, shared.ActorOf(r, p), in)
		if err != nil {
			return nil, err
		}
		return wikiAdded{wikiAddedPage{pg.ID, pg.Title, pg.Version}}, nil
	})
}

// wikiSettings accende o spegne l'aggiornamento automatico della wiki personale.
func (s *Server) wikiSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Auto bool `json:"auto"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.wikiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if err := wiki.SetAuto(r.Context(), tx, p.MemberID, in.Auto); err != nil {
			return nil, err
		}
		return s.wikiHomeView(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// wikiRefresh avvia subito un aggiornamento con l'AI («Aggiorna adesso») e risponde senza
// aspettarlo (202): l'interfaccia segue lo stato. Se non parte qui, lo prende il lavoro in background.
func (s *Server) wikiRefresh(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if p.MemberID == "" {
		shared.WriteProblem(w, r, http.StatusForbidden, "wiki.no_member", "la wiki è di chi lavora nell'organizzazione")
		return
	}
	err := s.Assistant.WikiTx(r.Context(), p.TenantID, p.MemberID, false, func(tx pgx.Tx) error {
		if _, _, err := s.Assistant.Resolve(r.Context(), tx, ai.FeatureWiki); err != nil {
			return err
		}
		if ok, err := s.Assistant.WikiReady(r.Context(), tx); err != nil || !ok {
			if err == nil {
				err = &ai.Error{Status: 409, Code: "ai.wiki_no_tools", Msg: "il modello della wiki non sa usare gli strumenti"}
			}
			return err
		}
		return wiki.Request(r.Context(), tx, p.MemberID)
	})
	if err != nil {
		s.wikiError(w, r, err)
		return
	}
	tenantID, memberID := p.TenantID, p.MemberID
	go func() {
		ctx, cancel := context.WithTimeout(queue.Background(context.WithoutCancel(r.Context())), 30*time.Minute)
		defer cancel()
		if _, err := s.Assistant.UpdateWiki(ctx, tenantID, memberID, true); err != nil && !errors.Is(err, ai.ErrWikiBusy) {
			s.Log.Info("aggiornamento della wiki non riuscito", "error", err)
		}
	}()
	s.wikiTx(w, r, p, true, http.StatusAccepted, func(tx pgx.Tx) (any, error) {
		return s.wikiHomeView(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// wikiExport è la wiki della persona in un archivio zip: una cartella con un file Markdown per
// pagina (i dati personali sono suoi). Solo le sue pagine, mai quelle condivise da altri.
func (s *Server) wikiExport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if p.MemberID == "" {
		shared.WriteProblem(w, r, http.StatusForbidden, "wiki.no_member", "la wiki è di chi lavora nell'organizzazione")
		return
	}
	dir := "wiki-" + time.Now().Format("2006-01-02")
	var buf bytes.Buffer
	if err := s.Assistant.WikiTx(r.Context(), p.TenantID, p.MemberID, true, func(tx pgx.Tx) error {
		return wiki.Archive(r.Context(), tx, p.MemberID, dir, &buf)
	}); err != nil {
		s.wikiError(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", `attachment; filename="`+dir+`.zip"`)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(buf.Bytes())
}

// wikiExportPage è una pagina in un file Markdown: la propria o una condivisa con chi la chiede.
func (s *Server) wikiExportPage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if p.MemberID == "" {
		shared.WriteProblem(w, r, http.StatusForbidden, "wiki.no_member", "la wiki è di chi lavora nell'organizzazione")
		return
	}
	var pg *wiki.Page
	if err := s.Assistant.WikiTx(r.Context(), p.TenantID, p.MemberID, true, func(tx pgx.Tx) error {
		var err error
		pg, err = wikiReadable(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return err
	}); err != nil {
		s.wikiError(w, r, err)
		return
	}
	name := wiki.FileName(pg.Title)
	h := w.Header()
	h.Set("Content-Type", "text/markdown; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write([]byte(wiki.Markdown(*pg)))
}
