package shared

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Event descrive una modifica da recapitare ai client collegati.
type Event struct {
	Kind string `json:"kind"` // changed
	Path string `json:"path"` // rotta usata, senza identificativi: es. /api/v1/elements/{id}/schedule
	At   int64  `json:"at"`
	// Soft: modifica ad alta frequenza che le cache con ritardo tollerato (cruscotto) possono
	// non vedere subito; non viaggia verso i client.
	Soft bool `json:"-"`
}

type hub struct {
	mu     sync.Mutex
	subs   map[string]map[chan Event]string // tenant → abbonati, ciascuno con la persona che ascolta
	closed bool
	done   chan struct{}
	// gen conta le modifiche per tenant: invalida le cache in memoria (cruscotto, report.go).
	gen map[string]uint64
	// strict conta le modifiche non tollerabili con ritardo (tutte tranne quelle Soft).
	strict map[string]uint64
}

// NewHub prepara le sottoscrizioni e i contatori di modifica separati per organizzazione che consentono di invalidare le cache.
func NewHub() *hub {
	return &hub{subs: map[string]map[chan Event]string{}, done: make(chan struct{}), gen: map[string]uint64{}, strict: map[string]uint64{}}
}

func (h *hub) subscribe(tenant, member string) (chan Event, func()) {
	ch := make(chan Event, 16)
	h.mu.Lock()
	if h.subs[tenant] == nil {
		h.subs[tenant] = map[chan Event]string{}
	}
	h.subs[tenant][ch] = member
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[tenant], ch)
		if len(h.subs[tenant]) == 0 {
			delete(h.subs, tenant)
		}
		h.mu.Unlock()
	}
}

// listeners: le persone collegate del tenant, senza ripetizioni.
func (h *hub) listeners(tenant string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	seen, out := map[string]bool{}, []string{}
	for _, m := range h.subs[tenant] {
		if m != "" && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

// Publish conta la modifica e avvisa chi ascolta; hidden (può mancare) sono le persone che non devono saperne nulla.
func (h *hub) Publish(tenant string, ev Event, hidden map[string]bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gen[tenant]++
	if !ev.Soft {
		h.strict[tenant]++
	}
	for ch, member := range h.subs[tenant] {
		if hidden[member] {
			continue
		}
		select {
		case ch <- ev:
		default: // client lento: perde l'evento, ricaricherà al prossimo
		}
	}
}

// generation è il numero di modifiche pubblicate nel tenant.
func (h *hub) generation(tenant string) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.gen[tenant]
}

// strictGeneration è il numero di modifiche pubblicate nel tenant che non sono Soft.
func (h *hub) strictGeneration(tenant string) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.strict[tenant]
}

// Close chiude i flussi aperti (allo spegnimento del server).
func (h *hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.closed {
		h.closed = true
		close(h.done)
	}
}

// Close termina i flussi di eventi aperti: da chiamare prima di Shutdown.
func (s *State) Close() { s.Events.Close() }

// StreamEvents mantiene aperto il flusso di eventi per il membro corrente e annulla la sottoscrizione quando il client si disconnette.
func (s *State) StreamEvents(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // il flusso resta aperto oltre il WriteTimeout del server
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	ch, cancel := s.Events.subscribe(p.TenantID, p.MemberID)
	defer cancel()
	fmt.Fprint(w, "retry: 3000\n\n")
	_ = rc.Flush()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.Events.done:
			return
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		case ev := <-ch:
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}

