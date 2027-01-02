// Vulnerabilità: segni «usata in attacchi nel mondo» ed EPSS, triage (dichiarazioni VEX), vista per CVE
// e orologio per fase (pages/vulnerabilities/Vulnerabilities.tsx, pages/vulnerabilities/, internal/modules/devsecops/vulns/vulnvex.go e vulncve.go).
import type { Source } from "../types";

export default {
  // Schede e filtri della pagina.
  "vulnerabilities.vista.per_vulnerability": "Per vulnerabilità",
  "vulnerabilities.vista.per_cve": "Per CVE",
  "vulnerabilities.filtro.only_exploited": "solo quelle usate in attacchi nel mondo",
  "vulnerabilities.stadio.not_affected": "non ci riguarda",
  "vulnerabilities.evento.vex": "dichiarata «non ci riguarda» dal triage",
  "vulnerabilities.evento.exploited": "l'elenco pubblico dice che è usata in attacchi reali",
  "vulnerabilities.evento.vex_ended": "tornata da correggere: la dichiarazione «non ci riguarda» non vale più",

  // Segni accanto a una vulnerabilità.
  "vulnerabilities.kev.label": "Usata in attacchi nel mondo",
  "vulnerabilities.kev.title":
    "Nel catalogo KEV (Known Exploited Vulnerabilities) della CISA: qualcuno l'ha già usata in attacchi reali. Non vuol dire che sia successo a voi.",
  "vulnerabilities.kev.spiega":
    "Usata in attacchi nel mondo: è nel catalogo KEV della CISA, quindi qualcuno l'ha già usata contro altri sistemi. Non vuol dire che sia successo a voi. Va corretta prima delle altre, anche se la gravità sembra più bassa.",
  "vulnerabilities.epss.etichetta": "Probabilità di attacco (EPSS)",
  "vulnerabilities.epss.title":
    "Probabilità di attacco (EPSS): quanto è probabile che venga sfruttata nei prossimi 30 giorni, secondo il modello EPSS di FIRST.",
  "vulnerabilities.epss.breve": "Probabilità di attacco {p}",
  "vulnerabilities.epss.valore": "{n}%",
  "vulnerabilities.epss.less": "meno di {n}%",
  "vulnerabilities.risposta.not_affected": "non ci riguarda",
  "vulnerabilities.risposta.affected": "ci riguarda",
  "vulnerabilities.dettaglio.triage": "Triage",

  // Indicatori del cruscotto.

  // Coda delle applicazioni senza padrone.

  // Orologio per fase.
  "vulnerabilities.fase.triage": "Smistamento",
  "vulnerabilities.fase.fix": "Correzione",
  "vulnerabilities.fase.approval": "Approvazione",
  "vulnerabilities.fase.release": "Rilascio",
  "vulnerabilities.durata.lt1h": "meno di un'ora",
  "vulnerabilities.durata.ore": { one: "{count} ora", other: "{count} ore" },
  "vulnerabilities.durata.giorni": { one: "{count} giorno", other: "{count} giorni" },
  "vulnerabilities.fasi.titolo": "Tempo per fase",
  "vulnerabilities.fasi.in_progress": "(in corso)",
  "vulnerabilities.fasi.ferma": "L'orologio è fermo: il rischio è accettato con un'eccezione.",
  "vulnerabilities.fasi.conclusa": "Conclusa: non c'è più niente da fare.",
  "vulnerabilities.fasi.no_time": "Appena rilevata: nessun tempo da mostrare.",
  "vulnerabilities.fasi.medians_title": "Tempo per fase (ultimi {days} giorni)",
  "vulnerabilities.fasi.chiuse": { one: "{count} chiusa", other: "{count} chiuse" },
  "vulnerabilities.fasi.spiega":
    "Valori tipici (mediane) delle vulnerabilità chiuse. Smistamento: dalla scoperta alla prima decisione. Correzione: fino a «risolta», senza le attese di firma. Approvazione: le attese di una firma. Rilascio: da «risolta» a quando sparisce dalla produzione.",
  "vulnerabilities.fasi.critical48": "Critiche chiuse entro 48 ore:",
  "vulnerabilities.fasi.x_su_y": "{x} su {y}",
  "vulnerabilities.fasi.in_total": "In tutto",
  "vulnerabilities.fasi.col_closed": "Chiuse",
  "vulnerabilities.fasi.col_critical": "Critiche entro 48 ore",
  "vulnerabilities.fasi.none_closed": "Nessuna vulnerabilità chiusa negli ultimi {days} giorni.",

  // Vista per CVE.
  "vulnerabilities.cve.elenco": "Elenco per CVE",
  "vulnerabilities.cve.triage_filter": "Triage",
  "vulnerabilities.cve.open_filter": "Da correggere o escluse",
  "vulnerabilities.cve.untriaged_filter": "Senza triage",
  "vulnerabilities.cve.all_filter": "Tutte, anche chiuse",
  "vulnerabilities.cve.sort_urgency": "Prima le più urgenti",
  "vulnerabilities.cve.sort_applications": "Per applicazioni colpite",
  "vulnerabilities.cve.sort_epss": "Per probabilità di attacco",
  "vulnerabilities.cve.n_cve": { one: "{count} CVE diversa", other: "{count} CVE diverse" },
  "vulnerabilities.cve.nessuna": "Nessuna CVE con questi filtri.",
  "vulnerabilities.cve.to_fix": {
    zero: "Nulla da correggere",
    one: "{count} da correggere",
    other: "{count} da correggere",
  },
  "vulnerabilities.cve.ready_plural": {
    one: "{count} già corretta, aspetta il rilascio",
    other: "{count} già corrette, aspettano il rilascio",
  },
  "vulnerabilities.cve.in_applications": { one: "in {count} applicazione", other: "in {count} applicazioni" },
  "vulnerabilities.cve.not_our_concern": { one: "{count} non ci riguarda", other: "{count} non ci riguardano" },
  "vulnerabilities.cve.under_exception": { one: "{count} in eccezione", other: "{count} in eccezione" },
  "vulnerabilities.cve.chiuse": { one: "{count} chiusa", other: "{count} chiuse" },
  "vulnerabilities.cve.declarations": {
    one: "{count} dichiarazione in vigore",
    other: "{count} dichiarazioni in vigore",
  },
  "vulnerabilities.cve.scadute": {
    zero: "oltre la scadenza",
    one: "{count} oltre la scadenza",
    other: "{count} oltre la scadenza",
  },
  "vulnerabilities.cve.la_prima": "la prima il {day}",
  "vulnerabilities.cve.affected": "Applicazioni colpite",
  "vulnerabilities.cve.col_package": "Pacchetto",
  "vulnerabilities.triage_status.none": "Triage da fare",
  "vulnerabilities.triage_status.partial": "Triage in parte",
  "vulnerabilities.triage_status.affected": "Ci riguarda",
  "vulnerabilities.triage_status.not_affected": "Non ci riguarda",
  "vulnerabilities.triage_status.closed": "Nessun triage da fare",
  "vulnerabilities.triage.non_serve": "Non c'è più nulla di aperto: il triage non serve.",
  // La CVE come si chiude: pagina della CVE (pages/vulnerabilities/PerCVE.tsx).
  "vulnerabilities.cve.come.titolo": "Come si chiude",
  "vulnerabilities.cve.come.spiega":
    "Si chiude da sola quando la produzione non ha più la versione che la contiene: basta rilasciare la versione corretta. Qui sotto, le correzioni e le richieste che ci portano.",
  "vulnerabilities.cve.come.none": "Nessuna correzione né richiesta per ora.",
  "vulnerabilities.cve.come.nessuna":
    "Nessuna correzione né richiesta per ora: «Prepara la correzione» sulla riga dell'applicazione la chiede al CI.",
  "vulnerabilities.cve.come.withdrawn_many": {
    one: "{count} correzione ritirata non è mostrata.",
    other: "{count} correzioni ritirate non sono mostrate.",
  },
  "vulnerabilities.cve.come.richieste": "Richieste «Prepara la correzione»",
  "vulnerabilities.cve.see_fix": "Vedi la correzione {code}",
  "vulnerabilities.cve.see_request": "Vedi la richiesta {code}",
  "vulnerabilities.cve.closed_by_version": "Chiusa dalla versione {version}",
  "vulnerabilities.cve.closed_by_version_change": "Chiusa dalla versione {version} ({change})",
  "vulnerabilities.cve.closed_by_itself": "Chiusa da sola: non compare più nei report",

  // Modulo di triage.
  "vulnerabilities.triage.titolo": "Triage: ci riguarda?",
  "vulnerabilities.triage.spiega":
    "La risposta vale per questa CVE anche nei report che arriveranno, fino alla scadenza. «Non ci riguarda» la toglie dal lavoro da fare; «ci riguarda» conferma che va corretta.",
  "vulnerabilities.triage.risposta": "La risposta",
  "vulnerabilities.triage.not_our_concern": "Non ci riguarda",
  "vulnerabilities.triage.concerns_us": "Ci riguarda: va corretta",
  "vulnerabilities.triage.applicazione": "Applicazione",
  "vulnerabilities.triage.choose": "Scegli…",
  "vulnerabilities.triage.tutte": "Tutte le applicazioni",
  "vulnerabilities.triage.package": "Pacchetto (facoltativo)",
  "vulnerabilities.triage.all_packages": "Tutti i pacchetti",
  "vulnerabilities.triage.motivo": "Perché non ci riguarda",
  "vulnerabilities.triage.choose_reason": "Scegli il motivo…",
  "vulnerabilities.triage.nota": "Come lo sai",
  "vulnerabilities.triage.note_example_na":
    "Per esempio: la funzione vulnerabile non viene mai chiamata, verificato sul codice il…",
  "vulnerabilities.triage.note_example_a": "Per esempio: il servizio espone la funzione vulnerabile su internet",
  "vulnerabilities.triage.until_date": "Vale fino al",
  "vulnerabilities.triage.at_most": "Al massimo {days} giorni, poi si rivede.",
  "vulnerabilities.triage.vale_per": "Vale per:",
  "vulnerabilities.triage.declare": "Dichiara",
  "vulnerabilities.motivo.component_not_present": "il componente non è presente",
  "vulnerabilities.motivo.vulnerable_code_not_present": "il codice vulnerabile non è presente",
  "vulnerabilities.motivo.vulnerable_code_not_in_execute_path": "il codice vulnerabile non viene mai eseguito",
  "vulnerabilities.motivo.vulnerable_code_cannot_be_controlled_by_adversary": "non raggiungibile da un attaccante",
  "vulnerabilities.motivo.inline_mitigations_already_exist": "ci sono già difese che la neutralizzano",
  "vulnerabilities.ambito.all": "tutte le applicazioni",
  "vulnerabilities.ambito.allPkg": "tutte le applicazioni, solo il pacchetto {pkg}",
  "vulnerabilities.ambito.app": "{app}",
  "vulnerabilities.ambito.appPkg": "{app}, solo il pacchetto {pkg}",
  "vulnerabilities.esito.uscite": {
    one: "{code}: una vulnerabilità è uscita dal lavoro da fare.",
    other: "{code}: {count} vulnerabilità sono uscite dal lavoro da fare.",
  },
  "vulnerabilities.esito.nessuna":
    "{code}: dichiarazione registrata. Nessuna vulnerabilità da correggere cambia ora; varrà per i prossimi report.",
  "vulnerabilities.esito.affected": "{code}: registrato che ci riguarda. Le vulnerabilità restano da correggere.",
  "vulnerabilities.esito.returned": {
    one: "{code} ritirata: una vulnerabilità è tornata da correggere.",
    other: "{code} ritirata: {count} vulnerabilità sono tornate da correggere.",
  },
  "vulnerabilities.esito.ritirata": "{code} ritirata.",

  // Dichiarazioni.
  "vulnerabilities.declarations.titolo": "Dichiarazioni di triage",
  "vulnerabilities.declarations.nessuna": "Nessuna dichiarazione per questa CVE.",
  "vulnerabilities.dichiarazione.da": "Scritta da {who} {when}",
  "vulnerabilities.dichiarazione.until_date": "fino al {day}",
  "vulnerabilities.dichiarazione.segue": {
    zero: "nessuna vulnerabilità la segue ora",
    one: "la segue {count} vulnerabilità",
    other: "la seguono {count} vulnerabilità",
  },
  "vulnerabilities.dichiarazione.withdrawn_by": "Ritirata da {who} il {day}",
  "vulnerabilities.dichiarazione.ritira": "Ritira",
  "vulnerabilities.stato.active": "In vigore",
  "vulnerabilities.stato.expired": "Scaduta",
  "vulnerabilities.stato.revoked": "Ritirata",
  "vulnerabilities.ritiro.titolo": "Ritira {code}",
  "vulnerabilities.ritiro.spiega": {
    zero: "Nessuna vulnerabilità segue questa dichiarazione: ritirarla non cambia il lavoro da fare.",
    one: "La vulnerabilità che la segue torna da correggere, con la sua scadenza.",
    other: "Le {count} vulnerabilità che la seguono tornano da correggere, con le loro scadenze.",
  },
  "vulnerabilities.ritiro.why": "Perché la ritiri",
  "vulnerabilities.ritiro.conferma": "Ritira la dichiarazione",
  "vulnerabilities.registro.titolo": "Dichiarazioni di triage",
  "vulnerabilities.registro.stato": "Stato delle dichiarazioni",
  "vulnerabilities.registro.none_in_state": "Nessuna dichiarazione in questo stato.",
  "vulnerabilities.risk.search": "Cerca un rischio per chiave o titolo",
  "vulnerabilities.risk.none": "Nessun rischio con questo testo.",
  "vulnerabilities.registro.none": "Nessuna dichiarazione.",
  "vulnerabilities.registro.nessuna": "Nessuna dichiarazione. Si scrivono dalla vista «Per CVE», aprendo una CVE.",
  "vulnerabilities.esito.waiting": {
    one: "{code}: {count} vulnerabilità resta da correggere finché una seconda persona non conferma.",
    other: "{code}: {count} vulnerabilità restano da correggere finché una seconda persona non conferma.",
  },
} satisfies Source;
