//go:build devtools

package fakealm

import (
	"fmt"
	"strconv"
	"time"
)

// Demo carica dati inventati nel dominio QUALITA: il progetto Ordini_online (due test set del
// change CHG0045120, uno del CHG0045121) e il progetto Pagamenti (un test set del CHG0045120).
// Il numero di change sta nel campo user-01 del test set; le cartelle di primo livello del Test
// Lab e il campo user-02 portano il nome dell'applicazione.
func Demo(s *Server, now time.Time) {
	const dom = "QUALITA"
	at := func(d time.Duration) string { return s.Time(now.Add(-d)) }
	day := func(d time.Duration) string { return now.Add(-d).In(s.Loc).Format(time.DateOnly) }
	hm := func(d time.Duration) string { return now.Add(-d).In(s.Loc).Format("15:04:05") }
	old := at(20 * 24 * time.Hour)
	for _, p := range []string{"Ordini_online", "Pagamenti"} {
		s.AddProject(dom, p)
		rel := s.Put(dom, p, "releases", map[string]string{"name": "R2026.12", "parent-id": "1", "start-date": day(30 * 24 * time.Hour), "last-modified": old})
		c1 := s.Put(dom, p, "release-cycles", map[string]string{"name": "Ciclo 1 - Sistema", "parent-id": rel, "last-modified": old})
		c2 := s.Put(dom, p, "release-cycles", map[string]string{"name": "Ciclo 2 - Regressione", "parent-id": rel, "last-modified": old})
		app := map[string]string{"Ordini_online": "Ordini online", "Pagamenti": "Pagamenti"}[p]
		folder := s.Put(dom, p, "test-set-folders", map[string]string{"name": app, "parent-id": "0", "last-modified": old})
		sub := s.Put(dom, p, "test-set-folders", map[string]string{"name": "Rilascio dicembre", "parent-id": folder, "last-modified": old})
		tests := []string{}
		for i, n := range []string{"Login", "Carrello", "Pagamento con carta", "Reso", "Fattura PDF"} {
			tests = append(tests, s.Put(dom, p, "tests", map[string]string{"name": fmt.Sprintf("%s %02d", n, i+1), "last-modified": old}))
		}
		set := func(name, change string) string {
			return s.Put(dom, p, "test-sets", map[string]string{"name": name, "parent-id": sub, "status": "Open", "user-01": change,
				"user-02": app, "last-modified": at(3 * 24 * time.Hour)})
		}
		inst := func(setID, testID, cycle, status string, ago time.Duration) string {
			e := map[string]string{"cycle-id": setID, "test-id": testID, "status": status, "assign-rcyc": cycle, "last-modified": at(ago)}
			if status != "No Run" {
				e["exec-date"], e["exec-time"] = day(ago), hm(ago)
			}
			return s.Put(dom, p, "test-instances", e)
		}
		run := func(setID, instID, testID, status string, ago time.Duration) string {
			return s.Put(dom, p, "runs", map[string]string{"name": "Run_" + day(ago), "cycle-id": setID, "testcycl-id": instID, "test-id": testID,
				"status": status, "execution-date": day(ago), "execution-time": hm(ago), "duration": "240", "owner": "tester.finto", "last-modified": at(ago)})
		}
		if p == "Ordini_online" {
			sys := set("Sistema - ordini", "CHG0045120")
			for i, st := range []string{"Passed", "Passed", "Passed", "Failed", "Passed"} {
				id := inst(sys, tests[i], c1, st, time.Duration(48-i)*time.Hour)
				if st == "Failed" {
					run(sys, id, tests[i], "Failed", 50*time.Hour)
					r := run(sys, id, tests[i], "Failed", time.Duration(48-i)*time.Hour)
					d := s.Put(dom, p, "defects", map[string]string{"name": "Il reso non calcola lo sconto", "status": "Open", "severity": "3-High",
						"detected-in-rel": rel, "detected-in-rcyc": c1, "last-modified": at(40 * time.Hour)})
					s.Put(dom, p, "defect-links", map[string]string{"first-endpoint-id": d, "second-endpoint-id": r, "second-endpoint-type": "run", "last-modified": at(40 * time.Hour)})
					continue
				}
				run(sys, id, tests[i], st, time.Duration(48-i)*time.Hour)
			}
			reg := set("Regressione - ordini", "CHG0045120")
			for i, st := range []string{"Passed", "Passed", "Blocked", "No Run"} {
				id := inst(reg, tests[i], c2, st, time.Duration(24-i)*time.Hour)
				if st != "No Run" {
					run(reg, id, tests[i], st, time.Duration(24-i)*time.Hour)
				}
			}
			d := s.Put(dom, p, "defects", map[string]string{"name": "Etichetta del carrello tagliata", "status": "Closed", "severity": "1-Low",
				"detected-in-rcyc": c2, "last-modified": at(20 * time.Hour)})
			s.Put(dom, p, "defect-links", map[string]string{"first-endpoint-id": d, "second-endpoint-id": reg, "second-endpoint-type": "test-set", "last-modified": at(20 * time.Hour)})
			next := set("Sistema - ordini gennaio", "CHG0045121")
			for i := range 3 {
				inst(next, tests[i], c2, "No Run", 5*time.Hour)
			}
		} else {
			pay := set("Sistema - pagamenti", "CHG0045120")
			for i, st := range []string{"Passed", "Passed", "Passed"} {
				id := inst(pay, tests[i], c1, st, time.Duration(30-i)*time.Hour)
				run(pay, id, tests[i], st, time.Duration(30-i)*time.Hour)
			}
		}
	}
}

