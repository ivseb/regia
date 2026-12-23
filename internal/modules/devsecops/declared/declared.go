// Package declared confronta ciò che una pipeline dice di un'installazione (dove risponde, chi la raggiunge, su che cosa
// gira) con ciò che Regia sa già, e decide che cosa vale subito e che cosa deve confermare una persona. Non tocca il
// database: lo usano sia chi riceve i rilasci sia chi mostra le differenze.
package declared

import (
	"net/url"
	"slices"
	"strings"
)

// Pipeline è chi ha detto un dato, quando non è stata una persona.
const Pipeline = "pipeline"

// Address è un indirizzo a cui risponde un'installazione, e da dove lo si raggiunge. L'indirizzo può mancare: si può
// sapere che è solo interna senza sapere come si chiama.
type Address struct {
	URL      string `json:"url"`
	Exposure string `json:"exposure"`
	Note     string `json:"note"`
	// From e Said dicono chi ha dato l'indirizzo e chi ha detto da dove si raggiunge: Pipeline, o vuoto se una persona.
	From string `json:"from,omitempty"`
	Said string `json:"said,omitempty"`
}

// Exposures sono i gradini, dal più aperto al più chiuso; vuoto è «non lo sappiamo».
var Exposures = []string{"internet", "restricted", "internal", "isolated"}

// MaxAddresses è quanti indirizzi può avere un'installazione.
const MaxAddresses = 20

// Declaration è l'ultima cosa detta dalla pipeline. Un campo vuoto non è stato detto.
type Declaration struct {
	Addresses []Address `json:"addresses,omitempty"`
	Platform  string    `json:"platform,omitempty"`
}

// Update aggiunge ciò che dice un rilascio nuovo: quello che non ripete resta come l'ha detto prima.
func (d Declaration) Update(next Declaration) (out Declaration, changed bool) {
	out = d
	if len(next.Addresses) > 0 {
		out.Addresses = next.Addresses
	}
	if next.Platform != "" {
		out.Platform = next.Platform
	}
	return out, out.Platform != d.Platform || !slices.Equal(out.Addresses, d.Addresses)
}

// Openest è il gradino dell'installazione: quello dell'indirizzo più aperto. Se di uno non si sa, e nessuno è su
// Internet, non si sa nemmeno dell'installazione.
func Openest(list []Address) string {
	best := ""
	for _, e := range slices.Backward(Exposures) {
		if slices.ContainsFunc(list, func(a Address) bool { return a.Exposure == e }) {
			best = e
		}
	}
	if best != Exposures[0] && slices.ContainsFunc(list, func(a Address) bool { return a.Exposure == "" }) {
		return ""
	}
	return best
}

// Opens dice se il rilascio porta su Internet un'installazione che finora non risultava aperta, anche quando deve ancora
// confermarlo una persona. Se prima non si sapeva niente conta solo il primo rilascio: negli altri casi l'applicazione
// può essere aperta da anni, e lo si è soltanto scoperto.
func Opens(cur []Address, before, now Declaration, first bool) bool {
	if Openest(now.Addresses) != Exposures[0] || Openest(before.Addresses) == Exposures[0] || Openest(cur) == Exposures[0] {
		return false
	}
	return first || slices.ContainsFunc(cur, func(a Address) bool { return a.Exposure != "" })
}

// AddressKey confronta gli indirizzi come li scrivono le persone: senza schema, maiuscole e barra finale.
func AddressKey(s string) string {
	s = strings.TrimSpace(s)
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		s = u.Host + u.Path
	}
	return strings.TrimRight(strings.ToLower(s), "/")
}

