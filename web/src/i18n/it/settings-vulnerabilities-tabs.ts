// Configurazione → Vulnerabilità divisa in schede (pages/VulnerabilityConfig.tsx): nomi delle
// schede, la riga «a che punto sei» in cima e l'apertura di ogni scheda (a cosa serve, quando
// toccarla, chi la tocca), scritte per chi non è del mestiere.
import type { Source } from "../types";

export default {
  "settings.vuln.schede.titolo": "Parti della configurazione",
  "settings.vuln.schede.intro":
    "Qui decidi come Regia tratta le vulnerabilità: entro quando vanno corrette, chi approva le eccezioni, come si preparano le correzioni, cosa può avviare nel CI e come si aggiornano le dipendenze. Ogni scheda è una parte a sé: si salva da sola e non serve farle tutte insieme.",
  "settings.vuln.scheda.scadenze": "Scadenze",
  "settings.vuln.scheda.eccezioni": "Eccezioni",
  "settings.vuln.scheda.correzioni": "Correzioni",
  "settings.vuln.scheda.azioni": "Azioni nel CI",
  "settings.vuln.scheda.renovate": "Renovate",
  "settings.vuln.scheda.storico": "Storico",

  "settings.vuln.punto.titolo": "A che punto sei",
  "settings.vuln.punto.scadenze_default": "valori di partenza, non ancora salvati",
  "settings.vuln.punto.scadenze_ok": "scelte e salvate",
  "settings.vuln.punto.correzioni_default": "politica predefinita",
  "settings.vuln.punto.correzioni_ok": "politica scelta",
  "settings.vuln.punto.renovate_default": "politica predefinita",
  "settings.vuln.punto.renovate_ok": "politica scelta",
  "settings.vuln.punto.azione_manca": "«{azione}» manca",
  "settings.vuln.punto.azione_stato": "«{azione}» {stato}",
  "settings.vuln.punto.vai": "Apri",

  "settings.vuln.apre.cosa": "A cosa serve",
  "settings.vuln.apre.quando": "Quando toccarla",
  "settings.vuln.apre.chi": "Chi la tocca",
  "settings.vuln.apre.scadenze.cosa":
    "Dice entro quanti giorni va corretta una vulnerabilità, secondo quanto è grave e quanto conta l'applicazione, e chi viene avvisato quando la scadenza si avvicina o passa.",
  "settings.vuln.apre.scadenze.quando":
    "All'inizio, per fissare le regole; poi solo se cambia la politica di sicurezza. Prima di salvare vedi quante vulnerabilità di oggi scadrebbero.",
  "settings.vuln.apre.scadenze.chi": "Chi amministra DevSecOps.",
  "settings.vuln.apre.eccezioni.cosa":
    "Un'eccezione è la decisione di non correggere (per ora) una vulnerabilità. Qui scegli chi deve approvarla, anche diversamente secondo la gravità.",
  "settings.vuln.apre.eccezioni.quando":
    "Una volta, quando decidete chi si prende la responsabilità dei rischi accettati.",
  "settings.vuln.apre.eccezioni.chi": "Chi amministra DevSecOps, d'accordo con la sicurezza.",
  "settings.vuln.apre.correzioni.cosa":
    "Una correzione può aggiornare solo il lockfile, salire di versione o forzare un pacchetto. Qui dici quali strade sono ammesse da sole e quali vanno giudicate, secondo l'applicazione.",
  "settings.vuln.apre.correzioni.quando":
    "Quando le prime correzioni arrivano e volete decidere quanto lasciare fare in automatico.",
  "settings.vuln.apre.correzioni.chi": "La sicurezza.",
  "settings.vuln.apre.azioni.cosa":
    "Regia può avviare due lavori nel CI, mai in produzione: «Rilancia l'analisi» (rifà SBOM e scansione di un servizio) e «Prepara la correzione» (apre una proposta di correzione). Qui dici quale workflow usare e approvi il suo contenuto: se il file cambia, l'azione si ferma finché non lo riapprovi.",
  "settings.vuln.apre.azioni.quando":
    "Quando vuoi che i team possano rilanciare l'analisi o farsi preparare la correzione da Regia; e ogni volta che un file del workflow cambia.",
  "settings.vuln.apre.azioni.chi":
    "La sicurezza approva i file; chi amministra l'integrazione fornisce la credenziale di avvio.",
  "settings.vuln.apre.renovate.cosa":
    "Renovate e Dependabot aprono da soli le pull request che aggiornano le dipendenze. Qui decidi quanto aspettare prima di proporre una versione nuova e cosa si può unire da solo, secondo la criticità; Regia genera il file di Renovate per ogni repository.",
  "settings.vuln.apre.renovate.quando":
    "Quando cominciate a usare Renovate, o se gli aggiornamenti automatici sono troppi o troppo pochi.",
  "settings.vuln.apre.renovate.chi": "La sicurezza, sentiti i team.",
  "settings.vuln.apre.storico.cosa":
    "Le ultime modifiche a questa configurazione: chi, quando, cosa. Da qui si può anche tornare a valori di prima.",
  "settings.vuln.apre.storico.quando": "Quando qualcosa si comporta diversamente da ieri.",
  "settings.vuln.apre.storico.chi": "Chiunque possa vedere la configurazione.",
} satisfies Source;
