package shared

import (
	"context"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
	"regia/internal/platform/i18n"
)

// LangCtx lega al contesto la lingua effettiva di chi chiama, la stessa dell'interfaccia (scelta del membro,
// poi tenant, poi browser, poi italiano): il motore e i moduli la leggono con i18n.Lang per i testi che compongono (nomi dei
// fatti e delle azioni, «Sistema» nella storia). Un errore di lettura lascia l'italiano.
func LangCtx(ctx context.Context, tx pgx.Tx, p *auth.Principal) context.Context {
	lang, err := i18n.CallerLang(ctx, tx, p.MemberID)
	if err != nil {
		lang = i18n.Default
	}
	return i18n.WithLang(ctx, lang)
}
