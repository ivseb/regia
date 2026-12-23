package main

import (
	"strings"
	"testing"
)

const har = `{"log":{"entries":[
 {"_resourceType":"document","request":{"url":"https://shop.example.com/cart?email=ada@example.com"},"response":{"content":{"mimeType":"text/html"}}},
 {"_resourceType":"script","request":{"url":"https://tags.vendor-one.com/t.js?id=1"},"response":{"content":{"mimeType":"text/javascript"}}},
 {"_resourceType":"fetch","request":{"url":"https://tags.vendor-one.com/collect?user=ada"},"response":{"content":{"mimeType":"image/gif"}}},
 {"_resourceType":"fetch","request":{"url":"https://api.vendor-two.com/v1/geo?q=home"},"response":{"content":{"mimeType":"application/json"}}},
 {"request":{"url":"data:image/png;base64,AAA"},"response":{"content":{"mimeType":"image/png"}}}]}}`

// Dalla registrazione di una prova partono solo i nomi dei server che non sono nostri, mai percorsi e parametri.
func TestExternalFromBrowserRecording(t *testing.T) {
	p := nuova(t, nil, nil)
	if c := p.a.run([]string{"external", "--har", scrivi(t, "run.har", har), "--own", "example.com", "--environment", "staging", "--complete"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/external-services")
	if c.Corpo["environment"] != "staging" || c.Corpo["complete"] != true || strings.Contains(string(c.Grezzo), "ada") {
		t.Errorf("corpo: %s", c.Grezzo)
	}
	items, _ := c.Corpo["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("items: %s", c.Grezzo)
	}
	for i, want := range []map[string]any{{"address": "api.vendor-two.com", "way": "call"}, {"address": "tags.vendor-one.com", "way": "page"}} {
		if got := items[i].(map[string]any); got["address"] != want["address"] || got["way"] != want["way"] {
			t.Errorf("%d: %v, atteso %v", i, got, want)
		}
	}
}

func TestExternalFromList(t *testing.T) {
	p := nuova(t, nil, nil)
	list := scrivi(t, "hosts.txt", "# accesso\nhttps://login.vendor.com/authorize\n\npay.vendor.com # pagamenti\n")
	if c := p.a.run([]string{"external", "--file", list, "--address", "login.vendor.com"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	if items, _ := c.Corpo["items"].([]any); len(items) != 2 || c.Corpo["complete"] != nil {
		t.Errorf("corpo: %s", c.Grezzo)
	}
	for _, args := range [][]string{{"external"}, {"external", "--address", "vendor"}, {"external", "--har", list}} {
		p := nuova(t, nil, nil)
		if c := p.a.run(args); c != 2 || len(p.chiam) != 0 {
			t.Errorf("%v: uscita %d, chiamate %d", args, c, len(p.chiam))
		}
	}
	// Tutto nostro: senza --complete non c'è niente da dire.
	p = nuova(t, nil, nil)
	if c := p.a.run([]string{"external", "--address", "shop.example.com", "--own", "example.com"}); c != 0 || len(p.chiam) != 0 {
		t.Errorf("uscita %d, chiamate %d", c, len(p.chiam))
	}
}
