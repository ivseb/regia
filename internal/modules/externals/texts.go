package externals

import "regia/internal/platform/i18n"

func init() {
	i18n.Register(map[string]i18n.Msg{
		"externals.received": {
			It: "{service}: {known} servizi esterni già in elenco, {new} da censire, {lost} non più trovati, {skipped} indirizzi nostri o non pubblici",
			En: "{service}: {known} external services already listed, {new} to be recorded, {lost} no longer found, {skipped} addresses of ours or not public",
		},
	})
}
