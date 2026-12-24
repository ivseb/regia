// Configurazione → Vulnerabilità divisa in schede (pages/vulnerabilities/VulnerabilityConfig.tsx): nomi delle
// schede, la riga «a che punto sei» in cima e l'apertura di ogni scheda (a cosa serve, quando
// toccarla, chi la tocca), scritte per chi non è del mestiere.
import type { Source } from "../types";

export default {
  "settings.vuln.schede.titolo": "Parti della configurazione",
  "settings.vuln.schede.intro":
    "Qui decidi come Regia tratta le vulnerabilità: entro quando vanno corrette, chi approva le eccezioni, come si preparano le correzioni, cosa può avviare nel CI e come si aggiornano le dipendenze. Ogni scheda è una parte a sé: si salva da sola e non serve farle tutte insieme.",
  "settings.vuln.scheda.deadlines": "Scadenze",
  "settings.vuln.scheda.exceptions": "Eccezioni",
  "settings.vuln.scheda.fixes": "Correzioni",
  "settings.vuln.scheda.actions": "Azioni nel CI",
  "settings.vuln.scheda.renovate": "Renovate",
  "settings.vuln.scheda.history": "Storico",

  "settings.vuln.punto.titolo": "A che punto sei",
  "settings.vuln.punto.default_deadlines": "valori di partenza, non ancora salvati",
  "settings.vuln.punto.deadlines_ok": "scelte e salvate",
  "settings.vuln.punto.default_fixes": "politica predefinita",
  "settings.vuln.punto.fixes_ok": "politica scelta",
  "settings.vuln.punto.renovate_default": "politica predefinita",
  "settings.vuln.punto.renovate_ok": "politica scelta",
  "settings.vuln.punto.action_missing": "«{azione}» manca",
  "settings.vuln.punto.action_status": "«{azione}» {stato}",
  "settings.vuln.punto.vai": "Apri",

  "settings.vuln.apre.cosa": "A cosa serve",
  "settings.vuln.apre.quando": "Quando toccarla",
  "settings.vuln.apre.chi": "Chi la tocca",
  "settings.vuln.apre.deadlines.cosa":
    "Dice entro quanti giorni va corretta una vulnerabilità, secondo quanto è grave e quanto conta l'applicazione, e chi viene avvisato quando la scadenza si avvicina o passa.",
  "settings.vuln.apre.deadlines.quando":
    "All'inizio, per fissare le regole; poi solo se cambia la politica di sicurezza. Prima di salvare vedi quante vulnerabilità di oggi scadrebbero.",
  "settings.vuln.apre.deadlines.chi": "Chi amministra DevSecOps.",
  "settings.vuln.apre.exceptions.cosa":
    "Un'eccezione è la decisione di non correggere (per ora) una vulnerabilità. Qui scegli chi deve approvarla, anche diversamente secondo la gravità.",
  "settings.vuln.apre.exceptions.quando":
    "Una volta, quando decidete chi si prende la responsabilità dei rischi accettati.",
  "settings.vuln.apre.exceptions.chi": "Chi amministra DevSecOps, d'accordo con la sicurezza.",
  "settings.vuln.apre.fixes.cosa":
    "Una correzione può aggiornare solo il lockfile, salire di versione o forzare un pacchetto. Qui dici quali strade sono ammesse da sole e quali vanno giudicate, secondo l'applicazione.",
  "settings.vuln.apre.fixes.quando":
    "Quando le prime correzioni arrivano e volete decidere quanto lasciare fare in automatico.",
  "settings.vuln.apre.fixes.chi": "La sicurezza.",
  "settings.vuln.apre.actions.cosa":
    "Regia può avviare due lavori nel CI, mai in produzione: «Rilancia l'analisi» (rifà SBOM e scansione di un servizio) e «Prepara la correzione» (apre una proposta di correzione). Qui dici quale workflow usare e approvi il suo contenuto: se il file cambia, l'azione si ferma finché non lo riapprovi.",
  "settings.vuln.apre.actions.quando":
    "Quando vuoi che i team possano rilanciare l'analisi o farsi preparare la correzione da Regia; e ogni volta che un file del workflow cambia.",
  "settings.vuln.apre.actions.chi":
    "La sicurezza approva i file; chi amministra l'integrazione fornisce la credenziale di avvio.",
  "settings.vuln.apre.renovate.cosa":
    "Renovate e Dependabot aprono da soli le pull request che aggiornano le dipendenze. Qui decidi quanto aspettare prima di proporre una versione nuova e cosa si può unire da solo, secondo la criticità; Regia genera il file di Renovate per ogni repository.",
  "settings.vuln.apre.renovate.quando":
    "Quando cominciate a usare Renovate, o se gli aggiornamenti automatici sono troppi o troppo pochi.",
  "settings.vuln.apre.renovate.chi": "La sicurezza, sentiti i team.",
  "settings.vuln.apre.history.cosa":
    "Le ultime modifiche a questa configurazione: chi, quando, cosa. Da qui si può anche tornare a valori di prima.",
  "settings.vuln.apre.history.quando": "Quando qualcosa si comporta diversamente da ieri.",
  "settings.vuln.apre.history.chi": "Chiunque possa vedere la configurazione.",
  "settings.vuln.level.title": "Quanto essere severi",
  "settings.vuln.level.strict": "Prudente",
  "settings.vuln.level.strictText": "Tempi stretti, e una seconda persona per i problemi gravi e critici.",
  "settings.vuln.level.balanced": "Equilibrato",
  "settings.vuln.level.balancedText": "Tempi ragionevoli, e una seconda persona per i soli problemi critici.",
  "settings.vuln.level.basic": "Essenziale",
  "settings.vuln.level.basicText": "Tempi larghi, basta una persona. Per cominciare.",
  "settings.vuln.level.hint":
    "Scegliendo un livello cambiano i giorni e le regole qui sotto. Niente vale finché non salvi.",
  "settings.vuln.level.custom":
    "Le regole di adesso sono su misura. Scegliendo un livello si sostituiscono; niente vale finché non salvi.",
  "settings.vuln.exploited.label": "Problemi già usati in attacchi: correggere entro",
  "settings.vuln.exploited.hint":
    "Da quando si sa. Vuoto: valgono i giorni della tabella. Se la tabella dà una data più vicina, vale quella.",
  "settings.vuln.secret.label": "Segreti ancora validi nel codice: revocare entro",
  "settings.vuln.secret.hint": "Da quando si sa che funzionano. Vuoto: valgono i giorni della tabella.",
  "settings.vuln.secret.waiver": "Un segreto ancora valido si può accettare come rischio",
  "settings.vuln.secret.waiverHint":
    "Spento: nessuno può chiedere un'eccezione finché il segreto funziona, va revocato.",
  "settings.vuln.lists.label": "Regia controlla da sola quali problemi sono usati in attacchi reali",
  "settings.vuln.lists.hint":
    "Legge più volte al giorno gli elenchi pubblici dei problemi usati in attacchi e di quelli che rischiano di diventarlo. Se uno riguarda le vostre applicazioni lo mette in cima e avvisa chi ne risponde. Scarica gli elenchi interi: fuori non esce niente su di voi.",
  "settings.vuln.lists.first": "La prima lettura parte fra pochi minuti.",
  "settings.vuln.lists.read": "Ultima lettura {date}: {entries} problemi nell'elenco.",
  "settings.vuln.lists.problem.network": "L'elenco non si raggiunge: la rete di Regia non arriva al sito.",
  "settings.vuln.lists.problem.answer": "Il sito dell'elenco non ha risposto come doveva.",
  "settings.vuln.lists.problem.content": "L'elenco è arrivato incompleto o rovinato, quindi non l'abbiamo usato.",
  "settings.vuln.lists.retry": "Regia riprova ogni ora.",
  "settings.vuln.second.label": "Dire che un problema non conta",
  "settings.vuln.second.off": "Basta una persona",
  "settings.vuln.second.critical": "Serve una seconda persona per i problemi critici",
  "settings.vuln.second.high": "Serve una seconda persona per i problemi critici e alti",
  "settings.vuln.second.hint":
    "Vale per «non ci riguarda» e «falso positivo», e per tutti i problemi già usati in attacchi. Finché manca la conferma il problema resta aperto. Vale per ciò che si dichiara da quando salvi.",
} satisfies Source;
