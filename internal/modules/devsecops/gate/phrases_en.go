package gate

import (
	"regia/internal/platform/i18n"
)

// L'inglese delle frasi che il DevSecOps compone in italiano: motivi ed esito del gate, lista guidata della
// pipeline, metriche di consegna (i18n.Phrase). Chi cambia una frase in gate_*.go, adherence.go o dora.go
// cambia anche la riga qui: TestFrasiInglesi la trova.
func init() {
	var pairs [][2]string
	pairs = append(pairs, phrasesGateBase()...)
	pairs = append(pairs, phrasesGateRequirements()...)
	pairs = append(pairs, phrasesGateCodeFindings()...)
	pairs = append(pairs, phrasesGateChange()...)
	pairs = append(pairs, phrasesGateChecks()...)
	pairs = append(pairs, phrasesPipelineMetrics()...)
	i18n.RegisterPhrases(pairs)
}

// Frasi generali del gate: errori di input, nomi delle regole ed esito.
func phrasesGateBase() [][2]string {
	return [][2]string{
		{"Indica il servizio e il commit da verificare.", "Provide the service and commit to verify."},
		{"La data dei controlli è futura o supera il limite consentito.", "The checks are dated in the future or older than the allowed limit."},
		// Nomi delle regole
		{"Requisiti di progetto", "Project requirements"},
		{"Vulnerabilità", "Vulnerabilities"},
		{"Change autorizzato", "Authorized change"},
		{"Finestra di rilascio", "Release window"},
		{"Controlli della pipeline", "Pipeline checks"},
		{"Test del change", "Tests of the change"},
		{"Qualità del codice", "Code quality"},
		{"Rilievi del codice", "Code findings"},
		{"Condizione", "Condition"},
		{"Regole dell'ambiente", "Environment rules"},

		// Esito
		{"Nessuna regola configurata per l'ambiente {env}: il gate lascia passare.", "No rule set for the {env} environment: the gate lets it through."},
		{"Il gate è spento per l'ambiente {env}.", "The gate is off for the {env} environment."},
		{"Superato con un override approvato ({x}).", "Passed with an approved override ({x})."},
		{"Tutte le regole dell'ambiente {env} sono soddisfatte.", "Every rule of the {env} environment is met."},
		{"1 regola non soddisfatta: il gate è in modalità avviso e non blocca.", "1 rule not met: the gate is in warning mode and does not block."},
		{"{n} regole non soddisfatte: il gate è in modalità avviso e non blocca.", "{n} rules not met: the gate is in warning mode and does not block."},
		{"1 regola con un avviso: il rilascio può procedere.", "1 rule with a warning: the release can go ahead."},
		{"{n} regole con un avviso: il rilascio può procedere.", "{n} rules with a warning: the release can go ahead."},
		{"Il rilascio è bloccato: {x}.", "The release is blocked: {x}."},
		{"Il rilascio è bloccato: {x}, {y}.", "The release is blocked: {x}, {y}."},
		{"1 regola lo blocca", "1 rule blocks it"},
		{"{n} regole lo bloccano", "{n} rules block it"},
		{"1 avvisa soltanto", "1 only warns"},
		{"{n} avvisano soltanto", "{n} only warn"},
		{"0 regole non soddisfatte", "no rule left unmet"},
		{"1 regola non soddisfatta", "1 rule not met"},
		{"{n} regole non soddisfatte", "{n} rules not met"},
	}
}

