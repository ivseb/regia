package notify

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify/internal/notifysql"
	"regia/internal/platform/clip"
	"regia/internal/platform/i18n"
	"regia/internal/platform/webpush"
)

const (
	// maxDevices: oltre, il più vecchio lascia il posto. Reinstallare un browser lascia indietro righe che nessuno toglie.
	maxDevices = 10
	// alertWindow è quanto indietro guarda una pagina aperta: una notifica più vecchia non è più una novità.
	alertWindow = 10 * time.Minute
)

// PushSetting dice se l'organizzazione manda gli avvisi anche a Regia chiusa, e quanti li hanno attivati.
type PushSetting struct {
	Enabled bool `json:"enabled"`
	Devices int  `json:"devices"`
	People  int  `json:"people"`
}

// Device è un browser su cui una persona riceve gli avvisi. Endpoint serve al browser per riconoscersi nell'elenco.
type Device struct {
	ID         string     `json:"id"`
	Label      string     `json:"label"`
	Endpoint   string     `json:"endpoint"`
	Service    string     `json:"service"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSentAt *time.Time `json:"last_sent_at"`
	// Failing: l'ultimo avviso non è partito.
	Failing bool `json:"failing"`
}

// Alert è un avviso pronto da mostrare sul dispositivo.
type Alert struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

const alertTitle = "Regia"

func alertOf(lang string, it Item) Alert {
	url := itemPath(it)
	switch url {
	case "":
		url = "/notifications"
	case "/requests?sel=" + it.ElementKey:
		// La pagina dell'elemento porta al posto giusto anche chi ha solo il portale.
		url = "/e/" + it.ElementKey
	}
	return Alert{ID: it.ID, Title: alertTitle, Body: PushText(lang, it), URL: url}
}

// GetPushSetting legge la scelta dell'organizzazione; senza scelta gli avvisi a Regia chiusa sono spenti.
func GetPushSetting(ctx context.Context, tx pgx.Tx) (PushSetting, error) {
	r, err := notifysql.New(tx).PushSetting(ctx)
	return PushSetting{Enabled: r.Enabled, Devices: int(r.Devices), People: int(r.People)}, err
}

// SetPush accende o spegne gli avvisi a Regia chiusa per l'organizzazione. I dispositivi restano registrati.
func SetPush(ctx context.Context, tx pgx.Tx, enabled bool, memberID string) error {
	return notifysql.New(tx).SetPushSetting(ctx, notifysql.SetPushSettingParams{Enabled: enabled, MemberID: memberID})
}

// Devices elenca i dispositivi di una persona.
func Devices(ctx context.Context, tx pgx.Tx, memberID string) ([]Device, error) {
	rows, err := notifysql.New(tx).ListDevices(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(rows))
	for _, r := range rows {
		service, _ := webpush.ServiceOf(r.Endpoint)
		d := Device{ID: r.ID, Label: r.Label, Endpoint: r.Endpoint, Service: service.Key, CreatedAt: r.CreatedAt.Time, Failing: r.LastError != ""}
		if r.LastSentAt.Valid {
			d.LastSentAt = &r.LastSentAt.Time
		}
		out = append(out, d)
	}
	return out, nil
}

// SaveDevice registra un browser per la persona, togliendolo a chi l'aveva prima.
func SaveDevice(ctx context.Context, tx pgx.Tx, memberID, label string, d webpush.Device) error {
	q := notifysql.New(tx)
	if _, err := q.SaveDevice(ctx, notifysql.SaveDeviceParams{MemberID: memberID, Endpoint: d.Endpoint, P256dh: d.P256dh, Auth: d.Auth,
		Label: clip.Runes(label, 80)}); err != nil {
		return err
	}
	return q.TrimDevices(ctx, notifysql.TrimDevicesParams{MemberID: memberID, Keep: maxDevices})
}

// RemoveDevice toglie un dispositivo della persona; falso se non è suo o non c'è.
func RemoveDevice(ctx context.Context, tx pgx.Tx, memberID, id string) (bool, error) {
	n, err := notifysql.New(tx).DeleteDevice(ctx, notifysql.DeleteDeviceParams{MemberID: memberID, ID: id})
	return n > 0, err
}

// DeviceTarget è l'indirizzo di un dispositivo della persona, per l'avviso di prova; falso se non è suo o non c'è.
func DeviceTarget(ctx context.Context, tx pgx.Tx, memberID, id string) (webpush.Device, bool, error) {
	rows, err := notifysql.New(tx).ListDevices(ctx, memberID)
	if err != nil {
		return webpush.Device{}, false, err
	}
	for _, r := range rows {
		if r.ID == id {
			return webpush.Device{Endpoint: r.Endpoint, P256dh: r.P256dh, Auth: r.Auth}, true, nil
		}
	}
	return webpush.Device{}, false, nil
}

// TestAlert è l'avviso di prova.
func TestAlert(lang string) Alert {
	return Alert{ID: "test", Title: alertTitle, Body: i18n.T(lang, "push.test"), URL: "/profile#notifications"}
}

// pushWanted legge quali tipi la persona vuole sui dispositivi. Uno spento in Regia non nasce nemmeno, quindi non arriva.
func pushWanted(ctx context.Context, q *notifysql.Queries, memberID string) (func(kind string) bool, error) {
	stored, err := q.GetPrefs(ctx, memberID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return func(kind string) bool { return pushOn(stored, kind) }, nil
}

// RecentAlerts sono gli avvisi nuovi e non letti di una persona, per la pagina aperta che li mostra da sé.
func RecentAlerts(ctx context.Context, tx pgx.Tx, memberID string) ([]Alert, error) {
	q := notifysql.New(tx)
	ids, err := q.RecentUnread(ctx, notifysql.RecentUnreadParams{MemberID: memberID, WindowSeconds: alertWindow.Seconds()})
	if err != nil || len(ids) == 0 {
		return []Alert{}, err
	}
	wanted, err := pushWanted(ctx, q, memberID)
	if err != nil {
		return nil, err
	}
	out := []Alert{}
	for _, id := range ids {
		row, err := q.EmailNotification(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // nel frattempo è diventata riservata
		}
		if err != nil {
			return nil, err
		}
		if it := emailItemOf(row); wanted(it.Kind) {
			out = append(out, alertOf(i18n.Norm(row.Locale), it))
		}
	}
	return out, nil
}
