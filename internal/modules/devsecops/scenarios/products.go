package scenarios

import (
	"time"

	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/scenarios/internal/scenariosql"
)

// Spedizioni online: tre componenti che escono insieme, con develop, integrazione, preproduzione e produzione
// su versioni diverse; una pull request con vulnerabilità nuove; Renovate con una proposta pronta e una ferma;
// una correzione urgente in produzione che il ramo principale non ha.
func (l *loader) spedizioni() {
	const change, title = "TMP-318", "Tariffe di Natale"
	full := []string{"Compilazione", "Prove", "Analisi", "Immagine", "Installata in integrazione"}

	w := l.spedizioniWeb(change, title, full)
	a := l.spedizioniAPI(change, title, full)
	m := l.spedizioniMotore(change, title, full)

	for _, s := range []string{w, a, m} {
		for _, e := range []string{"integrazione", "preproduzione", "produzione"} {
			l.alive(s, e, 3)
		}
	}
}

// spedizioniWeb carica i dati dimostrativi di web-spedizioni e ne restituisce il nome.
func (l *loader) spedizioniWeb(change, title string, full []string) string {
	// web-spedizioni
	w := "web-spedizioni"
	old := join(l.vs(1, "critical", "app", "axios", "1.6.0", "1.6.8"), l.vs(2, "high", "app", "nodemailer", "6.9.0", "6.9.9"), l.vs(2, "high", "image", "libssl3", "3.0.11", "3.0.15"))
	l.before(w, "3.3.0", "produzione", "gitops", 74, 31, join(l.vs(2, "critical", "app", "vite-plugin-mappe", "2.0.1", "2.0.4"), l.vs(5, "high", "app", "leaflet", "1.7.0", "1.8.0")))
	l.release(w, release{version: "3.4.1", days: 32, change: "CHG-2164", title: "Ritiri e resi", approved: 33, checks: passed("test", "quality", "review")})
	l.deploy(w, "produzione", "3.4.1", "gitops", 31, healthy)
	l.history(w, "3.4.1", 31, 3, old)
	l.scan(w, "3.4.1", "", "", 3, old)
	l.deploy(w, "preproduzione", "3.5.0", "gitops", 6, healthy)
	l.scan(w, "3.5.0", "", "", 6, nil)
	l.release(w, release{version: "3.5.0", state: "candidate", days: 0.2, change: change, title: title, provisional: true, planned: l.in(3), checks: passed("test", "quality", "review")})
	l.deploy(w, "integrazione", "3.6.0-12", "gitops", 0.2, healthy)
	l.scan(w, "3.6.0-12", "", "", 0.2, nil)
	l.branches(w,
		branch{ref: "develop", def: true, last: 0.2},
		branch{ref: "linea-3.5", env: "preproduzione", last: 41, ahead: 2, behind: 64},
		branch{ref: "feature/ritiro-serale", title: "Ritiro serale", target: "develop", number: 214, opened: 6, last: 0.05, ahead: 12, behind: 3},
		branch{ref: "renovate/vite-8", title: "Aggiornamento di vite", target: "develop", number: 219, bot: true, opened: 9.2, last: 9.1, ahead: 1, behind: 9},
		branch{ref: "feature/etichette", title: "Etichette in due lingue", target: "develop", number: 203, state: "merged", opened: 30, last: 12},
		branch{ref: "prova-mappe", last: 52, ahead: 4, behind: 120})
	l.pipeline(w, "develop", "", 0.2, full...)
	l.pipeline(w, "linea-3.5", "", 41, "Compilazione", "Prove", "Analisi", "Immagine", "Installata in preproduzione")
	l.pipeline(w, "feature/ritiro-serale", "develop", 0.02, "Compilazione", "Prove", "Analisi", ">Immagine", "-Ambiente temporaneo")
	l.pipeline(w, "renovate/vite-8", "develop", 9.1, "Compilazione", "Prove", "Analisi")
	l.scan(w, "", "develop", "", 0.2, nil)
	l.scan(w, "", "linea-3.5", "", 6, nil)
	l.scan(w, "", "feature/ritiro-serale", "develop", 0.03, join(l.vs(1, "critical", "app", "qs", "6.5.0", "6.5.3"), l.vs(1, "high", "app", "leaflet", "1.8.0", "1.9.4")))
	l.scan(w, "", "renovate/vite-8", "develop", 9, nil)
	l.deploy(w, "ritiro-serale", "3.6.0-pr214", "pipeline", 0.1, func(d *contract.Deployment) {
		d.Temporary, d.Branch, d.ExpiresAt, d.Health = true, "feature/ritiro-serale", l.in(10), "healthy"
	})
	l.updates(w, "renovate", append(small("renovate", "eslint", "typescript"),
		update{ref: "renovate/vite-8", title: "Aggiornamento di vite", typ: "major", pkg: "vite", from: "7.1.0", to: "8.0.1", open: true, number: 219, days: 9.2},
		update{ref: "renovate/react-20", title: "Aggiornamento di react", typ: "major", pkg: "react", from: "19.1.0", to: "20.0.0", days: 15})...)
	l.findings(w, "code", "semgrep", "develop", 0.2)
	l.findings(w, "secret", "gitleaks", "develop", 0.2)
	l.commits(w, 12, 6)
	l.sbom(w, "3.4.1", "react@19.1.0", "axios@1.6.0", "nodemailer@6.9.0", "qs@6.5.3")
	return w
}

