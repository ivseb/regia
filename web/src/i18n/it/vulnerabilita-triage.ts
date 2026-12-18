// Vulnerabilità, passo 2: segni «usata in attacchi nel mondo» ed EPSS, triage (dichiarazioni VEX), vista per CVE
// e orologio per fase (pages/Vulnerabilities.tsx, pages/vulnerabilities/, internal/modules/devsecops/vulnvex.go e vulncve.go).
import type { Source } from "../types";

export default {
  // Schede e filtri della pagina.
  "vulnerabilita.vista.per_vulnerabilita": "Per vulnerabilità",
  "vulnerabilita.vista.per_cve": "Per CVE",
  "vulnerabilita.filtro.solo_sfruttate": "solo quelle usate in attacchi nel mondo",
  "vulnerabilita.stadio.not_affected": "non ci riguarda",
  "vulnerabilita.evento.vex": "dichiarata «non ci riguarda» dal triage",
  "vulnerabilita.evento.vex_ended": "tornata da correggere: la dichiarazione «non ci riguarda» non vale più",

  // Segni accanto a una vulnerabilità.
  "vulnerabilita.kev.label": "Usata in attacchi nel mondo",
  "vulnerabilita.kev.title":
    "Nel catalogo KEV (Known Exploited Vulnerabilities) della CISA: qualcuno l'ha già usata in attacchi reali. Non vuol dire che sia successo a voi.",
  "vulnerabilita.kev.spiega":
    "Usata in attacchi nel mondo: è nel catalogo KEV della CISA, quindi qualcuno l'ha già usata contro altri sistemi. Non vuol dire che sia successo a voi. Va corretta prima delle altre, anche se la gravità sembra più bassa.",
  "vulnerabilita.epss.etichetta": "Probabilità di attacco (EPSS)",
  "vulnerabilita.epss.title":
    "Probabilità di attacco (EPSS): quanto è probabile che venga sfruttata nei prossimi 30 giorni, secondo il modello EPSS di FIRST.",
  "vulnerabilita.epss.breve": "Probabilità di attacco {p}",
  "vulnerabilita.epss.valore": "{n}%",
  "vulnerabilita.epss.meno": "meno di {n}%",
  "vulnerabilita.risposta.not_affected": "non ci riguarda",
  "vulnerabilita.risposta.affected": "ci riguarda",
  "vulnerabilita.dettaglio.triage": "Triage",

  // Indicatori del cruscotto.

  // Coda delle applicazioni senza padrone.

  // Orologio per fase.
  "vulnerabilita.fase.triage": "Smistamento",
  "vulnerabilita.fase.fix": "Correzione",
  "vulnerabilita.fase.approval": "Approvazione",
  "vulnerabilita.fase.release": "Rilascio",
  "vulnerabilita.durata.lt1h": "meno di un'ora",
  "vulnerabilita.durata.ore": { one: "{count} ora", other: "{count} ore" },
  "vulnerabilita.durata.giorni": { one: "{count} giorno", other: "{count} giorni" },
  "vulnerabilita.fasi.titolo": "Tempo per fase",
  "vulnerabilita.fasi.in_corso": "(in corso)",
  "vulnerabilita.fasi.ferma": "L'orologio è fermo: il rischio è accettato con un'eccezione.",
  "vulnerabilita.fasi.conclusa": "Conclusa: non c'è più niente da fare.",
  "vulnerabilita.fasi.nessun_tempo": "Appena rilevata: nessun tempo da mostrare.",
  "vulnerabilita.fasi.mediane_titolo": "Tempo per fase (ultimi {days} giorni)",
  "vulnerabilita.fasi.chiuse": { one: "{count} chiusa", other: "{count} chiuse" },
  "vulnerabilita.fasi.spiega":
    "Valori tipici (mediane) delle vulnerabilità chiuse. Smistamento: dalla scoperta alla prima decisione. Correzione: fino a «risolta», senza le attese di firma. Approvazione: le attese di una firma. Rilascio: da «risolta» a quando sparisce dalla produzione.",
  "vulnerabilita.fasi.critiche48": "Critiche chiuse entro 48 ore:",
  "vulnerabilita.fasi.x_su_y": "{x} su {y}",
  "vulnerabilita.fasi.in_tutto": "In tutto",
  "vulnerabilita.fasi.col_chiuse": "Chiuse",
  "vulnerabilita.fasi.col_critiche": "Critiche entro 48 ore",
  "vulnerabilita.fasi.nessuna_chiusa": "Nessuna vulnerabilità chiusa negli ultimi {days} giorni.",

  // Vista per CVE.
  "vulnerabilita.cve.elenco": "Elenco per CVE",
  "vulnerabilita.cve.filtro_triage": "Triage",
  "vulnerabilita.cve.filtro_aperte": "Da correggere o escluse",
  "vulnerabilita.cve.filtro_senza_triage": "Senza triage",
  "vulnerabilita.cve.filtro_tutte": "Tutte, anche chiuse",
  "vulnerabilita.cve.ordina_urgenza": "Prima le più urgenti",
  "vulnerabilita.cve.ordina_applicazioni": "Per applicazioni colpite",
  "vulnerabilita.cve.ordina_epss": "Per probabilità di attacco",
  "vulnerabilita.cve.n_cve": { one: "{count} CVE diversa", other: "{count} CVE diverse" },
  "vulnerabilita.cve.nessuna": "Nessuna CVE con questi filtri.",
  "vulnerabilita.cve.da_correggere": {
    zero: "Nulla da correggere",
    one: "{count} da correggere",
    other: "{count} da correggere",
  },
  "vulnerabilita.cve.pronte": {
    one: "{count} già corretta, aspetta il rilascio",
    other: "{count} già corrette, aspettano il rilascio",
  },
  "vulnerabilita.cve.in_applicazioni": { one: "in {count} applicazione", other: "in {count} applicazioni" },
  "vulnerabilita.cve.non_ci_riguardano": { one: "{count} non ci riguarda", other: "{count} non ci riguardano" },
  "vulnerabilita.cve.in_eccezione": { one: "{count} in eccezione", other: "{count} in eccezione" },
  "vulnerabilita.cve.chiuse": { one: "{count} chiusa", other: "{count} chiuse" },
  "vulnerabilita.cve.dichiarazioni": {
    one: "{count} dichiarazione in vigore",
    other: "{count} dichiarazioni in vigore",
  },
  "vulnerabilita.cve.scadute": {
    zero: "oltre la scadenza",
    one: "{count} oltre la scadenza",
    other: "{count} oltre la scadenza",
  },
  "vulnerabilita.cve.la_prima": "la prima il {day}",
  "vulnerabilita.cve.colpite": "Applicazioni colpite",
  "vulnerabilita.cve.col_pacchetto": "Pacchetto",
  "vulnerabilita.triage_stato.none": "Triage da fare",
  "vulnerabilita.triage_stato.partial": "Triage in parte",
  "vulnerabilita.triage_stato.affected": "Ci riguarda",
  "vulnerabilita.triage_stato.not_affected": "Non ci riguarda",
  "vulnerabilita.triage_stato.closed": "Nessun triage da fare",
  "vulnerabilita.triage.non_serve": "Non c'è più nulla di aperto: il triage non serve.",
  // La CVE come si chiude: pagina della CVE (pages/vulnerabilities/PerCVE.tsx).
  "vulnerabilita.cve.come.titolo": "Come si chiude",
  "vulnerabilita.cve.come.spiega":
    "Si chiude da sola quando la produzione non ha più la versione che la contiene: basta rilasciare la versione corretta. Qui sotto, le correzioni e le richieste che ci portano.",
  "vulnerabilita.cve.come.nessuna":
    "Nessuna correzione né richiesta per ora: «Prepara la correzione» sulla riga dell'applicazione la chiede al CI.",
  "vulnerabilita.cve.come.ritirate": {
    one: "{count} correzione ritirata non è mostrata.",
    other: "{count} correzioni ritirate non sono mostrate.",
  },
  "vulnerabilita.cve.come.richieste": "Richieste «Prepara la correzione»",
  "vulnerabilita.cve.vedi_correzione": "Vedi la correzione {code}",
  "vulnerabilita.cve.vedi_richiesta": "Vedi la richiesta {code}",
  "vulnerabilita.cve.chiusa_dalla_versione": "Chiusa dalla versione {version}",
  "vulnerabilita.cve.chiusa_dalla_versione_change": "Chiusa dalla versione {version} ({change})",
  "vulnerabilita.cve.chiusa_da_sola": "Chiusa da sola: non compare più nei report",

  // Modulo di triage.
  "vulnerabilita.triage.titolo": "Triage: ci riguarda?",
  "vulnerabilita.triage.spiega":
    "La risposta vale per questa CVE anche nei report che arriveranno, fino alla scadenza. «Non ci riguarda» la toglie dal lavoro da fare; «ci riguarda» conferma che va corretta.",
  "vulnerabilita.triage.risposta": "La risposta",
  "vulnerabilita.triage.non_ci_riguarda": "Non ci riguarda",
  "vulnerabilita.triage.ci_riguarda": "Ci riguarda: va corretta",
  "vulnerabilita.triage.applicazione": "Applicazione",
  "vulnerabilita.triage.scegli": "Scegli…",
  "vulnerabilita.triage.tutte": "Tutte le applicazioni",
  "vulnerabilita.triage.pacchetto": "Pacchetto (facoltativo)",
  "vulnerabilita.triage.tutti_i_pacchetti": "Tutti i pacchetti",
  "vulnerabilita.triage.motivo": "Perché non ci riguarda",
  "vulnerabilita.triage.scegli_motivo": "Scegli il motivo…",
  "vulnerabilita.triage.nota": "Come lo sai",
  "vulnerabilita.triage.nota_esempio_na":
    "Per esempio: la funzione vulnerabile non viene mai chiamata, verificato sul codice il…",
  "vulnerabilita.triage.nota_esempio_a": "Per esempio: il servizio espone la funzione vulnerabile su internet",
  "vulnerabilita.triage.fino_al": "Vale fino al",
  "vulnerabilita.triage.al_massimo": "Al massimo {days} giorni, poi si rivede.",
  "vulnerabilita.triage.vale_per": "Vale per:",
  "vulnerabilita.triage.dichiara": "Dichiara",
  "vulnerabilita.motivo.component_not_present": "il componente non è presente",
  "vulnerabilita.motivo.vulnerable_code_not_present": "il codice vulnerabile non è presente",
  "vulnerabilita.motivo.vulnerable_code_not_in_execute_path": "il codice vulnerabile non viene mai eseguito",
  "vulnerabilita.motivo.vulnerable_code_cannot_be_controlled_by_adversary": "non raggiungibile da un attaccante",
  "vulnerabilita.motivo.inline_mitigations_already_exist": "ci sono già difese che la neutralizzano",
  "vulnerabilita.ambito.all": "tutte le applicazioni",
  "vulnerabilita.ambito.allPkg": "tutte le applicazioni, solo il pacchetto {pkg}",
  "vulnerabilita.ambito.app": "{app}",
  "vulnerabilita.ambito.appPkg": "{app}, solo il pacchetto {pkg}",
  "vulnerabilita.esito.uscite": {
    one: "{code}: una vulnerabilità è uscita dal lavoro da fare.",
    other: "{code}: {count} vulnerabilità sono uscite dal lavoro da fare.",
  },
  "vulnerabilita.esito.nessuna":
    "{code}: dichiarazione registrata. Nessuna vulnerabilità da correggere cambia ora; varrà per i prossimi report.",
  "vulnerabilita.esito.affected": "{code}: registrato che ci riguarda. Le vulnerabilità restano da correggere.",
  "vulnerabilita.esito.tornate": {
    one: "{code} ritirata: una vulnerabilità è tornata da correggere.",
    other: "{code} ritirata: {count} vulnerabilità sono tornate da correggere.",
  },
  "vulnerabilita.esito.ritirata": "{code} ritirata.",

  // Dichiarazioni.
  "vulnerabilita.dichiarazioni.titolo": "Dichiarazioni di triage",
  "vulnerabilita.dichiarazioni.nessuna": "Nessuna dichiarazione per questa CVE.",
  "vulnerabilita.dichiarazione.da": "Scritta da {who} {when}",
  "vulnerabilita.dichiarazione.fino_al": "fino al {day}",
  "vulnerabilita.dichiarazione.segue": {
    zero: "nessuna vulnerabilità la segue ora",
    one: "la segue {count} vulnerabilità",
    other: "la seguono {count} vulnerabilità",
  },
  "vulnerabilita.dichiarazione.ritirata_da": "Ritirata da {who} il {day}",
  "vulnerabilita.dichiarazione.ritira": "Ritira",
  "vulnerabilita.stato.active": "In vigore",
  "vulnerabilita.stato.expired": "Scaduta",
  "vulnerabilita.stato.revoked": "Ritirata",
  "vulnerabilita.ritiro.titolo": "Ritira {code}",
  "vulnerabilita.ritiro.spiega": {
    zero: "Nessuna vulnerabilità segue questa dichiarazione: ritirarla non cambia il lavoro da fare.",
    one: "La vulnerabilità che la segue torna da correggere, con la sua scadenza.",
    other: "Le {count} vulnerabilità che la seguono tornano da correggere, con le loro scadenze.",
  },
  "vulnerabilita.ritiro.perche": "Perché la ritiri",
  "vulnerabilita.ritiro.conferma": "Ritira la dichiarazione",
  "vulnerabilita.registro.titolo": "Dichiarazioni di triage",
  "vulnerabilita.registro.stato": "Stato delle dichiarazioni",
  "vulnerabilita.registro.nessuna": "Nessuna dichiarazione. Si scrivono dalla vista «Per CVE», aprendo una CVE.",
} satisfies Source;
