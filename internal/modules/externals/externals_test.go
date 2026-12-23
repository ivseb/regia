package externals

import (
	"slices"
	"testing"
	"time"

	"regia/internal/engine"
	"regia/internal/platform/rbac"
)

var now = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

// full è un servizio a cui non manca niente.
func full() Item {
	return Item{OwnerID: "m", DataLevel: "personal", Region: "eu", Agreement: Agreement{Kind: "contract", Until: "2027-12-31"}}
}

func TestAssess(t *testing.T) {
	yesterday, today := now.AddDate(0, 0, -1), now
	cases := []struct {
		name     string
		change   func(x *Item)
		status   string
		new      bool
		unused   bool
		accepted []string
		state    string
		gaps     []string
	}{
		{name: "niente manca", state: StateOK},
		{name: "nessuno l'ha descritto", new: true, change: func(x *Item) { *x = Item{} }, state: StateNew},
		{name: "senza responsabile né dati", change: func(x *Item) { x.OwnerID, x.DataLevel = "", "" }, state: StateFix, gaps: []string{GapOwner, GapData}},
		{name: "dati di persone senza accordo né luogo", change: func(x *Item) { x.Agreement, x.Region = Agreement{Kind: "none"}, "" }, state: StateFix, gaps: []string{GapDeal, GapRegion}},
		{name: "senza dati di persone accordo e luogo non servono", change: func(x *Item) { x.DataLevel, x.Agreement, x.Region = "usage", Agreement{}, "outside" }, state: StateOK},
		{name: "fuori dall'Unione", change: func(x *Item) { x.Region = "outside" }, state: StateFix, gaps: []string{GapOutside}},
		{name: "fuori dall'Unione, va bene così", change: func(x *Item) { x.Region = "outside" }, accepted: []string{GapOutside}, state: StateOK, gaps: []string{GapOutside}},
		{name: "accettato altro", change: func(x *Item) { x.Region, x.OwnerID = "outside", "" }, accepted: []string{GapOutside}, state: StateFix, gaps: []string{GapOwner, GapOutside}},
		{name: "scade oggi", change: func(x *Item) { x.Agreement.Until = "2026-12-23" }, state: StateFix, gaps: []string{GapExpiring}},
		{name: "scade fra sessanta giorni", change: func(x *Item) { x.Agreement.Until = "2027-02-21" }, state: StateFix, gaps: []string{GapExpiring}},
		{name: "scade fra sessantuno giorni", change: func(x *Item) { x.Agreement.Until = "2027-02-22" }, state: StateOK},
		{name: "scaduto ieri", change: func(x *Item) { x.Agreement.Until = "2026-12-22" }, state: StateFix, gaps: []string{GapExpired}},
		{name: "nessuno lo usa", unused: true, state: StateFix, gaps: []string{GapUnused}},
		{name: "lo usano le persone", unused: true, change: func(x *Item) { x.People = "le Vendite" }, state: StateOK},
		{name: "tolto", status: "retired", change: func(x *Item) { x.Status, x.StillFound, x.LastFound = &Note{At: &today}, true, &yesterday }, state: StateRetired},
		{name: "tolto ma trovato dopo", status: "retired", change: func(x *Item) { x.Status, x.StillFound, x.LastFound = &Note{At: &yesterday}, true, &today }, state: StateFix, gaps: []string{GapBack}},
		{name: "tolto e confermato", status: "retired", change: func(x *Item) { x.Status, x.LastFound = &Note{At: &yesterday}, &today }, state: StateRetired},
		{name: "nostro", status: "ours", new: true, state: StateOurs},
	}
	for _, c := range cases {
		x := full()
		if c.change != nil {
			c.change(&x)
		}
		x.assess(c.status, !c.new, !c.unused, c.accepted, now)
		var got []string
		for _, g := range x.Gaps {
			got = append(got, g.Code)
		}
		if x.State != c.state || !slices.Equal(got, c.gaps) {
			t.Errorf("%s: %s %v, atteso %s %v", c.name, x.State, got, c.state, c.gaps)
		}
	}
}

func TestHost(t *testing.T) {
	for raw, want := range map[string]string{
		"https://Login.Vendor.com/authorize?x=1": "login.vendor.com", "login.vendor.com": "login.vendor.com", "//cdn.vendor.com/a.js": "cdn.vendor.com",
		"*.vendor.com": "vendor.com", "vendor.com:8443": "vendor.com", "http://10.0.0.1/": "", "[::1]": "", "localhost": "", "db.internal": "", "api.svc": "",
		"": "", "due parole.com": "", "https://": "",
	} {
		if got := host(raw); got != want {
			t.Errorf("host(%q) = %q, atteso %q", raw, got, want)
		}
	}
}

// Un indirizzo è del servizio con il nome più preciso; un nome che finisce allo stesso modo non basta.
func TestBook(t *testing.T) {
	b := &book{owner: map[string]string{"vendor.com": "general", "maps.vendor.com": "maps"}, ours: []string{"acme.it"}}
	for h, want := range map[string]string{"maps.vendor.com": "maps", "eu.maps.vendor.com": "maps", "www.vendor.com": "general", "notvendor.com": "", "other.com": ""} {
		if got := b.find(h); got != want {
			t.Errorf("find(%s) = %q, atteso %q", h, got, want)
		}
	}
	if !b.own("shop.acme.it") || b.own("notacme.it") {
		t.Error("indirizzi nostri riconosciuti male")
	}
}

func TestInputClean(t *testing.T) {
	ok := Input{Name: " Login ", Way: "call", Addresses: []string{"https://login.vendor.com/x", "login.vendor.com", " "}}
	if err := ok.clean(); err != nil || ok.Name != "Login" || !slices.Equal(ok.Addresses, []string{"login.vendor.com"}) {
		t.Errorf("%v %+v", err, ok)
	}
	for _, bad := range []Input{{Way: "call"}, {Name: "x"}, {Name: "x", Way: "boh"}, {Name: "x", Way: "call", Region: "mars"}, {Name: "x", Way: "saas", Addresses: []string{"10.0.0.1"}}} {
		if bad.clean() == nil {
			t.Errorf("accettato: %+v", bad)
		}
	}
}

func TestManages(t *testing.T) {
	for perm, want := range map[string]bool{rbac.ArchWrite: true, rbac.DevsecopsAdmin: true, rbac.DevsecopsVuln: true, rbac.TenantAdmin: true, rbac.ElementRead: false, rbac.DevsecopsWrite: false} {
		if got := manages(engine.Actor{Permissions: []string{perm}}); got != want {
			t.Errorf("%s: %v", perm, got)
		}
	}
}
