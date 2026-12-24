package shared

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/httpwait"
	"regia/internal/platform/rbac"
	"regia/internal/platform/telemetry"
)

type ctxKey int

const (
	keyRequestID ctxKey = iota
	keyPrincipal
	keyRequestActor
)

// RequestID restituisce l’identificativo della richiesta o una stringa vuota se il contesto ne è privo.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(keyRequestID).(string)
	return id
}

// Principal restituisce l’identità autenticata nel contesto o nil per una richiesta anonima.
func Principal(ctx context.Context) *auth.Principal {
	p, _ := ctx.Value(keyPrincipal).(*auth.Principal)
	return p
}

// statusWriter ricorda lo stato della risposta per il log.
type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

// WriteHeader ricorda il primo stato inviato, quello che finisce nel log della richiesta.
func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write conta i byte inviati e, se non c'è stata una intestazione, registra lo stato 200 come fa net/http.
func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

// Unwrap espone la risposta sottostante, perché http.ResponseController raggiunga flush e scadenze.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type requestActor struct{ tenant, member string }

// SetRequestActor associa organizzazione e membro alla voce di registro che verrà scritta al termine della richiesta.
func SetRequestActor(ctx context.Context, tenant, member string) {
	if a, ok := ctx.Value(keyRequestActor).(*requestActor); ok {
		a.tenant, a.member = tenant, member
	}
}

// Il mux scrive Pattern sulla copia della richiesta ricevuta dai middleware.
// Risolviamo la stessa rotta prima dell'autenticazione per coprire anche i rifiuti.
// I redirect CONNECT possono restituire un percorso reale al posto del modello.
func requestRoute(mux *http.ServeMux, r *http.Request) string {
	if r.Method == http.MethodConnect {
		return "unmatched"
	}
	_, pattern := mux.Handler(r)
	if pattern == "" {
		return "unmatched"
	}
	if _, route, ok := strings.Cut(pattern, " "); ok {
		return route
	}
	return pattern
}

var validRequestID = regexp.MustCompile("^(?:[0-9a-fA-F]{16}|[0-9a-fA-F]{32})$")

// Base applica, nell'ordine: request id, recupero dai panic, log, header di sicurezza,
// controllo dell'origine sulle richieste che modificano dati.
func (s *State) Base(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rid := r.Header.Get("X-Request-Id")
		if !validRequestID.MatchString(rid) {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			rid = hex.EncodeToString(b)
		}
		ctx := context.WithValue(s.DB.TrackAcquisition(r.Context()), keyRequestID, rid)
		actor := &requestActor{}
		ctx = context.WithValue(ctx, keyRequestActor, actor)
		method, route := telemetry.Method(r.Method), requestRoute(mux, r)
		ctx, finish := telemetry.Request(ctx, method, route)
		sw := &statusWriter{ResponseWriter: w}
		// Una chiamata al modello può durare più del limite di scrittura del server.
		ctx, closed := httpwait.With(ctx, sw)
		defer closed()
		r = r.WithContext(ctx)
		sw.Header().Set("X-Request-Id", rid)
		securityHeaders(sw.Header(), s.Dev)

		defer func() {
			if v := recover(); v != nil {
				s.Log.Error("panic nella richiesta", "request_id", rid, "route", route)
				if sw.status == 0 {
					WriteProblem(sw, r, http.StatusInternalServerError, "internal", "errore interno")
				}
			}
			if sw.status == 0 {
				sw.status = http.StatusOK
			}
			duration := time.Since(start)
			finish(sw.status, duration)
			level := slog.LevelInfo
			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
				level = slog.LevelDebug
			}
			s.Log.Log(ctx, level, "richiesta",
				"method", method, "route", route, "status", sw.status, "tenant_id", actor.tenant, "member_id", actor.member,
				"duration_ms", float64(duration.Microseconds())/1000, "byte", sw.bytes, "request_id", rid)
		}()

		if !sameOrigin(r) {
			WriteProblem(sw, r, http.StatusForbidden, "request.cross_origin", "richiesta da un'origine diversa")
			return
		}
		next.ServeHTTP(sw, r)
	})
}

