// Configurazione → Vulnerabilità divisa in schede (pages/VulnerabilityConfig.tsx): nomi delle
// schede, la riga «a che punto sei» in cima e l'apertura di ogni scheda (a cosa serve, quando
// toccarla, chi la tocca), scritte per chi non è del mestiere.
import type { Source } from "../types";

export default {
  "configurazione.vuln.schede.titolo": "Parti della configurazione",
  "configurazione.vuln.schede.intro":
    "Qui decidi come Regia tratta le vulnerabilità: entro quando vanno corrette, chi approva le eccezioni, come si preparano le correzioni, cosa può avviare nel CI e come si aggiornano le dipendenze. Ogni scheda è una parte a sé: si salva da sola e non serve farle tutte insieme.",
  "configurazione.vuln.scheda.scadenze": "Scadenze",
  "configurazione.vuln.scheda.eccezioni": "Eccezioni",
  "configurazione.vuln.scheda.correzioni": "Correzioni",
  "configurazione.vuln.scheda.azioni": "Azioni nel CI",
  "configurazione.vuln.scheda.renovate": "Renovate",
  "configurazione.vuln.scheda.storico": "Storico",

  "configurazione.vuln.punto.titolo": "A che punto sei",
  "configurazione.vuln.punto.scadenze_default": "valori di partenza, non ancora salvati",
  "configurazione.vuln.punto.scadenze_ok": "scelte e salvate",
  "configurazione.vuln.punto.correzioni_default": "politica predefinita",
  "configurazione.vuln.punto.correzioni_ok": "politica scelta",
  "configurazione.vuln.punto.renovate_default": "politica predefinita",
  "configurazione.vuln.punto.renovate_ok": "politica scelta",
  "configurazione.vuln.punto.azione_manca": "«{azione}» manca",
  "configurazione.vuln.punto.azione_stato": "«{azione}» {stato}",
  "configurazione.vuln.punto.vai": "Apri",

  "configurazione.vuln.apre.cosa": "A cosa serve",
  "configurazione.vuln.apre.quando": "Quando toccarla",
  "configurazione.vuln.apre.chi": "Chi la tocca",
  "configurazione.vuln.apre.scadenze.cosa":
    "Dice entro quanti giorni va corretta una vulnerabilità, secondo quanto è grave e quanto conta l'applicazione, e chi viene avvisato quando la scadenza si avvicina o passa.",
  "configurazione.vuln.apre.scadenze.quando":
    "All'inizio, per fissare le regole; poi solo se cambia la politica di sicurezza. Prima di salvare vedi quante vulnerabilità di oggi scadrebbero.",
  "configurazione.vuln.apre.scadenze.chi": "Chi amministra DevSecOps.",
  "configurazione.vuln.apre.eccezioni.cosa":
    "Un'eccezione è la decisione di non correggere (per ora) una vulnerabilità. Qui scegli chi deve approvarla, anche diversamente secondo la gravità.",
  "configurazione.vuln.apre.eccezioni.quando":
    "Una volta, quando decidete chi si prende la responsabilità dei rischi accettati.",
  "configurazione.vuln.apre.eccezioni.chi": "Chi amministra DevSecOps, d'accordo con la sicurezza.",
  "configurazione.vuln.apre.correzioni.cosa":
    "Una correzione può aggiornare solo il lockfile, salire di versione o forzare un pacchetto. Qui dici quali strade sono ammesse da sole e quali vanno giudicate, secondo l'applicazione.",
  "configurazione.vuln.apre.correzioni.quando":
    "Quando le prime correzioni arrivano e volete decidere quanto lasciare fare in automatico.",
  "configurazione.vuln.apre.correzioni.chi": "La sicurezza.",
  "configurazione.vuln.apre.azioni.cosa":
    "Regia può avviare due lavori nel CI, mai in produzione: «Rilancia l'analisi» (rifà SBOM e scansione di un servizio) e «Prepara la correzione» (apre una proposta di correzione). Qui dici quale workflow usare e approvi il suo contenuto: se il file cambia, l'azione si ferma finché non lo riapprovi.",
  "configurazione.vuln.apre.azioni.quando":
    "Quando vuoi che i team possano rilanciare l'analisi o farsi preparare la correzione da Regia; e ogni volta che un file del workflow cambia.",
  "configurazione.vuln.apre.azioni.chi":
    "La sicurezza approva i file; chi amministra l'integrazione fornisce la credenziale di avvio.",
  "configurazione.vuln.apre.renovate.cosa":
    "Renovate e Dependabot aprono da soli le pull request che aggiornano le dipendenze. Qui decidi quanto aspettare prima di proporre una versione nuova e cosa si può unire da solo, secondo la criticità; Regia genera il file di Renovate per ogni repository.",
  "configurazione.vuln.apre.renovate.quando":
    "Quando cominciate a usare Renovate, o se gli aggiornamenti automatici sono troppi o troppo pochi.",
  "configurazione.vuln.apre.renovate.chi": "La sicurezza, sentiti i team.",
  "configurazione.vuln.apre.storico.cosa":
    "Le ultime modifiche a questa configurazione: chi, quando, cosa. Da qui si può anche tornare a valori di prima.",
  "configurazione.vuln.apre.storico.quando": "Quando qualcosa si comporta diversamente da ieri.",
  "configurazione.vuln.apre.storico.chi": "Chiunque possa vedere la configurazione.",
} satisfies Source;
