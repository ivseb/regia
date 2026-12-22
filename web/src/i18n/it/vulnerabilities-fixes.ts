// Vulnerabilità: correzioni giudicate (pages/vulnerabilities/Fixes.tsx e FixPolicyEditor.tsx,
// indicatori ed eventi in pages/vulnerabilities/Vulnerabilities.tsx; internal/modules/devsecops/metrics/fixes.go e remedy/fixview.go).
import type { Source } from "../types";

export default {
  // Eventi nella storia di una vulnerabilità.
  "vulnerabilities.evento.fix_attempt": "tentativo di correzione ricevuto",
  "vulnerabilities.evento.fix_decision": "correzione firmata o respinta",
  "vulnerabilities.evento.fix_withdrawn": "correzione ritirata",

  // La vista e l'elenco.
  "vulnerabilities.fx.titolo": "Correzioni",
  "vulnerabilities.fx.elenco": "Elenco delle correzioni",
  "vulnerabilities.fx.spiega":
    "Le correzioni proposte dal correttore del CI. Regia le giudica: verde passa da sola, giallo e rosso aspettano una firma, e il rilascio della nuova versione resta fermo finché manca. Se una correzione rompe qualcosa, si ritira.",
  "vulnerabilities.fx.filtro.titolo": "Stato delle correzioni",
  "vulnerabilities.fx.filtro.open": "In corso",
  "vulnerabilities.fx.filtro.pending": "Da firmare",
  "vulnerabilities.fx.filtro.withdrawn": "Ritirate",
  "vulnerabilities.fx.filtro.all": "Tutte",
  "vulnerabilities.fx.n_fixes": { one: "{count} correzione", other: "{count} correzioni" },
  "vulnerabilities.fx.nessuna": "Nessuna correzione con questi filtri.",
  "vulnerabilities.fx.none_to_sign": "Nessuna correzione aspetta una firma.",
  "vulnerabilities.fx.corregge": { one: "corregge {count} vulnerabilità", other: "corregge {count} vulnerabilità" },
  "vulnerabilities.fx.fixes_cve": "corregge {cves}",

  // Verdetto.
  "vulnerabilities.fx.verdetto.etichetta": "Verdetto",
  "vulnerabilities.fx.verdetto.titolo": "Verdetto",
  "vulnerabilities.fx.verdetto.green": "verde",
  "vulnerabilities.fx.verdetto.yellow": "giallo",
  "vulnerabilities.fx.verdetto.red": "rosso",
  "vulnerabilities.fx.verdetto.no_reason": "Niente da segnalare: la correzione rispetta la politica.",

  // Stato della correzione.
  "vulnerabilities.fx.stato.proposed": "proposta",
  "vulnerabilities.fx.stato.ready": "pronta",
  "vulnerabilities.fx.stato.merged": "unita al ramo principale",
  "vulnerabilities.fx.stato.released": "rilasciata",
  "vulnerabilities.fx.stato.failed": "non riuscita",
  "vulnerabilities.fx.stato.abandoned": "abbandonata",
  "vulnerabilities.fx.stato.withdrawn": "ritirata",

  // Strade (per la politica) e mosse di una libreria (nei dettagli tecnici).
  "vulnerabilities.fx.route.update": "Aggiornamento",
  "vulnerabilities.fx.route.major": "Nuova versione principale",
  "vulnerabilities.fx.route.override": "Forzatura di una dipendenza indiretta",
  "vulnerabilities.fx.route.none": "Nessuna libreria cambiata",
  "vulnerabilities.fx.move.lockfile": "aggiornata solo nel file dei lock",
  "vulnerabilities.fx.move.direct": "aggiornata direttamente",
  "vulnerabilities.fx.move.parent": "aggiornata la libreria che la usa",
  "vulnerabilities.fx.move.major": "nuova versione principale",
  "vulnerabilities.fx.move.override": "forzata (override)",
  "vulnerabilities.fx.move.base_image": "nuova immagine di base",
  "vulnerabilities.fx.move.os_packages": "pacchetti del sistema operativo",
  "vulnerabilities.fx.move.remove": "tolta",
  "vulnerabilities.fx.move.undeclared": "cambiata senza dirlo",

  // Firma.
  "vulnerabilities.fx.firma.pending": "da firmare da {who} ({done} di {needed})",
  "vulnerabilities.fx.firma.who.security": "chi fa sicurezza",
  "vulnerabilities.fx.firma.who.security_or_lead": "chi fa sicurezza o il responsabile dell'applicazione",
  "vulnerabilities.fx.firma.rejected": "respinta",
  "vulnerabilities.fx.firma.signed": "firmata",
  "vulnerabilities.fx.firma.none": "firma non necessaria",
  "vulnerabilities.fx.firma.titolo": "Firma {code}",
  "vulnerabilities.fx.firma.spiega":
    "Firmando dici che la correzione ({verdict}) può andare avanti: il rilascio della nuova versione non resta più fermo per questa correzione.",
  "vulnerabilities.fx.firma.nota": "Nota (facoltativa)",
  "vulnerabilities.fx.firma.conferma": "Firma",
  "vulnerabilities.fx.reject.titolo": "Respingi {code}",
  "vulnerabilities.fx.reject.spiega":
    "La correzione respinta non si rilascia: il rilascio della nuova versione resta fermo. Chi la rifà leggerà la tua nota.",
  "vulnerabilities.fx.reject.why": "Perché la respingi",
  "vulnerabilities.fx.reject.conferma": "Respingi",
  "vulnerabilities.fx.who_signs.red": "Una correzione rossa la firma chi fa sicurezza.",
  "vulnerabilities.fx.who_signs.yellow":
    "Questa correzione la firma chi fa sicurezza o, se la politica lo prevede, il referente del team.",
  "vulnerabilities.fx.signatures.titolo": "Firme",
  "vulnerabilities.fx.signatures.firmata": "Firmata",
  "vulnerabilities.fx.signatures.respinta": "Respinta",
  "vulnerabilities.fx.signatures.da": "da {who}, {when}",
  "vulnerabilities.fx.signatures.livello": "verdetto {level}",
  "vulnerabilities.fx.ritirata.da": "Ritirata da {who} il {day}",

  // Azioni ed esiti.
  "vulnerabilities.fx.azione.firma": "Firma",
  "vulnerabilities.fx.azione.reject": "Respingi",
  "vulnerabilities.fx.azione.ritira": "Ritira",
  "vulnerabilities.fx.ritira.titolo": "Ritira {code}",
  "vulnerabilities.fx.ritira.spiega":
    "Ritira una correzione che ha rotto qualcosa o che non va più rilasciata. Il correttore non la rimette in gioco.",
  "vulnerabilities.fx.ritira.counts":
    "Conta tra le correzioni ritirate del cruscotto. Le vulnerabilità che correggeva non si chiudono per questo: se la produzione torna indietro, i report le riaprono da soli.",
  "vulnerabilities.fx.ritira.why": "Cosa si è rotto",
  "vulnerabilities.fx.ritira.esempio": "Per esempio: dopo il rilascio il checkout non risponde.",
  "vulnerabilities.fx.ritira.conferma": "Ritira la correzione",
  "vulnerabilities.fx.esito.firmata": "{code} firmata.",
  "vulnerabilities.fx.esito.manca": {
    one: "{code}: firma registrata, ne manca ancora {count}.",
    other: "{code}: firma registrata, ne mancano ancora {count}.",
  },
  "vulnerabilities.fx.esito.respinta": "{code} respinta.",
  "vulnerabilities.fx.esito.ritirata": "{code} ritirata.",

  // Dettaglio.
  "vulnerabilities.fx.tempo.titolo": "Linea del tempo",
  "vulnerabilities.fx.tempo.da_fare": "Da fare:",
  "vulnerabilities.fx.vulnerabilita.titolo": "Vulnerabilità che corregge",
  "vulnerabilities.fx.vulnerabilita.nessuna": "Il correttore non ha indicato vulnerabilità.",
  "vulnerabilities.fx.vulnerabilita.not_found": "Nessuna tra quelle seguite da Regia: {cves}",

  // Dettagli tecnici.
  "vulnerabilities.fx.technical.titolo": "Dettagli tecnici",
  "vulnerabilities.fx.technical.ramo": "Ramo",
  "vulnerabilities.fx.technical.correttore": "Correttore",
  "vulnerabilities.fx.technical.proposta": "Proposta di modifica",
  "vulnerabilities.fx.technical.open_proposal": "Apri la proposta",
  "vulnerabilities.fx.technical.summary": "Riassunto",
  "vulnerabilities.fx.technical.prove": "Prove automatiche",
  "vulnerabilities.fx.technical.non_misurate": "non misurate",
  "vulnerabilities.fx.technical.before_after": "{before} prima, {after} dopo",
  "vulnerabilities.fx.technical.copertura": "Copertura delle prove",
  "vulnerabilities.fx.technical.non_misurata": "non misurata",
  "vulnerabilities.fx.technical.coverage_values": "{before}% prima, {after}% dopo",
  "vulnerabilities.fx.technical.points_lost": "{n} punti persi",
  "vulnerabilities.fx.technical.codice": "Codice dell'applicazione",
  "vulnerabilities.fx.technical.no_code": "non toccato",
  "vulnerabilities.fx.technical.righe": {
    one: "{count} riga cambiata in {files} file",
    other: "{count} righe cambiate in {files} file",
  },
  "vulnerabilities.fx.technical.rimaste": "Vulnerabilità rimaste",
  "vulnerabilities.fx.technical.override": "Forzature rimaste",
  "vulnerabilities.fx.technical.libraries": "Librerie cambiate",
  "vulnerabilities.fx.technical.libreria": "Libreria",
  "vulnerabilities.fx.technical.da_a": "Versione",
  "vulnerabilities.fx.technical.route": "Come",
  "vulnerabilities.fx.technical.layer": "Dove",
  "vulnerabilities.fx.technical.via": "tramite {parent}",
  "vulnerabilities.fx.technical.immagine": "immagine",
  "vulnerabilities.fx.technical.applicazione": "applicazione",
  "vulnerabilities.fx.technical.controlli": "Controlli del CI",
  "vulnerabilities.fx.technical.controllo": "Controllo",
  "vulnerabilities.fx.technical.prima": "Prima",
  "vulnerabilities.fx.technical.dopo": "Dopo",
  "vulnerabilities.fx.controllo.passed": "riuscito",
  "vulnerabilities.fx.controllo.failed": "fallito",
  "vulnerabilities.fx.controllo.skipped": "saltato",

  // Override da togliere.
  "vulnerabilities.fx.debt.titolo": "Override da togliere",
  "vulnerabilities.fx.debt.spiega":
    "Forzature di dipendenze indirette entrate nel ramo principale e non ancora tolte. Vanno tolte quando la libreria che le usa si aggiorna: il debito si chiude quando un resoconto del correttore dice che non ci sono più.",
  "vulnerabilities.fx.debt.n": { one: "{count} da togliere", other: "{count} da togliere" },
  "vulnerabilities.fx.debt.nessuno": "Nessun override da togliere.",
  "vulnerabilities.fx.debt.package": "Libreria forzata",
  "vulnerabilities.fx.debt.opened_by": "Aperto da",
  "vulnerabilities.fx.debt.since_when": "Da quanto",
  "vulnerabilities.fx.debt.giorni": { one: "{count} giorno", other: "{count} giorni" },

  // Indicatori del cruscotto.

  // Politica (Configurazione › Vulnerabilità).
  "vulnerabilities.fx.politica.titolo": "Correzioni: quando serve una firma",
  "vulnerabilities.fx.politica.default": "valori di partenza, non ancora salvati",
  "vulnerabilities.fx.politica.spiega":
    "Il correttore del CI manda il resoconto di ogni tentativo di correzione. Regia gli dà un verdetto: verde passa da solo, giallo e rosso aspettano una firma prima del rilascio. Il verdetto parte da questa tabella (come è stata corretta la libreria e quanto è critica l'applicazione) e sale se le soglie qui sotto non sono rispettate.",
  "vulnerabilities.fx.politica.tabella":
    "Verdetto di partenza per strada della correzione e criticità dell'applicazione",
  "vulnerabilities.fx.politica.route_criticality": "Strada / criticità",
  "vulnerabilities.fx.politica.cella": "{strada}, criticità {criticita}",
  "vulnerabilities.fx.politica.update_hint": "la libreria passa a una versione compatibile",
  "vulnerabilities.fx.politica.major_hint": "la libreria cambia versione principale e può cambiare comportamento",
  "vulnerabilities.fx.politica.override_hint": "si impone una versione a una libreria usata da un'altra (override)",
  "vulnerabilities.fx.politica.legenda":
    "Verde: passa senza firma. Giallo: una firma. Rosso: la firma chi fa sicurezza. Le applicazioni senza criticità valgono come «media».",
  "vulnerabilities.fx.politica.copertura": "Copertura delle prove che si può perdere",
  "vulnerabilities.fx.politica.punti": "punti",
  "vulnerabilities.fx.politica.coverage_hint": "Oltre, la correzione diventa rossa.",
  "vulnerabilities.fx.politica.righe": "Codice dell'applicazione che si può cambiare restando verde",
  "vulnerabilities.fx.politica.rows_merged": "righe",
  "vulnerabilities.fx.politica.rows_hint": "Oltre, la correzione diventa almeno gialla.",
  "vulnerabilities.fx.politica.prove": "Chiedi le prove prima e dopo",
  "vulnerabilities.fx.politica.prove_hint":
    "Senza il numero di prove misurato prima e dopo la correzione, il verdetto è almeno giallo.",
  "vulnerabilities.fx.politica.two_signatures": "Il rosso chiede due firme",
  "vulnerabilities.fx.politica.two_signatures_hint": "Due persone diverse che fanno sicurezza.",
  "vulnerabilities.fx.politica.who_signs": "Chi firma il giallo",
  "vulnerabilities.fx.politica.only_security": "solo chi fa sicurezza",
  "vulnerabilities.fx.politica.also_contact": "anche il referente del team che possiede l'applicazione",
  "vulnerabilities.fx.politica.red_security": "Il rosso lo firma sempre chi fa sicurezza.",
  "vulnerabilities.fx.politica.read_only": "Solo chi configura DevSecOps può cambiare questa politica.",
  "vulnerabilities.fx.politica.salva": "Salva e rivaluta le correzioni in corso",
  "vulnerabilities.fx.politica.salvata": {
    one: "Salvata: {count} correzione rivalutata.",
    other: "Salvata: {count} correzioni rivalutate.",
  },
} satisfies Source;
