package github

import "testing"

// Con il token gli identificativi della App non servono: la configurazione che si salva non li conserva,
// anche quando arrivano ancora compilati da una integrazione che prima usava la App.
func TestCleanDropsAppIdentifiersInTokenMode(t *testing.T) {
	in := &Input{Name: "GitHub", AuthMode: "token", AppID: "123", InstallationID: "456", Token: "token-di-prova",
		BaseURL: "https://github.com", Owners: []string{"acme"}}
	c, sec, err := New(Options{}).clean(in, secrets{PrivateKey: "chiave-precedente"})
	if err != nil {
		t.Fatalf("clean: %v", err)
	}
	if c.AppID != "" || c.InstallationID != "" {
		t.Errorf("AppID = %q, InstallationID = %q: in modalità token devono restare vuoti", c.AppID, c.InstallationID)
	}
	if sec.Token != "token-di-prova" || sec.PrivateKey != "" {
		t.Errorf("segreti = %+v: resta il token, la chiave della App si toglie", sec)
	}
}