// Frasi delle regole sui requisiti di progetto e sulle vulnerabilità.
func phrasesGateRequirements() [][2]string {
	return [][2]string{
		// Requisiti
		{"Il modulo dei requisiti non è attivo.", "The requirements module is not active."},
		{"L'applicazione non ha impatti in {key}: nessun requisito da verificare.", "The application has no impacts in {key}: no requirement to check."},
		{"Tutti i requisiti applicabili sono verificati o coperti da una deroga valida.", "Every applicable requirement is verified or covered by a valid exception."},
		{"Nessun impatto in corso per l'applicazione: nessun requisito da verificare.", "No impact in progress for the application: no requirement to check."},
		{"{x}: 1 requisito senza applicazione, cioè non collegato a nessun impatto: il gate non lo può verificare.", "{x}: 1 requirement without applicability, i.e. not linked to any impact: the gate cannot check it."},
		{"{x}: {n} requisiti senza applicazione, cioè non collegati a nessun impatto: il gate non li può verificare.", "{x}: {n} requirements without applicability, i.e. not linked to any impact: the gate cannot check them."},
		{"… e un altro impatto con requisiti da completare.", "… and one more impact with requirements to complete."},
		{"… e altri {n} impatti con requisiti da completare.", "… and {n} more impacts with requirements to complete."},
		{"{x}: mancano {n} requisiti ({list}).", "{x}: {n} requirements are missing ({list})."},
		{"{x}: mancano {n} requisiti {st}.", "{x}: {n} requirements are missing, {st}."},
		{"{x}: manca un requisito {st}.", "{x}: one requirement is missing, {st}."},
		{"da accettare", "to accept"}, {"da realizzare", "to build"}, {"da verificare", "to verify"},
		{"{x}: ci sono requisiti da completare.", "{x}: there are requirements to complete."},
		{"{n} da accettare", "{n} to accept"}, {"{n} da realizzare", "{n} to build"}, {"{n} da verificare", "{n} to verify"},
		{"{req}, impatto «{imp}» · {key}: {x}", "{req}, impact “{imp}” · {key}: {x}"},
		{"requisiti non verificati né in deroga: {x} e altri {n}", "requirements neither verified nor under exception: {x} and {n} more"},
		{"requisiti non verificati né in deroga: {x}", "requirements neither verified nor under exception: {x}"},
		{"{x} (da accettare)", "{x} (to accept)"},
		{"{x} (da realizzare)", "{x} (to build)"},
		{"{x} (da verificare)", "{x} (to verify)"},
		{"{x} (verificato)", "{x} (verified)"},
		{"{x} (in deroga)", "{x} (under exception)"},

		// Vulnerabilità
		{"Nessun servizio dell'applicazione è sulla pipeline: non c'è una scansione delle vulnerabilità.", "No service of the application is on the pipeline: there is no vulnerability scan."},
		{"Nessun servizio sulla pipeline: nessuna vulnerabilità nota.", "No service on the pipeline: no known vulnerability."},
		{"Nessun report delle vulnerabilità per {x}.", "No vulnerability report for {x}."},
		{"Nessuna scansione da valutare.", "No scan to evaluate."},
		{"{n} servizi senza CVE oltre la soglia.", "{n} services with no CVE over the threshold."},
		{"{x}: la correzione {list}.", "{x}: the fix {list}."},
		{"{x} (rossa", "{x} (red"}, {"{x} (gialla", "{x} (yellow"}, // «FX-3 (rossa, respinta)» è un elenco: si traduce a pezzi
		{"respinta)", "rejected)"}, {"aspetta la firma)", "waiting for sign-off)"},
		{"{x}: nessuna CVE critica o alta con correzione disponibile oltre la soglia.", "{x}: no critical or high CVE with a fix available over the threshold."},
		{"{x}: nessuna CVE critica con correzione disponibile oltre la soglia.", "{x}: no critical CVE with a fix available over the threshold."},
		{"{x}: nessuna CVE critica o alta oltre la soglia.", "{x}: no critical or high CVE over the threshold."},
		{"{x}: nessuna CVE critica oltre la soglia.", "{x}: no critical CVE over the threshold."},
		{"{x}: nessuna CVE critica, alta o media con correzione disponibile oltre la soglia.", "{x}: no critical, high or medium CVE with a fix available over the threshold."},
		{"{x}: nessuna CVE critica, alta o media oltre la soglia.", "{x}: no critical, high or medium CVE over the threshold."},
		{"{x}: {n} CVE {sev} (se ne tollerano {n2}).", "{x}: {n} {sev} ({n2} tolerated)."},
		{"{x}: {n} CVE {sev}.", "{x}: {n} {sev}."},
		{"critica, alta o media con correzione disponibile", "critical, high or medium CVE with a fix available"},
		{"critiche, alte o medie con correzione disponibile", "critical, high or medium CVEs with a fix available"},
		{"critica, alta o media", "critical, high or medium CVE"},
		{"critiche, alte o medie", "critical, high or medium CVEs"},
		{"critica o alta con correzione disponibile", "critical or high CVE with a fix available"},
		{"critiche o alte con correzione disponibile", "critical or high CVEs with a fix available"},
		{"critica con correzione disponibile", "critical CVE with a fix available"},
		{"critiche con correzione disponibile", "critical CVEs with a fix available"},
		{"critica o alta", "critical or high CVE"},
		{"critiche o alte", "critical or high CVEs"},
		{"critica", "critical CVE"},
		{"critiche", "critical CVEs"},
	}
}

