package externals

import (
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"regia/internal/engine"
)

// localNames sono i nomi che esistono solo dentro la nostra rete.
var localNames = []string{".local", ".localhost", ".internal", ".lan", ".home", ".corp", ".svc", ".test", ".example", ".invalid", ".arpa"}

// host ricava il nome del server da un indirizzo scritto in qualunque modo. Vuoto se non è un nome pubblico: un numero, un
// nome della rete interna o qualcosa che non è un indirizzo.
func host(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if !strings.Contains(raw, "://") {
		raw = "https://" + strings.TrimPrefix(raw, "//")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	h := strings.TrimSuffix(strings.TrimPrefix(u.Hostname(), "*."), ".")
	if _, err := netip.ParseAddr(h); err == nil || !strings.Contains(h, ".") || len(h) > 253 || strings.ContainsAny(h, " _,;*") {
		return ""
	}
	if slices.ContainsFunc(localNames, func(end string) bool { return strings.HasSuffix(h, end) }) {
		return ""
	}
	return h
}

// under: h è il nome dato o sta sotto.
func under(h, name string) bool { return h == name || strings.HasSuffix(h, "."+name) }

// book riconosce un indirizzo: di quale servizio è già, o se è nostro.
type book struct {
	owner map[string]string // nome del server → servizio
	ours  []string
}

// find è il servizio che risponde a quell'indirizzo; vince il nome più preciso.
func (b *book) find(h string) string {
	for name := h; name != ""; _, name, _ = strings.Cut(name, ".") {
		if id := b.owner[name]; id != "" {
			return id
		}
	}
	return ""
}

func (b *book) own(h string) bool {
	return slices.ContainsFunc(b.ours, func(name string) bool { return under(h, name) })
}

// cleanAddresses ripulisce gli indirizzi scritti da una persona.
func cleanAddresses(raw []string) ([]string, error) {
	out := []string{}
	for _, r := range raw {
		if strings.TrimSpace(r) == "" {
			continue
		}
		h := host(r)
		if h == "" {
			return nil, engine.InvalidValue("addresses", "«%s» non è l'indirizzo di un servizio su Internet, per esempio login.esempio.com", r)
		}
		if !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	if len(out) > maxAddresses {
		return nil, engine.InvalidValue("addresses", "al massimo %d indirizzi", maxAddresses)
	}
	return out, nil
}
