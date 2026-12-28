package discovery

import (
	"context"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
	"regia/internal/platform/i18n"
)

// maxFirstWords è la lunghezza di un nome provvisorio: abbastanza per riconoscerlo in elenco.
const maxFirstWords = 60

// firstWords ricava un nome provvisorio dal racconto: la prima frase, tagliata a parole intere. Senza racconto è un nome generico.
func firstWords(ctx context.Context, goal string) string {
	text := strings.Join(strings.Fields(goal), " ")
	if at := strings.IndexAny(text, "?!;"); at > 0 {
		text = text[:at]
	}
	if at := strings.Index(text, ". "); at > 0 {
		text = text[:at]
	}
	runes := []rune(text)
	if len(runes) > maxFirstWords {
		cut := maxFirstWords
		for cut > maxFirstWords/2 && !unicode.IsSpace(runes[cut]) {
			cut--
		}
		return strings.TrimRight(string(runes[:cut]), " ,:") + "…"
	}
	if text = strings.TrimRight(text, " .,:"); text == "" {
		return i18n.T(i18n.Lang(ctx), "discovery.unnamed")
	}
	return text
}

// DueName è una Discovery che aspetta un nome, con la persona a nome della quale si chiede all'AI.
type DueName struct {
	TenantID, DiscoveryID, MemberID string
	Tries                           int
}

// SetIntent salva il nome o il problema scritti da una persona; nil lascia com'è.
func SetIntent(ctx context.Context, tx pgx.Tx, id string, title, goal *string) error {
	return discoverysql.New(tx).SetIntent(ctx, discoverysql.SetIntentParams{ID: id, Title: title, Goal: goal})
}

// DueNames elenca le Discovery senza un nome proprio in tutte le organizzazioni. Va chiamata con la connessione di servizio.
func DueNames(ctx context.Context, conn discoverysql.DBTX) ([]DueName, error) {
	rows, err := discoverysql.New(conn).DueNames(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DueName, len(rows))
	for i, r := range rows {
		out[i] = DueName{TenantID: r.TenantID, DiscoveryID: r.DiscoveryID, MemberID: r.MemberID, Tries: int(r.Tries)}
	}
	return out, nil
}

// ClaimName prende una proposta da scrivere; false se nel frattempo l'ha presa un altro o una persona ha già scritto.
func ClaimName(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	n, err := discoverysql.New(tx).ClaimName(ctx, id)
	return n == 1, err
}

// KeepName rinnova la prenotazione di una proposta in corso. Va chiamata con la connessione di servizio.
func KeepName(ctx context.Context, conn discoverysql.DBTX, d DueName) error {
	return discoverysql.New(conn).KeepName(ctx, discoverysql.KeepNameParams{TenantID: d.TenantID, ID: d.DiscoveryID})
}

// ProposeIntent salva nome e problema proposti dall'AI senza toccare ciò che ha scritto una persona; false se non servono più.
func ProposeIntent(ctx context.Context, tx pgx.Tx, id, title, goal string) (bool, error) {
	n, err := discoverysql.New(tx).ProposeIntent(ctx, discoverysql.ProposeIntentParams{ID: id, Title: title, Goal: goal})
	return n == 1, err
}

// PauseName rimanda la proposta perché il servizio AI non risponde. Va chiamata con la connessione di servizio.
func PauseName(ctx context.Context, conn discoverysql.DBTX, d DueName) error {
	return discoverysql.New(conn).PauseName(ctx, discoverysql.PauseNameParams{TenantID: d.TenantID, ID: d.DiscoveryID})
}

// GiveUpName rinuncia alla proposta: resta il nome provvisorio. Va chiamata con la connessione di servizio.
func GiveUpName(ctx context.Context, conn discoverysql.DBTX, d DueName) error {
	return discoverysql.New(conn).GiveUpName(ctx, discoverysql.GiveUpNameParams{TenantID: d.TenantID, ID: d.DiscoveryID})
}