// Frasi delle regole sul change, sul CAB e sulla finestra di rilascio.
func phrasesGateChange() [][2]string {
	return [][2]string{
		// Change
		{"Il change {x} è approvato in ServiceNow.", "Change {x} is approved in ServiceNow."},
		{"Il change {x} è stato rifiutato in ServiceNow.", "Change {x} was rejected in ServiceNow."},
		{"Il change {x} è annullato in ServiceNow.", "Change {x} is canceled in ServiceNow."},
		{"Il change {x} non ha ancora un'approvazione in ServiceNow.", "Change {x} has no approval in ServiceNow yet."},
		{"Il change {x} non è approvato in ServiceNow (approvazione: «{st}»).", "Change {x} is not approved in ServiceNow (approval: “{st}”)."},
		{"Il change {x} non è tra quelli letti da ServiceNow: controlla il numero o la sincronizzazione del connettore.", "Change {x} is not among those read from ServiceNow: check the number or the connector sync."},
		{"Nessun numero di change: serve per controllare l'approvazione in ServiceNow.", "No change number: it is needed to check the approval in ServiceNow."},
		{"Perimetro del change modificato. Serve una nuova autorizzazione.", "The change scope has changed. A new authorization is required."},
		{"Per verificare le prove indica un singolo servizio e la versione da installare.", "Provide a single service and the version to deploy to verify the evidence."},
		{"Manca l’impronta SHA-256 dell’artefatto da installare.", "Missing SHA-256 digest of the artifact to deploy."},
		{"Applicazione, servizio, versione, impronta o ambiente fuori dal perimetro autorizzato del change.", "The application, service, version, digest or environment is outside the authorized change scope."},
		{"Applicazione, servizio, versione o ambiente fuori dal perimetro autorizzato del change.", "The application, service, version or environment is outside the authorized change scope."},
		{"Il change {x} è autorizzato d’ufficio dall’amministratore (revisione {rev}, il {date}).", "Change {x} was authorized by an administrator (revision {rev}, on {date})."},
		{"Nessuna richiesta di change collegata: la regola non si applica.", "No change request linked: the rule does not apply."},
		{"Il change {x} è autorizzato ({via}: {ref}, il {date}).", "Change {x} is authorized ({via}: {ref}, on {date})."},
		{"Il change {x} è autorizzato ({via}, approvato da {who}, il {date}).", "Change {x} is authorized ({via}, approved by {who}, on {date})."},
		{"Il change {x} è autorizzato ({via}, il {date}).", "Change {x} is authorized ({via}, on {date})."},
		{"modello standard", "standard model"},
		{"responsabile dell'applicazione", "application owner"},
		{"CAB ristretto", "emergency CAB"},
		{"sistema esterno", "external system"},
		{"Nessun change indicato: indica il numero di change o la richiesta del rilascio.", "No change given: give the change number or the request of the release."},
		{"Il change {x} non è ancora autorizzato.", "Change {x} is not authorized yet."},
		{"In alternativa serve una richiesta collegata in fase {list}.", "Alternatively it needs a linked request in stage {list}."},
		{"Il change {x} non è noto a Regia e non è collegato a nessuna richiesta.", "Change {x} is not known to Regia and is not linked to any request."},
		{"Nessun change indicato: la richiesta da sola non basta, serve un change autorizzato.", "No change given: the request alone is not enough, an authorized change is needed."},
		{"In alternativa il change collegato deve essere autorizzato.", "Alternatively the linked change must be authorized."},
		{"Il change collegato non è ancora autorizzato.", "The linked change is not authorized yet."},
		{"In alternativa il change {x} deve essere autorizzato.", "Alternatively change {x} must be authorized."},
		{"La richiesta {key} è in fase «{st}»: serve una tra {list}.", "Request {key} is in stage “{st}”: it needs one of {list}."},
		{"La richiesta {key} è in fase «{st}».", "Request {key} is in stage “{st}”."},

		// Condizioni del CAB
		{"Condizione del CAB aperta: {t} (responsabile {o}, entro {d}).", "Open CAB condition: {t} (owner {o}, by {d})."},
		{"Condizione del CAB aperta: {t} (responsabile {o}).", "Open CAB condition: {t} (owner {o})."},
		{"Condizione del CAB aperta: {t} (entro {d}).", "Open CAB condition: {t} (by {d})."},
		{"Condizione del CAB aperta: {t}.", "Open CAB condition: {t}."},

		// Finestra
		{"Oggi c'è un blocco dei rilasci: {x} (dal {a} al {b}).", "Releases are blocked today: {x} (from {a} to {b})."},
		{"blocco dei rilasci", "release freeze"},
		{"Fuori dalla finestra di rilascio ({x}): oggi è {day}.", "Outside the release window ({x}): today is {day}."},
		{"Fuori dalla finestra di rilascio ({x}): sono le {a}.", "Outside the release window ({x}): it is {a}."},
		{"Dentro la finestra di rilascio ({x}).", "Inside the release window ({x})."},
		{"Il change {x} è un'emergenza autorizzata: la finestra di rilascio non si applica.", "Change {x} is an authorized emergency: the release window does not apply."},
		{"Il blocco dei rilasci ({x}) non vale per l'emergenza.", "The release freeze ({x}) does not apply to the emergency."},
		{"Dentro la finestra autorizzata del change {x} ({win}).", "Inside the authorized window of change {x} ({win})."},
		{"Fuori dalla finestra autorizzata del change {x} ({win}): sono le {a}.", "Outside the authorized window of change {x} ({win}): it is {a}."},
		{"Dentro la finestra del modello standard {m} ({x}).", "Inside the window of standard model {m} ({x})."},
		{"Fuori dalla finestra del modello standard {m} ({x}): oggi è {day}.", "Outside the window of standard model {m} ({x}): today is {day}."},
		{"Fuori dalla finestra del modello standard {m} ({x}): sono le {a}.", "Outside the window of standard model {m} ({x}): it is {a}."},
		{"dal {a} al {b}", "from {a} to {b}"},
		{"tutti i giorni {x}", "every day {x}"},
		{"lun–{x}", "Mon–{x}"}, {"mar–{x}", "Tue–{x}"}, {"mer–{x}", "Wed–{x}"}, {"gio–{x}", "Thu–{x}"}, {"ven–{x}", "Fri–{x}"},
		{"lun {x}", "Mon {x}"}, {"mar {x}", "Tue {x}"}, {"mer {x}", "Wed {x}"}, {"gio {x}", "Thu {x}"}, {"ven {x}", "Fri {x}"}, {"sab {x}", "Sat {x}"}, {"dom {x}", "Sun {x}"},
		{"lun", "Mon"}, {"mar", "Tue"}, {"mer", "Wed"}, {"gio", "Thu"}, {"ven", "Fri"}, {"sab", "Sat"}, {"dom", "Sun"},
	}
}

