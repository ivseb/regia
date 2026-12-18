// Vulnerabilità: correzioni giudicate (pages/vulnerabilities/Fixes.tsx e FixPolicyEditor.tsx,
// indicatori ed eventi in pages/Vulnerabilities.tsx; internal/modules/devsecops/fixes.go e fixview.go).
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
  "vulnerabilities.fx.n_correzioni": { one: "{count} correzione", other: "{count} correzioni" },
  "vulnerabilities.fx.nessuna": "Nessuna correzione con questi filtri.",
  "vulnerabilities.fx.nessuna_da_firmare": "Nessuna correzione aspetta una firma.",
  "vulnerabilities.fx.corregge": { one: "corregge {count} vulnerabilità", other: "corregge {count} vulnerabilità" },
  "vulnerabilities.fx.corregge_cve": "corregge {cves}",

  // Verdetto.
  "vulnerabilities.fx.verdetto.etichetta": "Verdetto",
  "vulnerabilities.fx.verdetto.titolo": "Verdetto",
  "vulnerabilities.fx.verdetto.green": "verde",
  "vulnerabilities.fx.verdetto.yellow": "giallo",
  "vulnerabilities.fx.verdetto.red": "rosso",
  "vulnerabilities.fx.verdetto.nessun_motivo": "Niente da segnalare: la correzione rispetta la politica.",

  // Stato della correzione.
  "vulnerabilities.fx.stato.proposed": "proposta",
  "vulnerabilities.fx.stato.ready": "pronta",
  "vulnerabilities.fx.stato.merged": "unita al ramo principale",
  "vulnerabilities.fx.stato.released": "rilasciata",
  "vulnerabilities.fx.stato.failed": "non riuscita",
  "vulnerabilities.fx.stato.abandoned": "abbandonata",
  "vulnerabilities.fx.stato.withdrawn": "ritirata",

  // Strade (per la politica) e mosse di una libreria (nei dettagli tecnici).
  "vulnerabilities.fx.strada.update": "Aggiornamento",
  "vulnerabilities.fx.strada.major": "Nuova versione principale",
  "vulnerabilities.fx.strada.override": "Forzatura di una dipendenza indiretta",
  "vulnerabilities.fx.strada.none": "Nessuna libreria cambiata",
  "vulnerabilities.fx.mossa.lockfile": "aggiornata solo nel file dei lock",
  "vulnerabilities.fx.mossa.direct": "aggiornata direttamente",
  "vulnerabilities.fx.mossa.parent": "aggiornata la libreria che la usa",
  "vulnerabilities.fx.mossa.major": "nuova versione principale",
  "vulnerabilities.fx.mossa.override": "forzata (override)",
  "vulnerabilities.fx.mossa.base_image": "nuova immagine di base",
  "vulnerabilities.fx.mossa.os_packages": "pacchetti del sistema operativo",
  "vulnerabilities.fx.mossa.remove": "tolta",
  "vulnerabilities.fx.mossa.undeclared": "cambiata senza dirlo",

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
  "vulnerabilities.fx.respingi.titolo": "Respingi {code}",
  "vulnerabilities.fx.respingi.spiega":
    "La correzione respinta non si rilascia: il rilascio della nuova versione resta fermo. Chi la rifà leggerà la tua nota.",
  "vulnerabilities.fx.respingi.perche": "Perché la respingi",
  "vulnerabilities.fx.respingi.conferma": "Respingi",
  "vulnerabilities.fx.chi_firma.red": "Una correzione rossa la firma chi fa sicurezza.",
  "vulnerabilities.fx.chi_firma.yellow":
    "Questa correzione la firma chi fa sicurezza o, se la politica lo prevede, il referente del team.",
  "vulnerabilities.fx.firme.titolo": "Firme",
  "vulnerabilities.fx.firme.firmata": "Firmata",
  "vulnerabilities.fx.firme.respinta": "Respinta",
  "vulnerabilities.fx.firme.da": "da {who}, {when}",
  "vulnerabilities.fx.firme.livello": "verdetto {level}",
  "vulnerabilities.fx.ritirata.da": "Ritirata da {who} il {day}",

  // Azioni ed esiti.
  "vulnerabilities.fx.azione.firma": "Firma",
  "vulnerabilities.fx.azione.respingi": "Respingi",
  "vulnerabilities.fx.azione.ritira": "Ritira",
  "vulnerabilities.fx.ritira.titolo": "Ritira {code}",
  "vulnerabilities.fx.ritira.spiega":
    "Ritira una correzione che ha rotto qualcosa o che non va più rilasciata. Il correttore non la rimette in gioco.",
  "vulnerabilities.fx.ritira.conta":
    "Conta tra le correzioni ritirate del cruscotto. Le vulnerabilità che correggeva non si chiudono per questo: se la produzione torna indietro, i report le riaprono da soli.",
  "vulnerabilities.fx.ritira.perche": "Cosa si è rotto",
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
  "vulnerabilities.fx.vulnerabilita.non_trovate": "Nessuna tra quelle seguite da Regia: {cves}",

  // Dettagli tecnici.
  "vulnerabilities.fx.tecnici.titolo": "Dettagli tecnici",
  "vulnerabilities.fx.tecnici.ramo": "Ramo",
  "vulnerabilities.fx.tecnici.correttore": "Correttore",
  "vulnerabilities.fx.tecnici.proposta": "Proposta di modifica",
  "vulnerabilities.fx.tecnici.apri_proposta": "Apri la proposta",
  "vulnerabilities.fx.tecnici.riassunto": "Riassunto",
  "vulnerabilities.fx.tecnici.prove": "Prove automatiche",
  "vulnerabilities.fx.tecnici.non_misurate": "non misurate",
  "vulnerabilities.fx.tecnici.prima_dopo": "{before} prima, {after} dopo",
  "vulnerabilities.fx.tecnici.copertura": "Copertura delle prove",
  "vulnerabilities.fx.tecnici.non_misurata": "non misurata",
  "vulnerabilities.fx.tecnici.copertura_valori": "{before}% prima, {after}% dopo",
  "vulnerabilities.fx.tecnici.punti_persi": "{n} punti persi",
  "vulnerabilities.fx.tecnici.codice": "Codice dell'applicazione",
  "vulnerabilities.fx.tecnici.nessun_codice": "non toccato",
  "vulnerabilities.fx.tecnici.righe": {
    one: "{count} riga cambiata in {files} file",
    other: "{count} righe cambiate in {files} file",
  },
  "vulnerabilities.fx.tecnici.rimaste": "Vulnerabilità rimaste",
  "vulnerabilities.fx.tecnici.override": "Forzature rimaste",
  "vulnerabilities.fx.tecnici.librerie": "Librerie cambiate",
  "vulnerabilities.fx.tecnici.libreria": "Libreria",
  "vulnerabilities.fx.tecnici.da_a": "Versione",
  "vulnerabilities.fx.tecnici.strada": "Come",
  "vulnerabilities.fx.tecnici.strato": "Dove",
  "vulnerabilities.fx.tecnici.tramite": "tramite {parent}",
  "vulnerabilities.fx.tecnici.immagine": "immagine",
  "vulnerabilities.fx.tecnici.applicazione": "applicazione",
  "vulnerabilities.fx.tecnici.controlli": "Controlli del CI",
  "vulnerabilities.fx.tecnici.controllo": "Controllo",
  "vulnerabilities.fx.tecnici.prima": "Prima",
  "vulnerabilities.fx.tecnici.dopo": "Dopo",
  "vulnerabilities.fx.controllo.passed": "riuscito",
  "vulnerabilities.fx.controllo.failed": "fallito",
  "vulnerabilities.fx.controllo.skipped": "saltato",

  // Override da togliere.
  "vulnerabilities.fx.debito.titolo": "Override da togliere",
  "vulnerabilities.fx.debito.spiega":
    "Forzature di dipendenze indirette entrate nel ramo principale e non ancora tolte. Vanno tolte quando la libreria che le usa si aggiorna: il debito si chiude quando un resoconto del correttore dice che non ci sono più.",
  "vulnerabilities.fx.debito.n": { one: "{count} da togliere", other: "{count} da togliere" },
  "vulnerabilities.fx.debito.nessuno": "Nessun override da togliere.",
  "vulnerabilities.fx.debito.pacchetto": "Libreria forzata",
  "vulnerabilities.fx.debito.aperto_da": "Aperto da",
  "vulnerabilities.fx.debito.da_quanto": "Da quanto",
  "vulnerabilities.fx.debito.giorni": { one: "{count} giorno", other: "{count} giorni" },

  // Indicatori del cruscotto.

  // Politica (Configurazione › Vulnerabilità).
  "vulnerabilities.fx.politica.titolo": "Correzioni: quando serve una firma",
  "vulnerabilities.fx.politica.predefinita": "valori di partenza, non ancora salvati",
  "vulnerabilities.fx.politica.spiega":
    "Il correttore del CI manda il resoconto di ogni tentativo di correzione. Regia gli dà un verdetto: verde passa da solo, giallo e rosso aspettano una firma prima del rilascio. Il verdetto parte da questa tabella (come è stata corretta la libreria e quanto è critica l'applicazione) e sale se le soglie qui sotto non sono rispettate.",
  "vulnerabilities.fx.politica.tabella":
    "Verdetto di partenza per strada della correzione e criticità dell'applicazione",
  "vulnerabilities.fx.politica.strada_criticita": "Strada / criticità",
  "vulnerabilities.fx.politica.cella": "{strada}, criticità {criticita}",
  "vulnerabilities.fx.politica.update_hint": "la libreria passa a una versione compatibile",
  "vulnerabilities.fx.politica.major_hint": "la libreria cambia versione principale e può cambiare comportamento",
  "vulnerabilities.fx.politica.override_hint": "si impone una versione a una libreria usata da un'altra (override)",
  "vulnerabilities.fx.politica.legenda":
    "Verde: passa senza firma. Giallo: una firma. Rosso: la firma chi fa sicurezza. Le applicazioni senza criticità valgono come «media».",
  "vulnerabilities.fx.politica.copertura": "Copertura delle prove che si può perdere",
  "vulnerabilities.fx.politica.punti": "punti",
  "vulnerabilities.fx.politica.copertura_hint": "Oltre, la correzione diventa rossa.",
  "vulnerabilities.fx.politica.righe": "Codice dell'applicazione che si può cambiare restando verde",
  "vulnerabilities.fx.politica.righe_unita": "righe",
  "vulnerabilities.fx.politica.righe_hint": "Oltre, la correzione diventa almeno gialla.",
  "vulnerabilities.fx.politica.prove": "Chiedi le prove prima e dopo",
  "vulnerabilities.fx.politica.prove_hint":
    "Senza il numero di prove misurato prima e dopo la correzione, il verdetto è almeno giallo.",
  "vulnerabilities.fx.politica.due_firme": "Il rosso chiede due firme",
  "vulnerabilities.fx.politica.due_firme_hint": "Due persone diverse che fanno sicurezza.",
  "vulnerabilities.fx.politica.chi_firma": "Chi firma il giallo",
  "vulnerabilities.fx.politica.solo_sicurezza": "solo chi fa sicurezza",
  "vulnerabilities.fx.politica.anche_referente": "anche il referente del team che possiede l'applicazione",
  "vulnerabilities.fx.politica.rosso_sicurezza": "Il rosso lo firma sempre chi fa sicurezza.",
  "vulnerabilities.fx.politica.sola_lettura": "Solo chi configura DevSecOps può cambiare questa politica.",
  "vulnerabilities.fx.politica.salva": "Salva e rivaluta le correzioni in corso",
  "vulnerabilities.fx.politica.salvata": {
    one: "Salvata: {count} correzione rivalutata.",
    other: "Salvata: {count} correzioni rivalutate.",
  },
} satisfies Source;
