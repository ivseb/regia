package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
)

type externalItem struct {
	Address string `json:"address"`
	Way     string `json:"way,omitempty"`
}

type externalPush struct {
	Format      string         `json:"format"`
	Service     any            `json:"service"`
	Items       []externalItem `json:"items"`
	Complete    bool           `json:"complete,omitempty"`
	Environment string         `json:"environment,omitempty"`
}

// cmdExternal racconta a Regia i servizi di altri che l'applicazione usa. Gli indirizzi si danno a mano, da un file con un
// indirizzo per riga, o si leggono dalla registrazione di rete di una prova dal browser (HAR). Di un indirizzo parte solo il
// nome del server: percorsi e parametri possono contenere dati.
func (a *app) cmdExternal(args []string) int {
	fs := a.newFlagSet("external", true)
	var given, own, hars []string
	fs.Func("address", "", func(v string) error { given = append(given, v); return nil })
	fs.Func("own", "", func(v string) error { own = append(own, elenco(v)...); return nil })
	fs.Func("har", "", func(v string) error { hars = append(hars, v); return nil })
	file := fs.String("file", "", "")
	complete := fs.Bool("complete", false, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	if len(given) == 0 && len(hars) == 0 && *file == "" {
		a.errore("servono gli indirizzi: --address, --file o --har.")
		return 2
	}
	found, ok := a.foundServers(given, *file, hars)
	if !ok {
		return 2
	}
	items := []externalItem{}
	for _, h := range slices.Sorted(maps.Keys(found)) {
		if slices.ContainsFunc(own, func(o string) bool { n := serverName(o); return n != "" && (h == n || strings.HasSuffix(h, "."+n)) }) {
			continue
		}
		items = append(items, externalItem{Address: h, Way: found[h]})
	}
	if len(items) == 0 && !*complete {
		fmt.Fprintln(a.out, "Nessun indirizzo di altri: non mando niente. Con --complete Regia sa che non ce ne sono più.")
		return 0
	}
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	return a.sends("/api/v1/devsecops/external-services", externalPush{Format: formato, Service: svc,
		Items: items, Complete: *complete, Environment: a.g.ambiente}, false)
}

// foundServers raccoglie i server da tutto ciò che è stato dato, ognuno con come lo si usa quando si sa.
func (a *app) foundServers(given []string, file string, hars []string) (map[string]string, bool) {
	found := map[string]string{}
	if file != "" {
		b, err := leggi(a, file)
		if err != nil {
			return nil, false
		}
		for _, line := range strings.Split(string(b), "\n") {
			line, _, _ = strings.Cut(line, "#")
			given = append(given, strings.Fields(line)...)
		}
	}
	for _, g := range given {
		h := serverName(g)
		if h == "" {
			a.errore("«%s» non è un indirizzo: scrivi per esempio login.esempio.com o https://login.esempio.com.", g)
			return nil, false
		}
		found[h] = ""
	}
	for _, f := range hars {
		b, err := leggi(a, f)
		if err != nil {
			return nil, false
		}
		if !harServers(b, found) {
			a.errore("%s deve essere un file HAR (un JSON con «log.entries»).", f)
			return nil, false
		}
	}
	return found, true
}

// serverName tiene di un indirizzo solo il nome del server.
func serverName(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if !strings.Contains(raw, "://") {
		raw = "https://" + strings.TrimPrefix(raw, "//")
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.Contains(u.Hostname(), ".") {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "*.")
}

// harServers aggiunge i server chiamati durante una prova dal browser. Se da un server arriva uno script, il suo codice gira
// nelle nostre pagine; altrimenti le pagine lo chiamano soltanto.
func harServers(b []byte, found map[string]string) bool {
	var har struct {
		Log *struct {
			Entries []struct {
				Type    string `json:"_resourceType"`
				Request struct {
					URL string `json:"url"`
				} `json:"request"`
				Response struct {
					Content struct {
						MIME string `json:"mimeType"`
					} `json:"content"`
				} `json:"response"`
			} `json:"entries"`
		} `json:"log"`
	}
	if json.Unmarshal(b, &har) != nil || har.Log == nil {
		return false
	}
	for _, e := range har.Log.Entries {
		h := serverName(e.Request.URL)
		if h == "" || !strings.HasPrefix(e.Request.URL, "http") {
			continue
		}
		if e.Type == "script" || strings.Contains(e.Response.Content.MIME, "javascript") {
			found[h] = "page"
		} else if found[h] == "" {
			found[h] = "call"
		}
	}
	return true
}