// spedizioniAPI carica i dati dimostrativi di api-spedizioni e ne restituisce il nome.
func (l *loader) spedizioniAPI(change, title string, full []string) string {
	// api-spedizioni
	a := "api-spedizioni"
	token := l.vs(1, "high", "app", "libreria-token", "5.2.0", "5.3.0")
	gone := join(l.vs(2, "critical", "app", "body-parser", "1.19.0", "1.20.3"), l.vs(3, "high", "app", "express", "4.17.0", "4.21.0"), l.vs(2, "high", "image", "zlib1g", "1.2.11", "1.2.13"))
	l.before(a, "2.8.2", "produzione", "gitops", 80, 31, join(l.vs(1, "critical", "app", "fastify", "4.10.0", "4.28.1"), l.vs(4, "high", "app", "undici", "5.20.0", "6.21.1")))
	l.release(a, release{version: "2.9.0", days: 32, change: "CHG-2164", title: "Ritiri e resi", approved: 33, checks: passed("test", "quality", "review")})
	l.deploy(a, "produzione", "2.9.0", "gitops", 31, healthy)
	l.history(a, "2.9.0", 31, 2, gone)
	l.scan(a, "2.9.0", "", "", 2, join(gone, token))
	l.deploy(a, "preproduzione", "2.10.0", "gitops", 5, healthy)
	l.scan(a, "2.10.0", "", "", 2, token)
	l.release(a, release{version: "2.10.0", state: "candidate", days: 0.2, change: change, title: title, provisional: true, planned: l.in(3), checks: passed("quality", "review")})
	l.deploy(a, "integrazione", "2.11.0-3", "gitops", 0.3, healthy)
	l.scan(a, "2.11.0-3", "", "", 0.3, token)
	l.branches(a,
		branch{ref: "develop", def: true, last: 0.3},
		branch{ref: "renovate/libreria-token-5", title: "Libreria dei token, 5.2 → 5.3", target: "develop", number: 88, bot: true, opened: 6.3, last: 6.2, ahead: 1, behind: 5})
	l.pipeline(a, "develop", "", 0.3, full...)
	l.pipeline(a, "renovate/libreria-token-5", "develop", 6.1, "Compilazione", "Analisi", "!Prove", "-Immagine")
	l.scan(a, "", "develop", "", 0.3, token)
	l.scan(a, "", "renovate/libreria-token-5", "develop", 6.1, nil)
	l.updates(a, "renovate", append(small("renovate", "pino", "zod"),
		update{ref: "renovate/libreria-token-5", title: "Libreria dei token, 5.2 → 5.3", typ: "minor", pkg: "libreria-token", from: "5.2.0", to: "5.3.0", open: true, number: 88, days: 6.3})...)
	l.findings(a, "code", "semgrep", "develop", 0.3)
	l.findings(a, "secret", "gitleaks", "develop", 0.3)
	l.commits(a, 5, 5)
	return a
}