var (
	uuidSegment = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	refSegment  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*-[0-9]+$`)
)

// hiddenFrom: fra le persone collegate, quelle che non vedono uno degli elementi riservati nominati nel percorso.
// Chi lavora su un elemento riservato non deve farlo sapere a loro, nemmeno come «qualcosa è cambiato». Se non si
// riesce a saperlo, nel dubbio non si avvisa nessuno: lo schermo si aggiorna al prossimo giro.
func (s *State) hiddenFrom(ctx context.Context, tenant, path string) map[string]bool {
	ids, refs := []string{}, []string{}
	for _, seg := range strings.Split(path, "/") {
		switch {
		case uuidSegment.MatchString(seg):
			ids = append(ids, seg)
		case refSegment.MatchString(seg):
			refs = append(refs, strings.ToUpper(seg))
		}
	}
	people := s.Events.listeners(tenant)
	if len(people) == 0 || len(ids)+len(refs) == 0 {
		return nil
	}
	// La modifica è già scritta: l'avviso parte anche se chi l'ha fatta ha chiuso la connessione.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	out := map[string]bool{}
	err := s.DB.InTenant(ctx, tenant, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		hidden, err := engine.ConfidentialHiddenFrom(ctx, tx, ids, refs, people)
		for m := range hidden {
			out[m] = true
		}
		return err
	})
	if err != nil {
		s.Log.Error("destinatari dell'aggiornamento in tempo reale", "error", err)
		for _, m := range people {
			out[m] = true
		}
	}
	return out
}

type recorder struct {
	http.ResponseWriter
	status int
}

// WriteHeader ricorda lo stato: solo le risposte riuscite (sotto 300) avvisano le pagine aperte che i dati sono cambiati.
func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap espone la risposta sottostante, perché http.ResponseController raggiunga flush e scadenze.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

type quietKey struct{}

// Quiet dice che questa richiesta è una lettura fatta in POST (un'anteprima decisa dal corpo, che qui non si
// legge): non si avvisano le pagine aperte. Senza, la pagina che mostra l'anteprima si ricaricherebbe da sola,
// richiederebbe l'anteprima e così all'infinito.
func Quiet(r *http.Request) {
	if f, ok := r.Context().Value(quietKey{}).(*bool); ok {
		*f = true
	}
}

// Notify pubblica un evento dopo ogni modifica riuscita nell'API di un tenant.
func (s *State) Notify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			next.ServeHTTP(w, r)
			return
		}
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		silent := new(bool)
		r = r.WithContext(context.WithValue(r.Context(), quietKey{}, silent))
		next.ServeHTTP(rec, r)
		if rec.status >= 300 || *silent || skipEvent(r) {
			return
		}
		// Knowledge: il blocco di modifica si rinnova ogni minuto e non cambia le viste degli altri.
		if strings.HasPrefix(r.URL.Path, "/api/v1/kb/") && strings.HasSuffix(r.URL.Path, "/lock") {
			return
		}
		if p := Principal(r.Context()); p != nil && p.TenantID != "" {
			// Creazione e passaggi di fase delle richieste sono le scritture più frequenti: il cruscotto
			// può restare indietro di pochi secondi su di esse (non su costi, budget, report, valutazioni...).
			soft := r.Method == http.MethodPost && (r.URL.Path == "/api/v1/demand/requests" ||
				(strings.HasPrefix(r.URL.Path, "/api/v1/elements/") && strings.HasSuffix(r.URL.Path, "/transitions")))
			// La rotta, non l'indirizzo: «PUT /api/v1/elements/{id}» non dice quale elemento.
			_, route, _ := strings.Cut(r.Pattern, " ")
			ev := Event{Kind: "changed", Path: route, At: time.Now().UnixMilli(), Soft: soft}
			hidden := s.hiddenFrom(r.Context(), p.TenantID, r.URL.Path)
			if strings.HasSuffix(r.URL.Path, "/confidential") {
				// Chi ha appena perso (o ripreso) la vista dell'elemento deve ricaricare: lo si avvisa senza dire di che cosa.
				ev.Path, hidden = "", nil
			}
			s.Events.Publish(p.TenantID, ev, hidden)
		}
	})
}

func skipEvent(r *http.Request) bool {
	path := r.URL.Path
	return !strings.HasPrefix(path, "/api/v1/") || strings.HasPrefix(path, "/api/v1/auth/") ||
		strings.HasPrefix(path, "/api/v1/me") || strings.HasPrefix(path, "/api/v1/conditions/") ||
		strings.HasSuffix(path, "/preview") || r.URL.Query().Get("dry_run") == "true" ||
		// Effetto di una modifica alle regole delle pipeline: un calcolo, niente di salvato.
		path == "/api/v1/devsecops/policy/impact" ||
		// Letture delle notifiche e osservatori riguardano solo chi li modifica.
		strings.HasPrefix(path, "/api/v1/notifications") || strings.HasSuffix(path, "/watch") ||
		isReadOnlyPost(path) || isPersonalUpdate(path)
}

func isReadOnlyPost(path string) bool {
	// Server MCP (pubblica da sé dopo una conferma applicata) e domande sul grafo: letture in POST.
	return path == MCPPath || path == "/api/v1/ai/graph" ||
		// Assistente nella scheda: riassunto, mancanze, bozze e analisi alla creazione sono letture.
		path == "/api/v1/ai/card" || path == "/api/v1/ai/card/triage" ||
		// Note di rilascio per il business: una proposta da leggere, non salvata.
		path == "/api/v1/ai/release-notes" ||
		// Consiglio su un'applicazione a rischio: si legge e basta.
		path == "/api/v1/ai/reach-advice" ||
		// GRC assistito: proposte e bozze sono letture (le decisioni e i salvataggi pubblicano).
		path == "/api/v1/ai/grc/map" || path == "/api/v1/ai/grc/draft" || path == "/api/v1/ai/grc/notice"
}

func isPersonalUpdate(path string) bool {
	// Wiki personale: è della persona (solo la promozione a Knowledge cambia le viste degli altri).
	return (strings.HasPrefix(path, "/api/v1/wiki") && !strings.HasSuffix(path, "/promote")) ||
		// Proposte dell'AI per un questionario: le vede solo chi le chiede (le decisioni pubblicano).
		(strings.HasPrefix(path, "/api/v1/reviews/") && strings.HasSuffix(path, "/ai-proposals")) ||
		// Impatti proposti dall'AI e prova all'indietro: li vede solo chi li chiede (le decisioni pubblicano).
		(strings.HasPrefix(path, "/api/v1/demand/requests/") && strings.HasSuffix(path, "/ai-impacts")) || path == "/api/v1/ai/backtest/impacts" ||
		// Story proposte dall'AI per un epic: le vede solo chi le chiede (le decisioni pubblicano).
		(strings.HasPrefix(path, "/api/v1/work/elements/") && strings.HasSuffix(path, "/ai-stories")) ||
		// Salvataggio automatico dei questionari e controllo dei modelli: non cambiano le viste degli altri.
		(strings.HasPrefix(path, "/api/v1/reviews/") && strings.HasSuffix(path, "/answers")) || path == "/api/v1/review-config/templates/validate"
}
