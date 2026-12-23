package main

import (
	"flag"
	"fmt"
	"slices"
	"strings"
)

// exposures sono le risposte a «chi la raggiunge?», dalla più aperta alla più chiusa.
var exposures = []string{"internet", "restricted", "internal", "isolated"}

// address è un indirizzo a cui risponde l'installazione e, se non vale per tutti, chi lo raggiunge.
type address struct {
	URL      string `json:"url"`
	Exposure string `json:"exposure,omitempty"`
}

// where è dove gira l'installazione e da dove si raggiunge. Le variabili servono a scriverlo una volta sola, nel modello
// condiviso o nelle impostazioni dell'ambiente, invece che in ogni progetto.
type where struct {
	platform, exposure string
	given              []string
	fromEnv            string
}

// whereFlags: --url è già l'indirizzo di Regia, quello dell'applicazione è --address.
func (a *app) whereFlags(fs *flag.FlagSet) *where {
	w := &a.where
	fs.StringVar(&w.platform, "platform", w.platform, "")
	fs.StringVar(&w.exposure, "exposure", w.exposure, "")
	fs.Func("address", "", func(v string) error { w.given = append(w.given, v); return nil })
	return w
}

func checkExposure(e string) error {
	if e != "" && !slices.Contains(exposures, e) {
		return fmt.Errorf("«%s» non dice chi la raggiunge: usa internet, restricted (solo con VPN o accesso), internal o isolated", e)
	}
	return nil
}

// addresses legge gli indirizzi dati a mano o, se non ce ne sono, dalla variabile.
func (w *where) addresses() ([]address, error) {
	given := w.given
	if len(given) == 0 {
		given = strings.Split(w.fromEnv, ",")
	}
	var list []address
	for _, g := range given {
		words := strings.Fields(g)
		if len(words) == 0 {
			continue
		}
		if len(words) > 2 {
			return nil, fmt.Errorf("l'indirizzo si scrive da solo o seguito da chi lo raggiunge, per esempio \"https://sito.it internet\": %q", g)
		}
		one := address{URL: words[0], Exposure: w.exposure}
		if len(words) == 2 {
			one.Exposure = words[1]
		}
		if !strings.HasPrefix(one.URL, "https://") && !strings.HasPrefix(one.URL, "http://") {
			return nil, fmt.Errorf("l'indirizzo deve cominciare con https:// o http://: %q", one.URL)
		}
		if err := checkExposure(one.Exposure); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, nil
}

// addTo aggiunge i campi da mandare. Con un solo indirizzo usa quelli che capisce anche una Regia meno recente.
func (w *where) addTo(body map[string]any) error {
	if err := checkExposure(w.exposure); err != nil {
		return err
	}
	list, err := w.addresses()
	if err != nil {
		return err
	}
	if p := strings.TrimSpace(w.platform); p != "" {
		body["platform"] = p
	}
	exposure := w.exposure
	switch {
	case len(list) > 1:
		body["addresses"] = list
		return nil
	case len(list) == 1:
		body["url"], exposure = list[0].URL, list[0].Exposure
	}
	if exposure != "" {
		body["exposure"] = exposure
	}
	return nil
}