// Frasi delle regole su condizioni, controlli, test del change e qualità del codice.
func phrasesGateChecks() [][2]string {
	return [][2]string{
		// Condizione
		{"La condizione riguarda la richiesta, ma nessuna richiesta è collegata al rilascio.", "The condition is about the request, but no request is linked to the release."},
		{"La condizione è vera per {x}.", "The condition is true for {x}."},
		{"La condizione «{c}» non è vera per {x}.", "The condition “{c}” is not true for {x}."},
		{"{label}: non soddisfatta per {x} (serve che {c}).", "{label}: not met for {x} (it needs: {c})."},
		{"l'applicazione {x}", "application {x}"},
		{"la richiesta {x}", "request {x}"},

		// Controlli
		{"Nessun servizio dell'applicazione è sulla pipeline: nessun esito dei controlli.", "No service of the application is on the pipeline: no check results."},
		{"Nessun esito dei controlli per {x}.", "No check results for {x}."},
		{"{x}: controlli non superati o non eseguiti: {list}.", "{x}: checks failed or not run: {list}."},
		{"{x}: superati {list}.", "{x}: passed {list}."},

		// Test del change
		{"Nessun numero di change: servono i test del change.", "No change number: the tests of the change are needed."},
		{"Nessun numero di change: la regola non si applica.", "No change number: the rule does not apply."},
		{"Nessun test per il change {x}: controlla il numero di change nei test set di ALM o nei cicli di test, e lo strumento dei test scelto.", "No tests for change {x}: check the change number in the ALM test sets or in the test cycles, and the chosen test tool."},
		{"Nessun test per il change {x}: la regola non si applica.", "No tests for change {x}: the rule does not apply."},
		{"Change {x}: {tot}. Non va: {list}.", "Change {x}: {tot}. Not good: {list}."},
		{"Change {x}: {tot}.", "Change {x}: {tot}."},
		{"{n} test in {n2} test set", "{n} tests in {n2} test sets"},
		{"eseguiti {n} ({n2}%)", "run {n} ({n2}%)"},
		{"superati {n}", "passed {n}"},
		{"falliti {n}", "failed {n}"},
		{"bloccati {n}", "blocked {n}"},
		{"non eseguiti {n}", "not run {n}"},
		{"difetti aperti critici {n}", "open critical defects {n}"},
		{"difetti aperti critici o alti {n}", "open critical or high defects {n}"},
		{"difetti aperti di gravità media o superiore {n}", "open defects of medium severity or above {n}"},
		{"difetti aperti di qualunque gravità {n}", "open defects of any severity {n}"},
		{"{n} falliti (tollerati {n2})", "{n} failed ({n2} tolerated)"},
		{"{n} bloccati (tollerati {n2})", "{n} blocked ({n2} tolerated)"},
		{"eseguiti il {n}% (minimo {n2}%)", "{n}% run (minimum {n2}%)"},
		{"{n} difetti aperti critici (tollerati {n2})", "{n} open critical defects ({n2} tolerated)"},
		{"{n} difetti aperti critici o alti (tollerati {n2})", "{n} open critical or high defects ({n2} tolerated)"},
		{"{n} difetti aperti di gravità media o superiore (tollerati {n2})", "{n} open defects of medium severity or above ({n2} tolerated)"},
		{"{n} difetti aperti di qualunque gravità (tollerati {n2})", "{n} open defects of any severity ({n2} tolerated)"},

		// Sonar
		{"Nessun progetto Sonar letto per l'applicazione: associa i progetti in Configurazione → Integrazioni → Sonar.", "No Sonar project read for the application: link the projects in Configuration → Integrations → Sonar."},
		{"Nessun progetto Sonar associato all'applicazione: la regola non si applica.", "No Sonar project linked to the application: the rule does not apply."},
		{"Sonar, {n} progetti su {n2} a posto. Non va: {list}.", "Sonar, {n} projects out of {n2} in order. Not good: {list}."},
		{"Quality gate Sonar superato per tutti i {n} progetti dell'applicazione.", "Sonar quality gate passed for all {n} projects of the application."},
		{"Quality gate Sonar superato per «{x}».", "Sonar quality gate passed for “{x}”."},
		{"«{p}»: {list}", "“{p}”: {list}"},
		{"quality gate non superato", "quality gate failed"},
		{"quality gate non superato ({x})", "quality gate failed ({x})"},
		{"nessun quality gate calcolato", "no quality gate computed"},
		{"nessuna analisi", "no analysis"},
		{"ultima analisi di {n} giorni fa (al massimo {n2})", "last analysis {n} days ago (at most {n2})"},
	}
}

