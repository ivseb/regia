package collab

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/webpush"
)

// PushInit collega il client degli avvisi del browser; senza quello del comando di avvio ne crea uno, senza proxy.
func (s *Server) PushInit(o shared.Options) {
	if s.Push = o.Push; s.Push != nil {
		return
	}
	box := o.SecretBox
	if box == nil {
		box = secretbox.Random()
	}
	client, err := webpush.New(box.MAC(webpush.KeyPurpose, nil), o.BaseURL, &http.Client{Timeout: checkTimeout})
	if err != nil {
		panic(err) // la chiave nasce da 32 byte appena calcolati: non può mancare
	}
	s.Push = client
}

// deviceList è ciò che serve al profilo: i dispositivi e, se l'organizzazione li ha accesi, la chiave per registrarne uno.
type deviceList struct {
	// Enabled: gli avvisi arrivano anche a Regia chiusa.
	Enabled   bool            `json:"enabled"`
	PublicKey string          `json:"public_key"`
	Devices   []notify.Device `json:"devices"`
}

func (s *Server) deviceList(ctx context.Context, tx pgx.Tx, memberID string) (deviceList, error) {
	setting, err := notify.GetPushSetting(ctx, tx)
	if err != nil {
		return deviceList{}, err
	}
	devices, err := notify.Devices(ctx, tx, memberID)
	return deviceList{Enabled: setting.Enabled, PublicKey: s.Push.PublicKey(), Devices: devices}, err
}

// recentAlerts restituisce gli avvisi nuovi e non letti di chi chiama, già scritti: li mostra la pagina aperta.
func (s *Server) recentAlerts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string][]notify.Alert, error) {
		items, err := notify.RecentAlerts(r.Context(), tx, p.MemberID)
		return map[string][]notify.Alert{"items": items}, err
	})
}

// listDevices elenca i dispositivi su cui chi chiama riceve gli avvisi a Regia chiusa.
func (s *Server) listDevices(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (deviceList, error) {
		return s.deviceList(r.Context(), tx, p.MemberID)
	})
}

// saveDevice registra il browser di chi chiama. L'indirizzo deve essere di un servizio conosciuto; con gli avvisi spenti
// dall'organizzazione risponde 409.
func (s *Server) saveDevice(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Endpoint string `json:"endpoint"`
		P256dh   string `json:"p256dh"`
		Auth     string `json:"auth"`
		Label    string `json:"label"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	d := webpush.Device{Endpoint: in.Endpoint, P256dh: decodeKey(in.P256dh), Auth: decodeKey(in.Auth)}
	if err := s.Push.Valid(d); err != nil {
		shared.ValidationProblem(w, r, "endpoint", err.Error())
		return
	}
	var out deviceList
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		ctx := r.Context()
		setting, err := notify.GetPushSetting(ctx, tx)
		if err != nil {
			return err
		}
		if !setting.Enabled {
			return errPushOff
		}
		if err := notify.SaveDevice(ctx, tx, p.MemberID, strings.TrimSpace(in.Label), d); err != nil {
			return err
		}
		out, err = s.deviceList(ctx, tx, p.MemberID)
		return err
	})
	if errors.Is(err, errPushOff) {
		shared.WriteProblem(w, r, http.StatusConflict, "push.off", err.Error())
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

var errPushOff = errors.New("gli avvisi a Regia chiusa sono spenti per l'organizzazione")

// decodeKey legge una chiave del browser; una illeggibile diventa vuota e la rifiuta il controllo del dispositivo.
func decodeKey(v string) []byte {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(v, "="))
	if err != nil {
		return nil
	}
	return b
}

// removeDevice toglie un dispositivo di chi chiama.
func (s *Server) removeDevice(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var found bool
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) (err error) {
		found, err = notify.RemoveDevice(r.Context(), tx, p.MemberID, r.PathValue("id"))
		return err
	})
	switch {
	case err != nil:
		s.Internal(w, r, err)
	case !found:
		shared.WriteProblem(w, r, http.StatusNotFound, "not_found", "dispositivo non trovato")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// pushOutcome è l'esito di una prova: ok, gone (il dispositivo non riceve più), refused o unreachable.
type pushOutcome struct {
	Result string `json:"result"`
}

func outcomeOf(err error) pushOutcome {
	var status webpush.StatusError
	switch {
	case err == nil:
		return pushOutcome{Result: "ok"}
	case errors.Is(err, webpush.ErrGone):
		return pushOutcome{Result: "gone"}
	case errors.As(err, &status):
		return pushOutcome{Result: "refused"}
	}
	return pushOutcome{Result: "unreachable"}
}

// testDevice manda subito un avviso di prova a un dispositivo di chi chiama e dice com'è andata.
func (s *Server) testDevice(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var target webpush.Device
	var found bool
	var lang string
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) (err error) {
		if target, found, err = notify.DeviceTarget(r.Context(), tx, p.MemberID, r.PathValue("id")); err != nil {
			return err
		}
		lang, err = i18n.MemberLang(r.Context(), tx, p.MemberID)
		return err
	})
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	if !found {
		shared.WriteProblem(w, r, http.StatusNotFound, "not_found", "dispositivo non trovato")
		return
	}
	shared.WriteJSON(w, http.StatusOK, outcomeOf(notify.SendAlert(r.Context(), s.Push, target, notify.TestAlert(lang))))
}

// getPushSetting dice se l'organizzazione manda gli avvisi a Regia chiusa e quante persone li hanno attivati.
func (s *Server) getPushSetting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (notify.PushSetting, error) {
		return notify.GetPushSetting(r.Context(), tx)
	})
}

// setPushSetting accende o spegne per l'organizzazione gli avvisi a Regia chiusa.
func (s *Server) setPushSetting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (notify.PushSetting, error) {
		ctx := r.Context()
		if err := notify.SetPush(ctx, tx, in.Enabled, p.MemberID); err != nil {
			return notify.PushSetting{}, err
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "tenant.browser_notifications.update", EntityType: "tenant", EntityID: p.TenantID,
			ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r)}, in); err != nil {
			return notify.PushSetting{}, err
		}
		return notify.GetPushSetting(ctx, tx)
	})
}

// serviceCheck dice se il server raggiunge il servizio di un browser.
type serviceCheck struct {
	Service string `json:"service"`
	Host    string `json:"host"`
	pushOutcome
}

const checkTimeout = 8 * time.Second

// checkPushServices prova dal server la strada verso ogni servizio: è la risposta a «che cosa devo aprire nel firewall».
func (s *Server) checkPushServices(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	ctx, cancel := context.WithTimeout(r.Context(), checkTimeout)
	defer cancel()
	out := make([]serviceCheck, len(webpush.Services))
	var wg sync.WaitGroup
	for i, service := range webpush.Services {
		wg.Go(func() {
			out[i] = serviceCheck{Service: service.Key, Host: service.Host, pushOutcome: outcomeOf(s.Push.Reach(ctx, service))}
		})
	}
	wg.Wait()
	shared.WriteJSON(w, http.StatusOK, map[string][]serviceCheck{"services": out})
}
