package auth

import (
	"errors"
	"net/http"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

const (
	mfaCookie     = "regia_mfa"
	mfaCookiePath = "/api/v1/auth/mfa"
)

// MfaRoutes distingue le verifiche di accesso, gli inviti e il recupero della password dalle modifiche del secondo fattore riservate alla persona.
func (s *Server) MfaRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/mfa/verify", s.mfaVerify)
	mux.HandleFunc("POST /api/v1/auth/mfa/setup", s.mfaChallengeSetup)
	mux.HandleFunc("POST /api/v1/auth/mfa/setup/confirm", s.mfaChallengeConfirm)

	mux.HandleFunc("GET /api/v1/me/mfa", shared.Session(s.mfaStatus))
	mux.HandleFunc("POST /api/v1/me/mfa/setup", shared.Personal(s.mfaBegin))
	mux.HandleFunc("POST /api/v1/me/mfa/enable", shared.Personal(s.mfaEnable))
	mux.HandleFunc("POST /api/v1/me/mfa/disable", shared.Personal(s.mfaDisable))
	mux.HandleFunc("POST /api/v1/me/mfa/recovery-codes", shared.Personal(s.mfaRecoveryCodes))

	mux.HandleFunc("GET /api/v1/auth/invitations/{token}", s.invitationInfo)
	mux.HandleFunc("POST /api/v1/auth/invitations/{token}/accept", s.acceptInvitation)
	mux.HandleFunc("GET /api/v1/auth/password-reset/{token}", s.resetInfo)
	mux.HandleFunc("POST /api/v1/auth/password-reset/{token}", s.resetPassword)
}

// mfaChallengeResponse gestisce, nel login, l'esito "serve il secondo fattore": cookie
// della sfida e risposta {mfa_required, mfa_setup}. false se l'errore è un altro.
func (s *Server) mfaChallengeResponse(w http.ResponseWriter, r *http.Request, err error) bool {
	var mr *auth.MFARequiredError
	if !errors.As(err, &mr) {
		return false
	}
	http.SetCookie(w, &http.Cookie{Name: mfaCookie, Value: mr.Challenge, Path: mfaCookiePath, HttpOnly: true, Secure: !s.Dev,
		SameSite: http.SameSiteStrictMode, MaxAge: 300})
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, mfaRequiredBody{MFARequired: true, MFASetup: mr.Setup})
	return true
}

func (s *Server) challengeCookie(r *http.Request) string {
	c, err := r.Cookie(mfaCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) clearChallenge(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: mfaCookie, Value: "", Path: mfaCookiePath, MaxAge: -1, HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteStrictMode})
}

// mfaAuthError risponde agli errori del secondo fattore.
func (s *Server) mfaAuthError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrMFAChallenge):
		s.clearChallenge(w)
		shared.WriteProblem(w, r, http.StatusUnauthorized, "auth.mfa_expired", err.Error())
	case errors.Is(err, auth.ErrMFACode):
		shared.ProblemField(w, r, http.StatusUnprocessableEntity, "auth.mfa_invalid_code", err.Error(), "code")
	case errors.Is(err, auth.ErrRateLimited):
		w.Header().Set("Retry-After", "900")
		shared.WriteProblem(w, r, http.StatusTooManyRequests, "auth.rate_limited", "troppi codici sbagliati: riprova tra qualche minuto")
	case errors.Is(err, auth.ErrMFAUnavailable):
		shared.WriteProblem(w, r, http.StatusConflict, "auth.mfa_unavailable", err.Error())
	case errors.Is(err, auth.ErrMFAPolicy):
		shared.WriteProblem(w, r, http.StatusConflict, "auth.mfa_required_by_policy", err.Error())
	case errors.Is(err, auth.ErrMFAAlready), errors.Is(err, auth.ErrMFANotEnabled), errors.Is(err, auth.ErrMFANotPending):
		shared.WriteProblem(w, r, http.StatusConflict, "auth.mfa_state", err.Error())
	default:
		s.Internal(w, r, err)
	}
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: shared.SessionCookie, Value: token, Path: "/",
		HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteLaxMode,
		MaxAge: int(s.SessionTTL.Seconds()),
	})
}

type codeInput struct {
	Code string `json:"code"`
}

// mfaVerify completa l'accesso con il codice del secondo fattore (dell'app o di recupero) e apre la sessione.
// Usa la sfida emessa da `POST /auth/login` (cookie temporaneo); risponde con i dati della persona e imposta il cookie di sessione.
func (s *Server) mfaVerify(w http.ResponseWriter, r *http.Request) {
	var in codeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	token, err := s.Auth.VerifyMFA(r.Context(), s.challengeCookie(r), in.Code, shared.ClientIP(r), r.UserAgent())
	if err != nil {
		s.mfaAuthError(w, r, err)
		return
	}
	s.clearChallenge(w)
	s.setSessionCookie(w, token)
	p, err := s.Auth.Authenticate(r.Context(), token)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	out := meView(p)
	s.decorateLanguage(r, p, &out)
	shared.WriteJSON(w, http.StatusOK, out)
}

