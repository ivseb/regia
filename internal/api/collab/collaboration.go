package collab

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine/notify"
	"regia/internal/modules/collab"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

const defaultMaxUpload = 25 << 20

// NewCollab mantiene disponibile la collaborazione anche quando la cartella degli allegati non è utilizzabile.
func NewCollab(o shared.Options) *collab.Service {
	limit := o.MaxUploadBytes
	if limit <= 0 {
		limit = defaultMaxUpload
	}
	var files *collab.FileStore
	if o.FilesDir != "" {
		fs, err := collab.NewFileStore(o.FilesDir)
		if err != nil {
			if o.Log != nil {
				o.Log.Error("cartella degli allegati non utilizzabile: allegati disattivati", "dir", o.FilesDir, "error", err)
			}
		} else {
			files = fs
		}
	}
	return collab.New(o.Engine, files, limit)
}

// commentsOut e attachmentsOut sono le risposte delle due liste.
type commentsOut struct {
	Items []collab.Comment `json:"items"`
}

type attachmentsOut struct {
	Items    []collab.Attachment `json:"items"`
	MaxBytes int64               `json:"max_bytes"`
}

// listComments elenca i commenti di un elemento, dal più vecchio, con i loro allegati.
func (s *Server) listComments(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (commentsOut, error) {
		items, err := s.Collab.Comments(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return commentsOut{Items: items}, err
	})
}

type commentInput struct {
	Body string `json:"body"`
}

// addComment aggiunge un commento a un elemento e avvisa i menzionati e chi lo segue.
func (s *Server) addComment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in commentInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*collab.Comment, error) {
		return s.Collab.AddComment(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Body)
	})
}

// editComment modifica il proprio commento (d'ufficio quello di un altro, per chi amministra l'organizzazione); i nuovi menzionati ricevono la notifica.
func (s *Server) editComment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in commentInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*collab.Comment, error) {
		return s.Collab.EditComment(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Body)
	})
}

// deleteComment elimina un commento con i suoi allegati; l'eliminazione è logica.
func (s *Server) deleteComment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Collab.DeleteComment(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// listAttachments elenca gli allegati non eliminati di un elemento, anche quelli dei commenti, con la dimensione massima ammessa per un caricamento.
func (s *Server) listAttachments(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (attachmentsOut, error) {
		items, err := s.Collab.Attachments(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return attachmentsOut{Items: items, MaxBytes: s.Collab.MaxUpload}, err
	})
}

// uploadAttachment riceve un file in multipart/form-data (campo "file", facoltativo
// "comment_id"). Il corpo si legge in streaming: niente file temporanei di net/http,
// niente limite di 1 MiB del JSON. I permessi si verificano prima di leggere il file.
func (s *Server) uploadAttachment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.Collab.Files == nil {
		shared.WriteProblem(w, r, http.StatusServiceUnavailable, "attachments.unavailable", "allegati non disponibili su questo server")
		return
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		shared.WriteProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: multipart/form-data")
		return
	}
	limit := s.Collab.MaxUpload
	if r.ContentLength > limit+(1<<20) {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "attachment.too_large", TooLarge(limit))
		return
	}
	actor := shared.ActorOf(r, p)
	var elementID string
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		elementID, err = s.Collab.PrepareUpload(r.Context(), tx, actor, r.PathValue("id"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	// Dal telefono un file grande può richiedere più del ReadTimeout del server.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(15 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20)) // margine per le intestazioni multipart
	mr, err := r.MultipartReader()
	if err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
		return
	}
	var commentID, name string
	var blob *collab.Blob
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			s.UploadError(w, r, err, limit)
			return
		}
		switch part.FormName() {
		case "comment_id":
			b, _ := io.ReadAll(io.LimitReader(part, 64))
			commentID = strings.TrimSpace(string(b))
		case "file":
			if blob != nil {
				shared.WriteProblem(w, r, http.StatusBadRequest, "attachment.one_file", "un file per richiesta")
				return
			}
			name = part.FileName()
			b, err := s.Collab.Files.Put(part, limit, name)
			if err != nil {
				s.UploadError(w, r, err, limit)
				return
			}
			blob = &b
		default:
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 1<<20))
		}
		part.Close()
	}
	if blob == nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "attachment.missing", "manca il file (campo \"file\")")
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*collab.Attachment, error) {
		return s.Collab.SaveAttachment(r.Context(), tx, actor, elementID, commentID, name, *blob)
	})
}

// TooLarge esprime in megabyte il limite in byte da mostrare a chi ha tentato il caricamento.
func TooLarge(limit int64) string {
	return fmt.Sprintf("file troppo grande: il limite è %d MB", limit>>20)
}

// UploadError distingue il superamento del limite di dimensione da un caricamento interrotto o da un corpo multipart non valido.
func (s *Server) UploadError(w http.ResponseWriter, r *http.Request, err error, limit int64) {
	var mbe *http.MaxBytesError
	switch {
	case errors.Is(err, collab.ErrTooLarge), errors.As(err, &mbe):
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "attachment.too_large", TooLarge(limit))
	case errors.Is(err, io.ErrUnexpectedEOF) || strings.Contains(err.Error(), "multipart"):
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "caricamento interrotto o corpo multipart non valido")
	default:
		s.Internal(w, r, err)
	}
}

