package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine/notify/internal/notifysql"
	"regia/internal/platform/i18n"
)

// Item è una notifica da mostrare, con chiave e titolo attuali dell'elemento.
type Item struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Payload lo definisce chi emette la notifica: il contenuto è libero, resta una mappa.
	Payload    map[string]any `json:"payload"`
	ElementID  *string        `json:"element_id"`
	ElementKey string         `json:"element_key"`
	Title      string         `json:"title"`
	Type       string         `json:"type"`
	ActorName  string         `json:"actor_name"`
	ReadAt     *time.Time     `json:"read_at"`
	CreatedAt  time.Time      `json:"created_at"`
	// Text è la frase delle email, per gli avvisi che la pagina non racconta con parole sue.
	Text string `json:"text,omitempty"`
}

// Page è una pagina di notifiche, dalla più recente; Next è il cursore della successiva.
type Page struct {
	Items []Item `json:"items"`
	Next  string `json:"next,omitempty"`
}

// List restituisce le notifiche del membro. cursor = valore Next della pagina precedente.
func List(ctx context.Context, tx pgx.Tx, memberID string, unreadOnly bool, limit int, cursor string) (Page, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	p := notifysql.ListNotificationsParams{MemberID: memberID, UnreadOnly: unreadOnly, RowLimit: int64(limit) + 1}
	if cursor != "" {
		at, id, ok := strings.Cut(cursor, "_")
		t, err := time.Parse(time.RFC3339Nano, at)
		if !ok || err != nil {
			return Page{}, errors.New("cursore non valido")
		}
		p.BeforeAt, p.BeforeID = pgtype.Timestamptz{Time: t, Valid: true}, &id
	}
	rows, err := notifysql.New(tx).ListNotifications(ctx, p)
	if err != nil {
		return Page{}, err
	}
	out := Page{Items: make([]Item, 0, len(rows))}
	for _, r := range rows {
		it := itemOf(r)
		if it.Kind == KindProgram {
			delete(it.Payload, "_defect")
			delete(it.Payload, "_condition")
			delete(it.Payload, "_test")
		}
		out.Items = append(out.Items, it)
	}
	// Una notifica senza autore è del sistema: si chiama «Sistema» o «System» a seconda della
	// lingua di chi legge (la si chiede una volta sola, e solo se serve). Nella stessa lingua va la frase degli avvisi sui progetti.
	lang := ""
	for i := range out.Items {
		it := &out.Items[i]
		if it.ActorName != "" && it.Kind != KindProject {
			continue
		}
		if lang == "" {
			var err error
			if lang, err = i18n.MemberLang(ctx, tx, memberID); err != nil {
				return Page{}, err
			}
		}
		if it.Kind == KindProject {
			it.Text = DescribeLang(lang, *it)
		}
		if it.ActorName == "" {
			it.ActorName = i18n.T(lang, "notify.system")
		}
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		last := out.Items[limit-1]
		out.Next = last.CreatedAt.UTC().Format(time.RFC3339Nano) + "_" + last.ID
	}
	return out, nil
}

// Unread conta le notifiche non lette (fino a 100: oltre basta "99+").
func Unread(ctx context.Context, tx pgx.Tx, memberID string) (int, error) {
	n, err := notifysql.New(tx).CountUnread(ctx, memberID)
	return int(n), err
}

// MarkRead segna come letta una notifica del membro; false se non esiste o non è sua.
func MarkRead(ctx context.Context, tx pgx.Tx, memberID, id string) (bool, error) {
	n, err := notifysql.New(tx).MarkRead(ctx, notifysql.MarkReadParams{ID: id, MemberID: memberID})
	return n > 0, err
}

// ResolveApproval chiude gli avvisi di firma di una richiesta di approvazione: quando si è deciso non c'è più
// niente da fare, e l'avviso non resta «non letto». memberID vuoto = tutti i destinatari (passo chiuso o richiesta conclusa).
func ResolveApproval(ctx context.Context, tx pgx.Tx, requestID, memberID string) error {
	return notifysql.New(tx).ResolveApproval(ctx, notifysql.ResolveApprovalParams{RequestID: requestID, MemberID: memberID})
}

// MarkAllRead segna come lette tutte le notifiche del membro; restituisce quante.
func MarkAllRead(ctx context.Context, tx pgx.Tx, memberID string) (int64, error) {
	return notifysql.New(tx).MarkAllRead(ctx, memberID)
}

// Prefs sono le preferenze di una persona: per ogni tipo, in app, per email e con gli avvisi del browser.
type Prefs struct {
	Kinds          []KindPref `json:"kinds"`
	EmailAvailable bool       `json:"email_available"` // il server ha un SMTP configurato
}

// KindPref è la scelta di una persona per un tipo di notifica: in app, per email e sui suoi dispositivi. Se Mandatory, in app arriva sempre perché lo decide l'organizzazione e si sceglie solo l'email.
type KindPref struct {
	Kind  string `json:"kind"`
	InApp bool   `json:"in_app"`
	Email bool   `json:"email"`
	// Mandatory: in app arriva sempre, lo decide l'organizzazione (KindOrg); si sceglie solo l'email.
	Mandatory bool `json:"mandatory,omitempty"`
	// Push: l'avviso compare anche fuori da Regia, sui dispositivi dove la persona l'ha attivato. Se nella richiesta manca,
	// la scelta resta quella che era.
	Push *bool `json:"push"`
	// Group: waiting, work o info (groups.go). Lo dice il server, che da qui decide che cosa nasce acceso.
	Group string `json:"group"`
}