// Frasi della lista guidata della pipeline, delle metriche di consegna e delle modifiche alle regole.
func phrasesPipelineMetrics() [][2]string {
	return [][2]string{
		// Lista guidata della pipeline
		{"La politica della pipeline è definita", "The pipeline policy is defined"},
		{"Nessuna politica salvata: non si sa cosa richiedere a questa applicazione.", "No policy saved: there is nothing to ask of this application."},
		{"Classe «{x}», versione {n} della politica.", "Class “{x}”, version {n} of the policy."},
		{"Un repository è associato all'applicazione", "A repository is linked to the application"},
		{"Nessun servizio o repository collegato: la pipeline non può essere letta.", "No service or repository linked: the pipeline cannot be read."},
		{"1 servizio collegato.", "1 service linked."},
		{"{n} servizi collegati.", "{n} services linked."},
		{"La pipeline invia gli esiti dei controlli", "The pipeline sends the check results"},
		{"Nessun esito ricevuto: il repository non ha ancora una pipeline che lo dichiari.", "No result received: the repository has no pipeline declaring it yet."},
		{"{n} servizi su {n2} hanno inviato almeno un esito.", "{n} services out of {n2} have sent at least one result."},
		{"I controlli richiesti dalla politica girano", "The checks required by the policy are running"},
		{"Tutti i controlli richiesti sono presenti nella modalità giusta.", "Every required check is there in the right mode."},
		{"Mancano o sono troppo deboli: {list}.", "Missing or too weak: {list}."},
		{"{x} (spento)", "{x} (off)"},
		{"{x} (avviso)", "{x} (warning)"},
		{"{x} (bloccante)", "{x} (blocking)"},
		{"I rilasci arrivano da una pipeline", "Releases come from a pipeline"},
		{"1 rilascio registrato.", "1 release recorded."},
		{"{n} rilasci registrati.", "{n} releases recorded."},
		{"Nessun rilascio registrato.", "No release recorded."},
		{"Le SBOM sono allegate ai rilasci", "SBOMs are attached to the releases"},
		{"1 SBOM ricevuta.", "1 SBOM received."},
		{"{n} SBOM ricevute.", "{n} SBOMs received."},
		{"Nessuna SBOM ricevuta.", "No SBOM received."},

		// Metriche di consegna
		{"Frequenza di rilascio", "Deployment frequency"},
		{"rilasci a settimana", "releases per week"},
		{"Deploy riusciti in produzione", "Successful deployments to production"},
		{"Lead time delle modifiche", "Lead time for changes"},
		{"giorni", "days"},
		{"Dall'inizio della modifica al deploy in produzione (mediana)", "From the start of the change to the production deployment (median)"},
		{"Tasso di fallimento", "Change failure rate"},
		{"Deploy in produzione seguiti da incidente, rollback o hotfix", "Production deployments followed by an incident, rollback or hotfix"},
		{"Tempo di ripristino", "Time to restore"},
		{"ore", "hours"},
		{"Dall'incidente al servizio ripristinato (mediana)", "From the incident to the service restored (median)"},
		{"Tutta l'organizzazione", "The whole organisation"},

		// Modifiche alle regole delle pipeline (DiffPolicy)
		{"Nuovo controllo: {a}", "New check: {a}"},
		{"Controllo modificato: {a} (nome o nomi alternativi)", "Check changed: {a} (name or alternative names)"},
		{"Controllo tolto: {a}", "Check removed: {a}"},
		{"Nuova classe «{a}» ({b})", "New class \"{a}\" ({b})"},
		{"Classe «{a}» rinominata «{b}»", "Class \"{a}\" renamed \"{b}\""},
		{"Classe «{a}»: da {b} a {c}", "Class \"{a}\": from {b} to {c}"},
		{"Classe «{a}», {b}: da {c} a {d}", "Class \"{a}\", {b}: from {c} to {d}"},
		{"Classe «{a}», {b}: {c}", "Class \"{a}\", {b}: {c}"},
		{"Classe tolta: «{a}»", "Class removed: \"{a}\""},
		{"L'ordine delle classi è cambiato (decide la prima che corrisponde)", "The order of the classes has changed (the first match decides)"},
		{"Campo dell'esposizione: «{a}» → «{b}»", "Exposure field: \"{a}\" → \"{b}\""},
		{"spento", "off"},
		{"avviso", "warning"},
		{"bloccante", "blocking"},
		{"tutte le applicazioni", "all applications"},
		{"senza funzione critica DORA", "no DORA critical function"},
		{"funzione critica DORA", "DORA critical function"},
		{"criticità {a}", "criticality {a}"},
		{"dati {a}", "data {a}"},
		{"esposizione {a}", "exposure {a}"},
	}
}

