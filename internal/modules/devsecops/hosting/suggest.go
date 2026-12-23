package hosting

import (
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"regia/internal/modules/devsecops/internal/hostingsql"
)

// Da che cosa nasce una proposta.
const (
	FromPrivate = "private" // l'indirizzo è di una rete interna
	FromNetwork = "network" // le altre installazioni della stessa rete sono descritte così
	FromPublic  = "public"  // il nome è pubblico: forse è aperta a Internet, forse no
	FromSame    = "same"    // le altre installazioni della stessa applicazione sono descritte così
	FromCard    = "card"    // lo dice la scheda dell'applicazione
	FromNothing = ""
)

type install = hostingsql.InstallationsToDescribeRow

// hint è ciò che si propone per un'installazione. Sure falso: va controllato prima di confermare.
type hint struct {
	Exposure, ExposureFrom string
	Platform, PlatformFrom string
	Network                string
	Sure                   bool
}

// internalSuffixes sono i domini che per convenzione non si risolvono da Internet.
var internalSuffixes = []string{".local", ".lan", ".intranet", ".internal", ".corp", ".home.arpa", ".svc", ".localdomain", ".private"}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// network è il dominio che contiene il nome: le macchine della stessa rete di solito lo condividono. Un dominio di
// primo livello da solo non dice niente.
func network(host string) string {
	if _, err := netip.ParseAddr(host); err == nil {
		return ""
	}
	_, parent, ok := strings.Cut(host, ".")
	if !ok || !strings.Contains(parent, ".") {
		return ""
	}
	return parent
}

// private: l'indirizzo non si può raggiungere da Internet.
func private(host string) bool {
	if host == "" {
		return false
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast()
	}
	return !strings.Contains(host, ".") || slices.ContainsFunc(internalSuffixes, func(s string) bool { return strings.HasSuffix(host, s) })
}

// tally conta i valori visti per ogni chiave: una proposta vale solo se sono tutti d'accordo.
type tally map[string]map[string]int

func (t tally) add(key, value string) {
	if key == "" || value == "" {
		return
	}
	if t[key] == nil {
		t[key] = map[string]int{}
	}
	t[key][value]++
}

// agreed è il valore su cui concordano tutti, se lo dicono almeno in min.
func (t tally) agreed(key string, min int) string {
	if len(t[key]) != 1 {
		return ""
	}
	for v, n := range t[key] {
		if n >= min {
			return v
		}
	}
	return ""
}

// advisor propone a partire da ciò che è già descritto.
type advisor struct {
	exposureOfNet, platformOfNet tally
	exposureOfApp, platformOfApp tally
	platforms                    []hostingsql.PlatformsRow
}

func newAdvisor(all []install, platforms []hostingsql.PlatformsRow) *advisor {
	a := &advisor{exposureOfNet: tally{}, platformOfNet: tally{}, exposureOfApp: tally{}, platformOfApp: tally{}, platforms: platforms}
	for _, i := range all {
		net := network(hostOf(i.Url))
		a.exposureOfNet.add(net, i.Exposure)
		a.platformOfNet.add(net, i.PlatformID)
		a.exposureOfApp.add(i.ApplicationID+"|"+i.Environment, i.Exposure)
		a.platformOfApp.add(i.ApplicationID+"|"+i.Environment, i.PlatformID)
	}
	return a
}

func (a *advisor) hint(i install) hint {
	host := hostOf(i.Url)
	h := hint{Network: network(host), Sure: true}
	app := i.ApplicationID + "|" + i.Environment
	if i.Exposure == "" {
		switch {
		case private(host):
			h.Exposure, h.ExposureFrom = "internal", FromPrivate
		case a.exposureOfNet.agreed(h.Network, 2) != "":
			h.Exposure, h.ExposureFrom = a.exposureOfNet.agreed(h.Network, 2), FromNetwork
		case host != "":
			h.Exposure, h.ExposureFrom, h.Sure = "internet", FromPublic, false
		case a.exposureOfApp.agreed(app, 1) != "":
			h.Exposure, h.ExposureFrom, h.Sure = a.exposureOfApp.agreed(app, 1), FromSame, false
		}
	}
	if i.PlatformID == "" {
		switch {
		case a.platformOfNet.agreed(h.Network, 2) != "":
			h.Platform, h.PlatformFrom = a.platformOfNet.agreed(h.Network, 2), FromNetwork
		case a.platformOfApp.agreed(app, 1) != "":
			h.Platform, h.PlatformFrom = a.platformOfApp.agreed(app, 1), FromSame
		default:
			if h.Platform = a.byCard(i.Hosting); h.Platform != "" {
				h.PlatformFrom = FromCard
			}
		}
	}
	return h
}

// providerWords sono le parole con cui la scheda di un'applicazione di solito nomina un fornitore o un tipo.
var providerWords = map[string]string{"aws": "aws", "amazon": "aws", "ec2": "aws", "azure": "azure", "gcp": "google", "gcloud": "google", "google": "google",
	"proxmox": "proxmox", "vmware": "vmware", "vsphere": "vmware", "openshift": "openshift", "kubernetes": "kubernetes", "k8s": "kubernetes"}

// byCard cerca la piattaforma di cui parla la scheda: per nome, altrimenti per fornitore o tipo se ce n'è una sola.
func (a *advisor) byCard(hosting string) string {
	text := strings.ToLower(strings.TrimSpace(hosting))
	if text == "" {
		return ""
	}
	for _, p := range a.platforms {
		if name := strings.ToLower(p.Name); name == text || (len(name) > 3 && strings.Contains(text, name)) {
			return p.ID
		}
	}
	found := map[string]bool{}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return r != '8' && r != '2' && (r < 'a' || r > 'z') }) {
		for _, p := range a.platforms {
			if v := providerWords[w]; v != "" && (p.Provider == v || p.Kind == v) {
				found[p.ID] = true
			}
		}
	}
	if len(found) != 1 {
		return ""
	}
	for id := range found {
		return id
	}
	return ""
}

// odd dice se ciò che è scritto non torna con l'indirizzo o con chi la chiama.
func odd(i install) string {
	host := hostOf(i.Url)
	ip, err := netip.ParseAddr(host)
	public := err == nil && !private(host) && ip.IsGlobalUnicast()
	switch {
	case i.Exposure == "internet" && private(host):
		return "private_address"
	case (i.Exposure == "internal" || i.Exposure == "isolated") && public:
		return "public_address"
	case i.Exposure == "isolated" && i.Called:
		return "isolated_called"
	}
	return ""
}