// spedizioniMotore carica i dati dimostrativi di motore-tariffe e ne restituisce il nome.
func (l *loader) spedizioniMotore(change, title string, full []string) string {
	// motore-tariffe
	m := "motore-tariffe"
	img := l.vs(3, "high", "image", "libc6", "2.36-9", "2.36-13")
	l.release(m, release{version: "1.7.1", days: 60, change: "CHG-2102", title: "Tariffe di autunno", approved: 61, checks: passed("test", "quality", "review")})
	l.deploy(m, "produzione", "1.7.1", "gitops", 59, healthy)
	l.known(m, "1.7.1", 59, 17, join(l.vs(1, "critical", "app", "decimal", "10.2.0", "10.4.3"), l.vs(5, "high", "image", "zlib1g", "1.2.13-1", "1.3.1-1")))
	l.release(m, release{version: "1.7.2", commit: "hotfix/arrotondamento", days: 17, change: "CHG-2189", title: "Arrotondamento delle tariffe", approved: 17.1, checks: passed("test", "quality", "review")})
	l.deploy(m, "produzione", "1.7.2", "gitops", 16.9, healthy)
	l.history(m, "1.7.2", 16.9, 4, img)
	l.scan(m, "1.7.2", "", "", 4, img)
	l.deploy(m, "preproduzione", "1.8.0", "gitops", 4.5, healthy)
	l.deploy(m, "integrazione", "1.8.0", "gitops", 5, healthy)
	l.scan(m, "1.8.0", "", "", 4, nil)
	l.release(m, release{version: "1.8.0", commit: "main", state: "candidate", days: 0.2, change: change, title: title, provisional: true, planned: l.in(3), checks: passed("test", "quality", "review")})
	l.branches(m,
		branch{ref: "main", def: true, last: 5},
		branch{ref: "hotfix/arrotondamento", last: 17, ahead: 1, behind: 22})
	l.pipeline(m, "main", "", 5, full[:4]...)
	l.pipeline(m, "hotfix/arrotondamento", "main", 17, "Compilazione", "Prove", "Analisi", "Immagine", "Installata in produzione")
	l.scan(m, "", "main", "", 4, nil)
	l.scan(m, "", "hotfix/arrotondamento", "main", 4, img)
	l.updates(m, "renovate", small("renovate", "decimal")...)
	l.commits(m, 3, 12)
	return m
}