// downloadAttachment serve il file in modo sicuro: Content-Disposition attachment per
// tutto tranne le immagini sicure, nosniff, CSP chiusa e sandbox, tipo mai "attivo".
func (s *Server) downloadAttachment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.Collab.Files == nil {
		shared.WriteProblem(w, r, http.StatusServiceUnavailable, "attachments.unavailable", "allegati non disponibili su questo server")
		return
	}
	var a *collab.Attachment
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		a, err = s.Collab.Download(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	f, err := s.Collab.Files.Open(a.SHA256)
	if err != nil {
		s.Log.Error("file di un allegato mancante", "attachment", a.ID, "error", err)
		shared.WriteProblem(w, r, http.StatusNotFound, "attachment.missing_file", "file non disponibile")
		return
	}
	defer f.Close()
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(15 * time.Minute))
	h := w.Header()
	inline := collab.InlineImage(a.MimeType) && r.URL.Query().Get("download") == ""
	disp := "attachment"
	if inline {
		disp = "inline"
	}
	h.Set("Content-Type", collab.ServedType(a.MimeType))
	h.Set("Content-Disposition", disp+"; filename=\""+AsciiName(a.Name)+"\"; filename*=UTF-8''"+url.PathEscape(a.Name))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; sandbox")
	h.Set("Cache-Control", "private, max-age=3600")
	h.Set("ETag", `"`+a.SHA256+`"`)
	http.ServeContent(w, r, "", a.CreatedAt, f)
}

// AsciiName è il nome di riserva per i client che non capiscono filename*.
func AsciiName(name string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
}

// removeAttachment elimina un allegato; l'eliminazione è logica e il file resta, perché può essere un'evidenza.
func (s *Server) removeAttachment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Collab.RemoveAttachment(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// watchStatus dice se chi chiama segue un elemento e per quale motivo.
func (s *Server) watchStatus(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (notify.WatchStatus, error) {
		el, err := s.Engine.Get(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		if err != nil {
			return notify.WatchStatus{}, err
		}
		return notify.Status(r.Context(), tx, el.ID, p.MemberID)
	})
}

func (s *Server) setWatch(w http.ResponseWriter, r *http.Request, p *auth.Principal, follow bool) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (notify.WatchStatus, error) {
		el, err := s.Engine.Get(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		if err != nil {
			return notify.WatchStatus{}, err
		}
		if err := notify.Watch(r.Context(), tx, el.ID, p.MemberID, follow); err != nil {
			return notify.WatchStatus{}, err
		}
		return notify.Status(r.Context(), tx, el.ID, p.MemberID)
	})
}

// watch fa seguire un elemento a chi chiama, che ne riceve le notifiche.
func (s *Server) watch(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.setWatch(w, r, p, true)
}

// unwatch fa smettere a chi chiama di seguire un elemento.
func (s *Server) unwatch(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.setWatch(w, r, p, false)
}

// listNotifications elenca le notifiche di chi chiama, a pagine: `unread=true` solo le non lette, `limit` il numero per pagina, `cursor` riparte dalla pagina precedente.
func (s *Server) listNotifications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	var page notify.Page
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		page, err = notify.List(r.Context(), tx, p.MemberID, q.Get("unread") == "true", limit, q.Get("cursor"))
		return err
	})
	if err != nil {
		if strings.Contains(err.Error(), "cursore") {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", err.Error())
			return
		}
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, page)
}

// countNotifications conta le notifiche non lette di chi chiama, fino a 100.
func (s *Server) countNotifications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		n, err := notify.Unread(r.Context(), tx, p.MemberID)
		return map[string]int{"unread": n}, err
	})
}

// readNotification segna come letta una notifica di chi chiama; se non esiste o non è sua risponde 404.
func (s *Server) readNotification(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var found bool
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		found, err = notify.MarkRead(r.Context(), tx, p.MemberID, r.PathValue("id"))
		return err
	})
	switch {
	case err != nil:
		s.Internal(w, r, err)
	case !found:
		shared.WriteProblem(w, r, http.StatusNotFound, "notification.not_found", "notifica non trovata")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// readAllNotifications segna come lette tutte le notifiche di chi chiama e dice quante ha aggiornato.
func (s *Server) readAllNotifications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		n, err := notify.MarkAllRead(r.Context(), tx, p.MemberID)
		return map[string]int64{"updated": n}, err
	})
}

// getNotificationPrefs restituisce le preferenze di notifica di chi chiama; di default tutto è attivo.
func (s *Server) getNotificationPrefs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (notify.Prefs, error) {
		return notify.GetPrefs(r.Context(), tx, p.MemberID)
	})
}

// setNotificationPrefs salva le preferenze di notifica di chi chiama per tipo; i tipi non indicati restano attivi.
func (s *Server) setNotificationPrefs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Kinds []notify.KindPref `json:"kinds"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var prefs notify.Prefs
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if err := notify.SetPrefs(r.Context(), tx, p.MemberID, in.Kinds); err != nil {
			return err
		}
		var err error
		prefs, err = notify.GetPrefs(r.Context(), tx, p.MemberID)
		return err
	})
	if errors.Is(err, notify.ErrUnknownKind) {
		shared.WriteProblem(w, r, http.StatusUnprocessableEntity, "validation", err.Error())
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, prefs)
}