// localizeReasons mette nella lingua di chi legge i motivi di una decisione.
func localizeReasons(lang string, rs []GateReason) {
	shorten(rs)
	for i := range rs {
		rs[i].Label, rs[i].Message = i18n.Phrase(lang, rs[i].Label), i18n.Phrase(lang, rs[i].Message)
		rs[i].Detail = i18n.Phrase(lang, rs[i].Detail)
	}
}

// In è lo stesso esito nella lingua indicata. Ciò che si registra resta in italiano.
func (o *GateOutcome) In(lang string) *GateOutcome {
	if o != nil && lang != i18n.Default {
		localizeReasons(lang, o.Reasons)
		o.Summary = i18n.Phrase(lang, o.Summary)
	}
	return o
}

// Frasi della regola sui rilievi del codice.
func phrasesGateCodeFindings() [][2]string {
	return [][2]string{
		{"Nessun servizio sulla pipeline: non c'è un'analisi del codice.", "No service on the pipeline: there is no code analysis."},
		{"Nessun rilievo del codice oltre la soglia.", "No code findings above the threshold."},
		{"{x}: 1 segreto nel codice da togliere.", "{x}: 1 secret in the code to remove."},
		{"{x}: {n} segreti nel codice da togliere.", "{x}: {n} secrets in the code to remove."},
		{"{x}: su questa versione non è stata fatta la ricerca di segreti nel codice.", "{x}: this version was not checked for secrets in the code."},
		{"{x}: 1 difetto di sicurezza nel codice da correggere.", "{x}: 1 security flaw in the code to fix."},
		{"{x}: {n} difetti di sicurezza nel codice da correggere.", "{x}: {n} security flaws in the code to fix."},
		{"{x}: su questa versione non è stata fatta l'analisi del codice.", "{x}: the code of this version was not analysed."},
		{"{x}: 1 configurazione insicura da correggere.", "{x}: 1 insecure configuration to fix."},
		{"{x}: {n} configurazioni insicure da correggere.", "{x}: {n} insecure configurations to fix."},
		{"{x}: su questa versione non è stato fatto il controllo delle configurazioni.", "{x}: the configurations of this version were not checked."},
		{"{x}: 1 licenza non ammessa da sistemare.", "{x}: 1 licence not allowed to sort out."},
		{"{x}: {n} licenze non ammesse da sistemare.", "{x}: {n} licences not allowed to sort out."},
		{"{x}: su questa versione non è stato fatto il controllo delle licenze.", "{x}: the licences of this version were not checked."},
	}
}