// Portale partner: due produzioni. La versione è approvata, in una è installata e nell'altra no. Ha anche un
// ambiente temporaneo che nessuno ha spento.
func (l *loader) partner() {
	p := "portale-partner"
	old := join(l.vs(1, "critical", "app", "spring-web", "6.1.2", "6.1.14"), l.vs(2, "high", "app", "jackson-databind", "2.15.0", "2.17.2"))
	stages := []string{"Build", "Test", "Scan"}
	l.release(p, release{version: "5.1.0", days: 26, change: "CHG-2171", title: "Portale partner 5.1", approved: 26, checks: passed("test", "quality", "review")})
	l.deploy(p, "produzione", "5.1.0", "pipeline", 25, healthy)
	l.deploy(p, "produzione-estero", "5.1.0", "pipeline", 25, healthy)
	l.history(p, "5.1.0", 25, 3, old)
	l.scan(p, "5.1.0", "", "", 3, old)
	l.deploy(p, "preproduzione", "5.2.0", "pipeline", 4, healthy)
	l.scan(p, "5.2.0", "", "", 3.5, nil)
	l.release(p, release{version: "5.2.0", days: 3, change: "CHG-2207", title: "Portale partner 5.2", approved: 2.4, checks: passed("test", "quality", "review")})
	l.deploy(p, "produzione", "5.2.0", "pipeline", 2, healthy)
	l.deploy(p, "produzione-estero", "5.2.0", "pipeline", 2, func(d *contract.Deployment) {
		at := l.ago(2.4)
		d.Status, d.ChangeNumber, d.ApprovedBy, d.ApprovedAt = "waiting", "CHG-2207", "Comitato rilasci", &at
	})
	l.deploy(p, "integrazione", "5.3.0-4", "pipeline", 0.4, healthy)
	l.scan(p, "5.3.0-4", "", "", 0.4, nil)
	l.branches(p,
		branch{ref: "main", def: true, last: 0.4},
		branch{ref: "feature/listini", title: "Listini per area", target: "main", number: 412, opened: 8, last: 4.2, ahead: 7, behind: 2},
		branch{ref: "feature/cassa", title: "Cassa veloce", target: "main", number: 398, state: "merged", opened: 45, last: 24})
	l.pipeline(p, "main", "", 0.4, append(stages[:3:3], "Deploy integrazione")...)
	l.pipeline(p, "feature/listini", "main", 4.1, stages...)
	l.scan(p, "", "main", "", 0.4, nil)
	l.scan(p, "", "feature/listini", "main", 4.1, nil)
	l.deploy(p, "prova-cassa", "5.2.0-pr398", "pipeline", 24, func(d *contract.Deployment) { d.Temporary, d.Branch = true, "feature/cassa" })
	l.updates(p, "dependabot", append(small("dependabot", "logback"),
		update{ref: "dependabot/spring-boot-4", title: "Aggiornamento di spring-boot", typ: "major", pkg: "spring-boot", from: "3.5.0", to: "4.0.0", days: 20})...)
	l.findings(p, "config", "trivy", "main", 0.4, contract.CodeFinding{Rule: "DS002", Severity: "medium", File: "Dockerfile", Line: 1, Summary: "Il contenitore gira come amministratore"})
	l.findings(p, "secret", "gitleaks", "main", 0.4)
	l.commits(p, 9, 3)
}

// Magazzino: un fornitore, Jenkins, un ramo che si chiama trunk e una finestra di rilascio. La correzione è
// pronta in collaudo, ma la scadenza delle critiche arriva prima del rilascio.
func (l *loader) magazzino() {
	g := "magazzino-core"
	crit := l.vs(3, "critical", "app", "struts-core", "6.3.0", "6.4.0")
	libs := l.vs(3, "high", "app", "commons-io", "2.8.0", "2.14.0")
	img := l.vs(4, "high", "image", "openssl", "3.0.9", "3.0.15")
	zip := l.vs(2, "high", "app", "lettore-archivi", "1.21", "")
	l.release(g, release{version: "2026.10.1", days: 48, change: "CHG-2139", title: "Magazzino, ottobre", approved: 49, checks: passed("test", "review")})
	l.deploy(g, "produzione", "2026.10.1", "manual", 48, nil)
	l.history(g, "2026.10.1", 48, 5, join(libs, img, zip))
	l.scan(g, "2026.10.1", "", "", 5, join(crit, libs, img, zip))
	l.deploy(g, "collaudo", "2026.11.2", "manual", 11, nil)
	l.scan(g, "2026.11.2", "", "", 5, zip)
	l.release(g, release{version: "2026.11.2", state: "candidate", days: 11, change: "CHG-2231", title: "Magazzino, dicembre", planned: l.in(8), checks: passed("quality")})
	l.branches(g,
		branch{ref: "trunk", def: true, last: 2.1},
		branch{ref: "correzioni-inventario", target: "trunk", last: 3, ahead: 6, behind: 1})
	l.pipeline(g, "trunk", "", 2, "Compila", "Analisi", "!Collaudo automatico", "-Pacchetto")
	l.scan(g, "", "trunk", "", 2, zip)
	l.updates(g, "other", append(small("aggiornamenti", "log4j", "guava", "gson", "netty"),
		update{ref: "aggiornamenti/java-25", title: "Java 25", typ: "major", pkg: "java", from: "21", to: "25", days: 60},
		update{ref: "aggiornamenti/hibernate-7", title: "Aggiornamento di hibernate", typ: "major", pkg: "hibernate", from: "6.4.0", to: "7.1.0", days: 45})...)
	l.lifecycle(g, contract.Stage{Name: "trunk", Kind: "branch", Ref: "trunk"}, contract.Stage{Name: "Collaudo", Kind: "environment", Ref: "collaudo"},
		contract.Stage{Name: "Finestra di rilascio", Kind: "release"}, contract.Stage{Name: "Produzione", Kind: "environment", Ref: "produzione"})
	l.commits(g, 6, 10)
	if l.err == nil {
		ref, err := l.q().ApplicationRefByCode(l.ctx, "MAG")
		l.fail(err)
		for _, v := range zip {
			_, err := l.s.CreateStatement(l.ctx, l.tx, l.actor, devsecops.StatementInput{CVE: v.id, Package: v.pkg, Application: ref, Status: "not_affected",
				Justification: "vulnerable_code_not_in_execute_path", Note: "La funzione colpita non si usa: gli archivi arrivano già aperti.", Until: l.in(75).Format("2006-01-02")})
			l.sent("decisione", err)
		}
	}
}