func securityHeaders(h http.Header, dev bool) {
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h.Set("Content-Security-Policy",
		"default-src 'self'; img-src 'self' data: blob:; style-src 'self'; script-src 'self'; "+
			"connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
	if !dev {
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
	}
}

// sameOrigin: le richieste che modificano dati devono arrivare dalla stessa origine.
// È una difesa CSRF aggiuntiva ai cookie SameSite=Lax e al Content-Type JSON obbligatorio.
func sameOrigin(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	if bearer(r) {
		// Token API: la richiesta non usa i cookie (withPrincipal li ignora), quindi niente CSRF.
		return true
	}
	if oauthPublic(r) {
		// Endpoint OAuth per i client (token, registrazione, revoca): non leggono i cookie.
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		// Client non browser (CLI, integrazioni): niente cookie di terze parti in gioco.
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

// WithPrincipal risolve il cookie di sessione; non blocca le richieste anonime.
func (s *State) WithPrincipal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Le sonde ignorano cookie e token. La vitalità non deve acquisire
		// connessioni e la disponibilità misura direttamente i due pool.
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		if oauthPublic(r) {
			// I client OAuth si identificano con client_id (anche in Basic): niente sessione né token.
			next.ServeHTTP(w, r)
			return
		}
		if len(r.Header.Values("Authorization")) > 0 {
			s.withToken(w, r, next) // con un token API il cookie non si guarda
			return
		}
		c, err := r.Cookie(SessionCookie)
		if err == nil && c.Value != "" {
			p, err := s.Auth.Authenticate(r.Context(), c.Value)
			if err == nil {
				SetRequestActor(r.Context(), p.TenantID, p.MemberID)
				ctx := context.WithValue(r.Context(), keyPrincipal, p)
				if p.Preview {
					switch {
					case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/admin/impersonation",
						r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/logout":
						// Solo l'uscita è consentita. Per operare occorre una nuova simulazione.
					case r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions,
						asksInPost(r.Method, r.URL.Path):
						ctx = db.WithPreview(ctx)
					default:
						WriteProblem(w, r, http.StatusForbidden, "impersonation.read_only", "Anteprima in sola lettura. Esci dall’anteprima per apportare modifiche.")
						return
					}
				}
				if p.Impersonator != nil {
					// Simulazione di un utente (impersonate.go): l'audit dice chi c'era davvero.
					ctx = audit.WithImpersonator(ctx, p.Impersonator.MemberID)
				}
				r = withScope(r.WithContext(db.WithViewer(ctx, p.MemberID)), p)
			} else if err != auth.ErrNoSession {
				s.Log.Error("autenticazione", "error", err, "request_id", RequestID(r.Context()))
				WriteProblem(w, r, http.StatusServiceUnavailable, "internal.unavailable", "servizio temporaneamente non disponibile")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// bearer dice se la richiesta porta un token API ("Authorization: Bearer myt_…").
func bearer(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// withToken autentica con un token API. Un token non valido è un 401 subito, senza
// ripiegare sul cookie; un token di sola lettura non può fare richieste che modificano.
func (s *State) withToken(w http.ResponseWriter, r *http.Request, next http.Handler) {
	mcp := r.URL.Path == MCPPath
	// Sul server MCP la risposta 401 indica i metadati OAuth (RFC 9728 §5.1).
	challenge := func(errCode string) string {
		if mcp {
			return s.McpChallenge(r, errCode)
		}
		if errCode != "" {
			return `Bearer realm="regia", error="` + errCode + `"`
		}
		return `Bearer realm="regia"`
	}
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(r.Header.Values("Authorization")) != 1 {
		w.Header().Set("WWW-Authenticate", challenge(""))
		WriteProblem(w, r, http.StatusUnauthorized, "auth.invalid_token", "serve Authorization: Bearer myt_…")
		return
	}
	raw = strings.TrimSpace(raw)
	var (
		p   *auth.Principal
		err error
	)
	oauth := strings.HasPrefix(raw, auth.OAuthAccessPrefix)
	if oauth {
		// Access token OAuth (oauth.go): vale solo sul server MCP e solo per la sua risorsa.
		p, err = s.Auth.AuthenticateOAuth(r.Context(), raw)
		if err == nil && (!mcp || p.OAuthAudience != s.McpResource(r)) {
			err = auth.ErrTokenInvalid
		}
	} else {
		p, err = s.Auth.AuthenticateToken(r.Context(), raw)
	}
	if errors.Is(err, auth.ErrTokenInvalid) {
		w.Header().Set("WWW-Authenticate", challenge("invalid_token"))
		WriteProblem(w, r, http.StatusUnauthorized, "auth.invalid_token", err.Error())
		return
	}
	if err != nil {
		s.Log.Error("autenticazione con token", "error", err, "request_id", RequestID(r.Context()))
		WriteProblem(w, r, http.StatusServiceUnavailable, "internal.unavailable", "servizio temporaneamente non disponibile")
		return
	}
	SetRequestActor(r.Context(), p.TenantID, p.MemberID)
	if !p.PipelineKeyAllows(r.Method, r.URL.Path) {
		WriteProblem(w, r, http.StatusForbidden, "auth.pipeline_key_only", "questa chiave serve solo agli invii della pipeline di un'applicazione")
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
	default:
		// Il server MCP usa POST anche per leggere: con un token di sola lettura espone solo
		// gli strumenti di lettura (internal/ai/mcpserver).
		if p.ReadOnly() && !mcp {
			WriteProblem(w, r, http.StatusForbidden, "auth.token_read_only", "token API di sola lettura")
			return
		}
	}
	ctx := db.WithViewer(context.WithValue(r.Context(), keyPrincipal, p), p.MemberID)
	ctx = auth.WithTokenWriteCheck(ctx, p, raw)
	if oauth {
		ctx = audit.WithOAuthGrant(ctx, p.TokenID)
	} else {
		ctx = audit.WithAPIToken(ctx, p.TokenID)
	}
	next.ServeHTTP(w, r.WithContext(ctx))
}

// Authed richiede una sessione valida.
func Authed(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := Principal(r.Context())
		if p == nil {
			WriteProblem(w, r, http.StatusUnauthorized, "auth.required", "accesso richiesto")
			return
		}
		h(w, r, p)
	}
}

// Can richiede una sessione, un tenant attivo e un permesso.
func Can(perm string, h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return Authed(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.TenantID == "" {
			WriteProblem(w, r, http.StatusForbidden, "tenant.required", "nessun tenant attivo")
			return
		}
		if !p.Can(perm) {
			WriteProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+perm, map[string]any{"perm": perm})
			return
		}
		h(w, r, p)
	})
}

// Reads è can per le letture per modulo (rbac/reads.go): passa chi ha il permesso e chi amministra
// l'organizzazione, che può sempre tutto.
func Reads(perm string, h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return Authed(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.TenantID == "" {
			WriteProblem(w, r, http.StatusForbidden, "tenant.required", "nessun tenant attivo")
			return
		}
		if !p.Can(perm) && !p.Can(rbac.TenantAdmin) {
			WriteProblemParams(w, r, http.StatusForbidden, "auth.forbidden",
				"serve il permesso «"+rbac.ReadName(perm)+"»: chiedilo a chi amministra l'organizzazione", map[string]any{"perm": perm})
			return
		}
		h(w, r, p)
	})
}

// TrustedProxies sono i proxy da cui si accetta X-Forwarded-For (impostati da New).
var TrustedProxies []netip.Prefix

func isTrusted(ip netip.Addr) bool {
	for _, p := range TrustedProxies {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// ClientIP è l'indirizzo del client: quello della connessione, oppure, se la connessione
// arriva da un proxy fidato, il primo indirizzo non fidato di X-Forwarded-For letto da
// destra (gli indirizzi a sinistra li scrive il client e non sono attendibili).
func ClientIP(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	ip = ip.Unmap()
	if len(TrustedProxies) == 0 || !isTrusted(ip) {
		return ip
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		h, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return ip
		}
		h = h.Unmap()
		if !isTrusted(h) {
			return h
		}
		ip = h
	}
	return ip
}