// pushOn dice se un tipo arriva sui dispositivi: in partenza solo ciò che aspetta una risposta.
func pushOn(stored notifysql.GetPrefsRow, kind string) bool {
	if GroupOf(kind) == GroupWaiting {
		return !contains(stored.PushOffKinds, kind)
	}
	return contains(stored.PushOnKinds, kind)
}

// GetPrefs restituisce le preferenze: di default tutto attivo in app e per email, e sui dispositivi ciò che aspetta la persona.
func GetPrefs(ctx context.Context, tx pgx.Tx, memberID string) (Prefs, error) {
	stored, err := notifysql.New(tx).GetPrefs(ctx, memberID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Prefs{}, err
	}
	out := Prefs{EmailAvailable: EmailEnabled()}
	for _, k := range Kinds {
		push := pushOn(stored, k)
		out.Kinds = append(out.Kinds, KindPref{Kind: k, InApp: k == KindOrg || !contains(stored.MutedKinds, k), Email: !contains(stored.EmailMutedKinds, k),
			Mandatory: k == KindOrg, Push: &push, Group: GroupOf(k)})
	}
	return out, nil
}

// SetPrefs salva le preferenze; i tipi non indicati tornano alla scelta di partenza.
func SetPrefs(ctx context.Context, tx pgx.Tx, memberID string, kinds []KindPref) error {
	stored, err := notifysql.New(tx).GetPrefs(ctx, memberID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	muted, emailMuted, on, off := []string{}, []string{}, []string{}, []string{}
	for _, k := range kinds {
		if !ValidKind(k.Kind) {
			return fmt.Errorf("%w: %q", ErrUnknownKind, k.Kind)
		}
		// Gli avvisi dell'organizzazione in app non si tolgono: si può togliere solo l'email.
		if !k.InApp && k.Kind != KindOrg {
			muted = append(muted, k.Kind)
		}
		if !k.Email {
			emailMuted = append(emailMuted, k.Kind)
		}
		push := pushOn(stored, k.Kind)
		if k.Push != nil {
			push = *k.Push
		}
		switch waiting := GroupOf(k.Kind) == GroupWaiting; {
		case push && !waiting:
			on = append(on, k.Kind)
		case !push && waiting:
			off = append(off, k.Kind)
		}
	}
	return notifysql.New(tx).UpsertPrefs(ctx, notifysql.UpsertPrefsParams{MemberID: memberID, MutedKinds: muted, EmailMutedKinds: emailMuted, PushOnKinds: on, PushOffKinds: off})
}

// ErrUnknownKind: tipo di evento inesistente nelle preferenze.
var ErrUnknownKind = errors.New("tipo di notifica sconosciuto")

// WatchStatus dice se il membro segue l'elemento e perché.
type WatchStatus struct {
	Following bool `json:"following"`
	Auto      bool `json:"auto"`      // lo segue perché è autore o stakeholder
	Followers int  `json:"followers"` // quante persone lo seguono
}

// Watch fa seguire (follow = true) o smettere di seguire l'elemento. Smettere vale anche
// per chi lo segue in automatico: resta una riga con muted = true.
func Watch(ctx context.Context, tx pgx.Tx, elementID, memberID string, follow bool) error {
	return notifysql.New(tx).SetWatch(ctx, notifysql.SetWatchParams{ElementID: elementID, MemberID: memberID, Muted: !follow})
}

// Status restituisce lo stato di osservazione dell'elemento per il membro.
func Status(ctx context.Context, tx pgx.Tx, elementID, memberID string) (WatchStatus, error) {
	r, err := notifysql.New(tx).WatchStatus(ctx, notifysql.WatchStatusParams{ElementID: elementID, MemberID: memberID})
	return WatchStatus{Following: r.Following, Auto: r.Auto, Followers: int(r.Followers)}, err
}

func contains(v []string, s string) bool {
	for _, x := range v {
		if x == s {
			return true
		}
	}
	return false
}

// Silence silenzia (on = true) o riattiva gli avvisi informativi di un elemento per il membro.
// Silenziando, gli avvisi informativi già arrivati e non letti si segnano come letti. Le
// notifiche che chiedono un'azione non si toccano mai.
func Silence(ctx context.Context, tx pgx.Tx, memberID, elementID string, on bool) error {
	q := notifysql.New(tx)
	if !on {
		return q.DeleteSilence(ctx, notifysql.DeleteSilenceParams{MemberID: memberID, ElementID: elementID})
	}
	if err := q.InsertSilence(ctx, notifysql.InsertSilenceParams{MemberID: memberID, ElementID: elementID}); err != nil {
		return err
	}
	return q.ReadInformational(ctx, notifysql.ReadInformationalParams{MemberID: memberID, ElementID: elementID, Kinds: Informational})
}

// Silenced elenca gli elementi silenziati dal membro.
func Silenced(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	return notifysql.New(tx).ListSilenced(ctx, memberID)
}