// App corrieri: il percorso passa dall'approvazione di uno store. C'è una chiave scritta nel codice.
func (l *loader) corrieri() {
	c := "app-corrieri"
	old := l.vs(2, "high", "app", "react-native-maps", "1.10.0", "1.14.0")
	lanes := []string{"lint", "unit", "scan"}
	l.release(c, release{version: "4.2.0", days: 30, checks: passed("test", "quality", "review"), approved: 30})
	l.deploy(c, "store", "4.2.0", "pipeline", 28, nil)
	l.history(c, "4.2.0", 28, 3, old)
	l.scan(c, "4.2.0", "", "", 3, old)
	l.deploy(c, "prova-interna", "4.3.0", "pipeline", 4, healthy)
	l.scan(c, "4.3.0", "", "", 3.5, nil)
	l.release(c, release{version: "4.3.0", commit: "main", days: 4, approved: 3, checks: passed("test", "quality", "review")})
	l.deploy(c, "store", "4.3.0", "pipeline", 3, func(d *contract.Deployment) {
		at := l.ago(3)
		d.Status, d.ApprovedAt, d.Note = "waiting", &at, "Inviata allo store, in revisione"
	})
	l.branches(c,
		branch{ref: "main", def: true, last: 4},
		branch{ref: "firma-cliente", title: "Firma del cliente sullo schermo", target: "main", number: 57, opened: 5, last: 1.1, ahead: 5, behind: 0})
	l.pipeline(c, "main", "", 4, append(lanes[:3:3], "build android", "build ios")...)
	l.pipeline(c, "firma-cliente", "main", 1, lanes...)
	l.scan(c, "", "main", "", 3.5, nil)
	l.scan(c, "", "firma-cliente", "main", 1, nil)
	l.updates(c, "renovate", append(small("renovate", "expo", "dayjs", "sentry"),
		update{ref: "renovate/react-native-1", title: "Aggiornamento di react-native", typ: "major", pkg: "react-native", from: "0.82.0", to: "1.0.0", days: 33})...)
	key := contract.CodeFinding{Rule: "chiave-mappe", Severity: "critical", File: "config/mappe.json", Line: 4, Summary: "Una chiave del servizio di mappe è scritta nel codice"}
	l.findings(c, "secret", "gitleaks", "main", 12.8, key)
	l.findings(c, "secret", "gitleaks", "main", 0.5, key)
	l.lifecycle(c, contract.Stage{Name: "main", Kind: "branch", Ref: "main"}, contract.Stage{Name: "Prova interna", Kind: "environment", Ref: "prova-interna"},
		contract.Stage{Name: "Approvazione dello store", Kind: "approval"}, contract.Stage{Name: "Store", Kind: "environment", Ref: "store"})
}