// Fold confronta i nomi senza badare a maiuscole e spazi doppi.
func Fold(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// safer: passando da un gradino all'altro l'applicazione risulterebbe meno a rischio. Non saperlo pesa meno solo di
// «aperta a Internet».
func safer(from, to string) bool {
	risk := map[string]int{"internet": 5, "": 4, "restricted": 3, "internal": 2, "isolated": 1}
	return from != "" && risk[to] < risk[from]
}

// Reconcile dà gli indirizzi che valgono da adesso (now) e quelli che varrebbero accettando tutto ciò che dice la
// pipeline (next). Quando differiscono deve decidere una persona: succede se contraddicono ciò che ha scritto qualcuno,
// o se l'applicazione risulterebbe meno esposta di prima. Altrimenti basterebbe una riga in una pipeline per far sparire
// un rischio. Ripetere la stessa cosa non cambia niente.
func Reconcile(cur, said []Address) (now, next []Address) {
	if len(said) == 0 {
		return cur, cur
	}
	return merge(cur, said, false), merge(cur, said, true)
}

func merge(cur, said []Address, accept bool) []Address {
	list := slices.Clone(cur)
	if len(said) == 1 && said[0].URL == "" {
		return everywhere(list, said[0].Exposure, accept)
	}
	matched := make([]bool, len(list), len(list)+len(said))
	fresh := 0
	for _, d := range said {
		if indexOf(list, d.URL) < 0 {
			fresh++
		}
	}
	for _, d := range said {
		i := indexOf(list, d.URL)
		if i < 0 {
			i = place(list, matched, said, fresh)
		}
		if i < 0 {
			if len(list) >= MaxAddresses {
				continue
			}
			list, matched = append(list, Address{}), append(matched, false)
			i = len(list) - 1
		}
		if AddressKey(list[i].URL) != AddressKey(d.URL) {
			list[i].URL, list[i].From = d.URL, Pipeline
		}
		matched[i] = true
		expose(&list[i], d.Exposure, accept)
	}
	return withdraw(list, matched, accept)
}

func indexOf(list []Address, address string) int {
	key := AddressKey(address)
	return slices.IndexFunc(list, func(a Address) bool { return a.URL != "" && AddressKey(a.URL) == key })
}

// place cerca chi può prendere un indirizzo nuovo: una riga che ancora non ne ha uno, o l'unico indirizzo della pipeline
// che non c'è più, se ne arriva uno solo al suo posto. In quel caso ha cambiato nome, e chi lo raggiunge resta lo stesso.
func place(list []Address, matched []bool, said []Address, fresh int) int {
	gone := -1
	for i, a := range list {
		switch {
		case matched[i]:
		case a.URL == "":
			return i
		case a.From == Pipeline && fresh == 1 && indexOf(said, a.URL) < 0:
			if gone >= 0 {
				return -1
			}
			gone = i
		}
	}
	return gone
}

func expose(a *Address, exposure string, accept bool) {
	switch {
	case exposure == "" || exposure == a.Exposure:
	case a.Exposure == "", accept, a.Said == Pipeline && !safer(a.Exposure, exposure):
		a.Exposure, a.Said = exposure, Pipeline
	}
}

// everywhere: la pipeline dice chi raggiunge l'installazione senza dire a quale indirizzo. Vale per tutti quelli di cui
// nessuna persona ha detto altro.
func everywhere(list []Address, exposure string, accept bool) []Address {
	if len(list) == 0 {
		list = append(list, Address{})
	}
	for i := range list {
		if len(list) == 1 || list[i].Exposure == "" || list[i].Said == Pipeline {
			expose(&list[i], exposure, accept)
		}
	}
	return list
}

// withdraw toglie gli indirizzi dati dalla pipeline che non nomina più. Quelli scritti da una persona restano.
func withdraw(list []Address, matched []bool, accept bool) []Address {
	var kept []Address
	for i, a := range list {
		if matched[i] || a.From != Pipeline {
			kept = append(kept, a)
		}
	}
	if len(kept) == len(list) || (!accept && safer(Openest(list), Openest(kept))) {
		return list
	}
	return kept
}

// Step è un cambiamento che aspetta una persona. Gone: l'indirizzo non c'è più.
type Step struct {
	Address string `json:"address"`
	From    string `json:"from"`
	To      string `json:"to"`
	Gone    bool   `json:"gone"`
}

// Waiting elenca che cosa cambierebbe accettando ciò che dice la pipeline.
func Waiting(now, next []Address) []Step {
	var out []Step
	for i, a := range now {
		j := indexOf(next, a.URL)
		if a.URL == "" && i < len(next) {
			j = i
		}
		switch {
		case j < 0:
			out = append(out, Step{Address: a.URL, From: a.Exposure, Gone: true})
		case next[j].Exposure != a.Exposure:
			out = append(out, Step{Address: a.URL, From: a.Exposure, To: next[j].Exposure})
		}
	}
	return out
}

// Guards sono le protezioni che bloccano, per piattaforma.
type Guards map[string][]string

// Move dice se un'installazione può passare da sola alla piattaforma nominata dalla pipeline. Non può se l'ha scelta una
// persona, o se di là troverebbe una protezione che di qua non ha: anche così un rischio sparirebbe senza che nessuno guardi.
func (g Guards) Move(from, to string, bySomeone bool) bool {
	if from == "" {
		return true
	}
	return !bySomeone && !slices.ContainsFunc(g[to], func(p string) bool { return !slices.Contains(g[from], p) })
}

// words sono le parole con cui si nomina di solito un fornitore o un tipo di piattaforma.
var words = map[string]string{"aws": "aws", "amazon": "aws", "ec2": "aws", "eks": "aws", "azure": "azure", "aks": "azure", "gcp": "google", "gcloud": "google",
	"gke": "google", "google": "google", "proxmox": "proxmox", "vmware": "vmware", "vsphere": "vmware", "openshift": "openshift", "ocp": "openshift",
	"kubernetes": "kubernetes", "k8s": "kubernetes"}

// Named elenca i fornitori e i tipi di piattaforma nominati in un testo.
func Named(text string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r != '8' && r != '2' && (r < 'a' || r > 'z') }) {
		if v := words[w]; v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// Kind intuisce dal nome che piattaforma è; ciò che non si capisce resta da completare.
func Kind(name string) (kind, provider string) {
	kind = "other"
	for _, v := range Named(name) {
		if v == "openshift" || v == "kubernetes" {
			kind = v
		} else if provider == "" {
			provider = v
		}
	}
	return kind, provider
}
