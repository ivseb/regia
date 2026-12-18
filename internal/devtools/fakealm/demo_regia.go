//go:build devtools

package fakealm

import (
	"fmt"
	"time"
)

// DemoRegia carica dati inventati allineati al tenant «demo» di Regia: un progetto per le
// applicazioni del catalogo demo (pagamenti, app mobile), test set con il numero di change dei
// rilasci demo nel campo user-01 e l'applicazione in user-02, esecuzioni e difetti. Così la
// certificazione del rilascio di CHG0041044 e CHG0041051 mostra i test di ALM.
// Lo usa `regia dev fake-alm --regia-demo` (scripts/dev-demo-news.sh).
func DemoRegia(s *Server, now time.Time) {
	const dom = "QUALITA"
	at := func(d time.Duration) string { return s.Time(now.Add(-d)) }
	day := func(d time.Duration) string { return now.Add(-d).In(s.Loc).Format(time.DateOnly) }
	hm := func(d time.Duration) string { return now.Add(-d).In(s.Loc).Format("15:04:05") }
	old := at(30 * 24 * time.Hour)
	type set struct {
		name, change, cycle string
		statuses            []string
		ago                 time.Duration
		defect              string // difetto aperto sul primo test fallito
	}
	projects := []struct {
		project, app string
		tests        []string
		sets         []set
	}{
		{"Pagamenti", "Modulo pagamenti", []string{"Pagamento con carta", "Pagamento con bonifico", "Rimborso parziale", "Riconciliazione notturna", "Ricevuta PDF", "3-D Secure"},
			[]set{
				{"Sistema - pagamenti 2.5.1", "CHG0041044", "Ciclo 1 - Sistema", []string{"Passed", "Passed", "Passed", "Failed", "Passed", "Passed"}, 11 * 24 * time.Hour, "La riconciliazione salta i rimborsi parziali"},
				{"Regressione - pagamenti 2.5.1", "CHG0041044", "Ciclo 2 - Regressione", []string{"Passed", "Passed", "Passed", "Blocked", "No Run"}, 10 * 24 * time.Hour, ""},
				{"Sistema - pagamenti 2.6.0", "CHG0041063", "Ciclo 1 - Sistema", []string{"Passed", "No Run", "No Run"}, 20 * time.Hour, ""},
			}},
		{"App_mobile", "App mobile clienti", []string{"Accesso con SPID", "Elenco dei contratti", "Notifiche push", "Fatture"},
			[]set{
				{"Sistema - app 0.19.0", "CHG0041051", "Ciclo 1 - Sistema", []string{"Passed", "Passed", "Passed", "Passed"}, 5 * 24 * time.Hour, ""},
			}},
	}
	for _, p := range projects {
		s.AddProject(dom, p.project)
		rel := s.Put(dom, p.project, "releases", map[string]string{"name": "R2026.11", "parent-id": "1", "start-date": day(40 * 24 * time.Hour), "last-modified": old})
		cycles := map[string]string{}
		for _, c := range []string{"Ciclo 1 - Sistema", "Ciclo 2 - Regressione"} {
			cycles[c] = s.Put(dom, p.project, "release-cycles", map[string]string{"name": c, "parent-id": rel, "last-modified": old})
		}
		folder := s.Put(dom, p.project, "test-set-folders", map[string]string{"name": p.app, "parent-id": "0", "last-modified": old})
		tests := []string{}
		for i, n := range p.tests {
			tests = append(tests, s.Put(dom, p.project, "tests", map[string]string{"name": fmt.Sprintf("%s %02d", n, i+1), "last-modified": old}))
		}
		for _, st := range p.sets {
			id := s.Put(dom, p.project, "test-sets", map[string]string{"name": st.name, "parent-id": folder, "status": "Open", "user-01": st.change,
				"user-02": p.app, "last-modified": at(st.ago - time.Hour)})
			defected := false
			for i, status := range st.statuses {
				ago := st.ago - time.Duration(i)*time.Hour
				e := map[string]string{"cycle-id": id, "test-id": tests[i], "status": status, "assign-rcyc": cycles[st.cycle], "last-modified": at(ago)}
				if status != "No Run" {
					e["exec-date"], e["exec-time"] = day(ago), hm(ago)
				}
				inst := s.Put(dom, p.project, "test-instances", e)
				if status == "No Run" {
					continue
				}
				r := s.Put(dom, p.project, "runs", map[string]string{"name": "Run_" + day(ago), "cycle-id": id, "testcycl-id": inst, "test-id": tests[i],
					"status": status, "execution-date": day(ago), "execution-time": hm(ago), "duration": "300", "owner": "tester.finto", "last-modified": at(ago)})
				if status == "Failed" && st.defect != "" && !defected {
					defected = true
					d := s.Put(dom, p.project, "defects", map[string]string{"name": st.defect, "status": "Open", "severity": "3-High",
						"detected-in-rel": rel, "detected-in-rcyc": cycles[st.cycle], "last-modified": at(ago)})
					s.Put(dom, p.project, "defect-links", map[string]string{"first-endpoint-id": d, "second-endpoint-id": r, "second-endpoint-type": "run", "last-modified": at(ago)})
				}
			}
		}
	}
}
