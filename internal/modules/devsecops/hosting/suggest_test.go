package hosting

import (
	"testing"

	"regia/internal/modules/devsecops/internal/hostingsql"
)

func at(id, app, url, exposure, platform string) install {
	return install{ID: id, ApplicationID: app, Application: app, Service: id, Environment: "produzione", IsProduction: true, Url: url, Exposure: exposure, PlatformID: platform}
}

func TestProposalsComeFromWhatIsKnown(t *testing.T) {
	platforms := []hostingsql.PlatformsRow{{ID: "ocp", Name: "OpenShift produzione", Kind: "openshift"}, {ID: "aws", Name: "Conto siti", Provider: "aws"}}
	card := at("card", "f", "", "", "")
	card.Hosting = "Istanze EC2 a Milano"
	all := []install{
		at("n1", "a", "https://a.apps.azienda.test", "internal", "ocp"), at("n2", "b", "https://b.apps.azienda.test", "internal", "ocp"),
		at("new", "c", "https://c.apps.azienda.test", "", ""),
		at("ip", "d", "http://10.2.3.4:8080", "", ""),
		at("name", "e", "https://polizze.intranet", "", ""),
		at("pub", "e", "https://www.assicurazione.test", "", ""),
		card,
	}
	adv := newAdvisor(all, platforms)
	want := map[string]hint{
		"new":  {Exposure: "internal", ExposureFrom: FromNetwork, Platform: "ocp", PlatformFrom: FromNetwork, Network: "apps.azienda.test", Sure: true},
		"ip":   {Exposure: "internal", ExposureFrom: FromPrivate, Sure: true},
		"name": {Exposure: "internal", ExposureFrom: FromPrivate, Sure: true},
		"pub":  {Exposure: "internet", ExposureFrom: FromPublic, Network: "assicurazione.test"},
		"card": {Platform: "aws", PlatformFrom: FromCard, Sure: true},
	}
	for _, i := range all {
		if w, ok := want[i.ID]; ok && adv.hint(i) != w {
			t.Errorf("%s: %+v, attesa %+v", i.ID, adv.hint(i), w)
		}
	}
}

func TestDisagreementIsNotAProposal(t *testing.T) {
	all := []install{at("1", "a", "https://a.rete.azienda.test", "internal", ""), at("2", "b", "https://b.rete.azienda.test", "internet", ""),
		at("3", "c", "https://c.rete.azienda.test", "", "")}
	if h := newAdvisor(all, nil).hint(all[2]); h.ExposureFrom == FromNetwork || h.Sure {
		t.Errorf("la rete dice due cose diverse, ma si propone %+v", h)
	}
}

func TestGroupsAreConfirmedOnce(t *testing.T) {
	var all []install
	for _, id := range []string{"1", "2", "3"} {
		all = append(all, at(id, "app"+id, "https://"+id+".intranet.azienda.internal", "", ""))
	}
	test := at("t", "app1", "https://t.intranet.azienda.internal", "", "")
	test.IsProduction = false
	all = append(all, test, at("ok", "app9", "https://x.test", "internal", "p"))
	m := group(all, nil, false)
	if len(m.Groups) != 1 || len(m.Groups[0].Items) != 3 || m.NoExposure != 3 || m.Total != 4 {
		t.Errorf("gruppi %+v (senza esposizione %d su %d): atteso un solo gruppo di tre", m.Groups, m.NoExposure, m.Total)
	}
	if m = group(all, nil, true); len(m.Groups[0].Items) != 4 {
		t.Error("con tutti gli ambienti entra anche il collaudo")
	}
}

func TestWhatDoesNotAddUp(t *testing.T) {
	called := at("c", "a", "", "isolated", "")
	called.Called = true
	for want, i := range map[string]install{
		"private_address": at("1", "a", "http://192.168.1.4", "internet", ""),
		"public_address":  at("2", "a", "https://8.8.8.8", "internal", ""),
		"isolated_called": called,
		"":                at("3", "a", "https://www.azienda.test", "internal", ""), // un nome pubblico può rispondere solo in casa
	} {
		if got := odd(i); got != want {
			t.Errorf("%s %s: %q, atteso %q", i.Url, i.Exposure, got, want)
		}
	}
}