// Fatturazione: software di terze parti, nessuna pipeline. La versione arriva da un inventario.
func (l *loader) fatturazione() {
	f := "fatturazione"
	l.deploy(f, "produzione", "11.4", "gitops", 120, healthy)
	old := join(l.vs(2, "critical", "image", "tomcat", "9.0.70", "9.0.98"), l.vs(9, "high", "image", "openjdk", "17.0.5", "17.0.13"), l.vs(6, "high", "image", "libxml2", "2.9.10", "2.9.14"))
	l.history(f, "11.4", 26, 5, old)
	l.scan(f, "11.4", "", "", 5, old)
	l.updates(f, "renovate", update{ref: "renovate/fatturazione-11", title: "Fatturazione 11.6", typ: "minor", pkg: "fatturazione", from: "11.4", to: "11.6", days: 9})
	l.alive(f, "produzione", 5)
}

func (l *loader) quiet() {
	for i, q := range quiet {
		s, days := q.service, float64(20+7*i)
		src := "pipeline"
		if q.third {
			src = "gitops"
		} else {
			l.release(s, release{version: q.version, commit: "main", days: days, approved: days + 1, checks: passed("test", "quality", "review")})
			l.branches(s, branch{ref: "main", def: true, last: days})
			l.pipeline(s, "main", "", days, "Compilazione", "Prove", "Analisi", "Pubblicazione")
			l.scan(s, "", "main", "", 1, nil)
		}
		l.deploy(s, "produzione", q.version, src, days-0.5, healthy)
		l.history(s, q.version, days-0.5, 1, nil)
		l.scan(s, q.version, "", "", 1, l.vs(1+i%3, "medium", "app", "libreria-comune", "2.1.0", "2.4.0"))
		l.alive(s, "produzione", 6)
	}
}

// together è il rilascio di un asset: il magazzino è pronto, la flotta è attesa e le altre due restano fuori.
func (l *loader) together() {
	if l.err != nil {
		return
	}
	_, err := l.s.PlanAssetRelease(l.ctx, l.tx, l.actor, devsecops.AssetReleaseInput{Asset: l.asset("Consegnare un pacco"), Environment: "produzione", Change: "CHG-2231", PlannedFor: l.in(8).Format(time.DateOnly),
		Items: []devsecops.AssetReleaseItem{{Application: "MAG", Version: "2026.11.2"}, {Application: "FLOTTA", Version: "6.1.0"}}})
	l.sent("rilascio di un asset", err)
}

func (l *loader) asset(name string) string {
	id, err := l.q().AssetIDByTitle(l.ctx, name)
	l.fail(err)
	return id
}

// certify firma le certificazioni con la data del giorno in cui sarebbero state fatte.
func (l *loader) certify() {
	for _, c := range []struct {
		service, version string
		days             float64
	}{{"web-spedizioni", "3.4.1", 31.5}, {"motore-tariffe", "1.7.2", 16.95}, {"app-corrieri", "4.3.0", 3.2}, {"portale-partner", "5.2.0", 2.3}} {
		if l.err != nil {
			return
		}
		id, err := l.q().ReleaseIDByVersion(l.ctx, scenariosql.ReleaseIDByVersionParams{Service: c.service, Version: c.version})
		l.fail(err)
		if l.err != nil {
			return
		}
		at := l.ago(c.days)
		l.s.Now = func() time.Time { return at }
		_, err = l.s.CertifyRelease(l.ctx, l.tx, l.actor, id)
		l.sent("certificazione", err)
	}
}