// mfaChallengeSetup avvia la configurazione del secondo fattore quando l'organizzazione lo impone e la persona non l'ha ancora attivato.
// Usa la sfida emessa dal login; la risposta contiene i dati per registrare l'app e non viene memorizzata (`no-store`).
func (s *Server) mfaChallengeSetup(w http.ResponseWriter, r *http.Request) {
	setup, err := s.Auth.BeginMFAChallengeSetup(r.Context(), s.challengeCookie(r))
	if err != nil {
		s.mfaAuthError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, setup)
}

// mfaChallengeConfirm conferma la configurazione del secondo fattore imposta dal login con un primo codice, apre la sessione e restituisce i codici di recupero.
func (s *Server) mfaChallengeConfirm(w http.ResponseWriter, r *http.Request) {
	var in codeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	token, codes, err := s.Auth.ConfirmMFAChallengeSetup(r.Context(), s.challengeCookie(r), in.Code, shared.ClientIP(r), r.UserAgent())
	if err != nil {
		s.mfaAuthError(w, r, err)
		return
	}
	s.clearChallenge(w)
	s.setSessionCookie(w, token)
	p, err := s.Auth.Authenticate(r.Context(), token)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	out := meView(p)
	s.decorateLanguage(r, p, &out)
	shared.WriteJSON(w, http.StatusOK, mfaConfirmedBody{Me: out, RecoveryCodes: codes})
}

// mfaStatus restituisce lo stato del secondo fattore della persona che chiama.
func (s *Server) mfaStatus(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	st, err := s.Auth.MFAStatus(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, st)
}

// mfaBegin avvia l'attivazione del secondo fattore per la persona che chiama e restituisce i dati per registrare l'app.
func (s *Server) mfaBegin(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	setup, err := s.Auth.BeginMFASetup(r.Context(), p)
	if err != nil {
		s.mfaAuthError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, setup)
}

// mfaEnable attiva il secondo fattore con un primo codice dell'app e restituisce i codici di recupero, mostrati una sola volta.
func (s *Server) mfaEnable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in codeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	codes, err := s.Auth.EnableMFA(r.Context(), p, in.Code, shared.ClientIP(r))
	if err != nil {
		s.mfaAuthError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, recoveryCodesBody{RecoveryCodes: codes})
}

// mfaDisable disattiva il secondo fattore con un codice valido (dell'app o di recupero), se la politica dell'organizzazione lo consente.
func (s *Server) mfaDisable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in codeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Auth.DisableMFA(r.Context(), p, in.Code, shared.ClientIP(r)); err != nil {
		s.mfaAuthError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// mfaRecoveryCodes sostituisce i codici di recupero del secondo fattore; serve un codice dell'app.
// I codici precedenti non valgono più e quelli nuovi sono mostrati una sola volta.
func (s *Server) mfaRecoveryCodes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in codeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	codes, err := s.Auth.RegenerateRecoveryCodes(r.Context(), p, in.Code, shared.ClientIP(r))
	if err != nil {
		s.mfaAuthError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, recoveryCodesBody{RecoveryCodes: codes})
}

// invitationInfo restituisce le informazioni di un invito (a chi è destinato e fino a quando vale) a partire dal token ricevuto.
// Non richiede di essere autenticati.
func (s *Server) invitationInfo(w http.ResponseWriter, r *http.Request) {
	info, err := s.Administration.Admin.Invitation(r.Context(), r.PathValue("token"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, info)
}

// acceptInvitation accetta un invito scegliendo nome visualizzato e password.
// Non richiede di essere autenticati; il token dell'invito si usa una volta.
func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.AcceptInvitation(r.Context(), r.PathValue("token"), in.DisplayName, in.Password, shared.ClientIP(r)); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// resetInfo restituisce l'indirizzo e la scadenza di un link per reimpostare la password.
// Non richiede di essere autenticati.
func (s *Server) resetInfo(w http.ResponseWriter, r *http.Request) {
	email, expires, err := s.Administration.Admin.ResetInfo(r.Context(), r.PathValue("token"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, resetInfoBody{Email: email, ExpiresAt: expires})
}

// resetPassword imposta una nuova password con il token di un link di reimpostazione.
// Non richiede di essere autenticati.
func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.ResetPassword(r.Context(), r.PathValue("token"), in.Password, shared.ClientIP(r)); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