// DemoPlan aggiunge ai progetti di Demo il Test Plan (cartelle, passi di progetto in HTML, un
// allegato) e i passi delle esecuzioni, per provare la migrazione dello storico verso la
// gestione dei test di Regia. Va chiamata dopo Demo: non cambia gli id né le date delle entità
// che il connettore in lettura usa già.
func DemoPlan(s *Server, now time.Time) {
	const dom = "QUALITA"
	old := s.Time(now.Add(-60 * 24 * time.Hour))
	for _, p := range []string{"Ordini_online", "Pagamenti"} {
		subject := s.Put(dom, p, "test-folders", map[string]string{"name": "Subject", "parent-id": "0", "last-modified": old})
		area := s.Put(dom, p, "test-folders", map[string]string{"name": "Funzionali", "parent-id": subject, "last-modified": old})
		sub := s.Put(dom, p, "test-folders", map[string]string{"name": "Acquisto", "parent-id": area, "last-modified": old})
		auto := s.Put(dom, p, "test-folders", map[string]string{"name": "Automatici", "parent-id": subject, "last-modified": old})
		tests := s.List(dom, p, "tests")
		for i, t := range tests {
			e := map[string]string{}
			for k, v := range t {
				e[k] = v
			}
			e["parent-id"], e["subtype-id"], e["status"], e["owner"] = sub, "MANUAL", "Ready", "progettista.finto"
			e["description"] = "<html><body><p>Verifica di <b>" + t["name"] + "</b> per il cliente registrato.</p></body></html>"
			if i == len(tests)-1 {
				e["parent-id"], e["subtype-id"], e["status"] = auto, "QUICKTEST_TEST", "Design"
			}
			s.Put(dom, p, "tests", e) // last-modified resta quello di prima
			if i == len(tests)-1 {
				continue
			}
			for n, st := range [][2]string{{"Apri la pagina di <i>" + t["name"] + "</i>", "La pagina si apre"}, {"Completa l'operazione<br>con i dati di prova", "<p>Conferma a video</p>"}} {
				s.Put(dom, p, "design-steps", map[string]string{"parent-id": t["id"], "step-order": strconv.Itoa(n + 1), "name": "Step " + strconv.Itoa(n+1),
					"description": "<html><body>" + st[0] + "</body></html>", "expected": "<html><body>" + st[1] + "</body></html>", "last-modified": old})
			}
		}
		if len(tests) > 0 {
			s.Put(dom, p, "attachments", map[string]string{"name": "schermata-login.png", "parent-id": tests[0]["id"], "parent-type": "test",
				"file-size": "48213", "last-modified": old})
		}
		for _, r := range s.List(dom, p, "runs") {
			for n := 1; n <= 2; n++ {
				st, actual := "Passed", ""
				if n == 2 && r["status"] == "Failed" {
					st, actual = "Failed", "<html><body>Errore 500 alla conferma</body></html>"
				}
				s.Put(dom, p, "run-steps", map[string]string{"parent-id": r["id"], "step-order": strconv.Itoa(n), "name": "Step " + strconv.Itoa(n),
					"description": "<html><body>Passo " + strconv.Itoa(n) + "</body></html>", "expected": "<html><body>Atteso</body></html>",
					"actual": actual, "status": st, "execution-date": r["execution-date"], "execution-time": r["execution-time"], "last-modified": r["last-modified"]})
			}
		}
	}
}
