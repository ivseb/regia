// Vulnerabilità, passo 3: correzioni giudicate (pages/vulnerabilita/Correzioni.tsx e PoliticaCorrezioni.tsx,
// indicatori ed eventi in pages/Vulnerabilities.tsx; internal/modules/devsecops/fixes.go e fixview.go).
import type { Source } from "../types";

export default {
  // Eventi nella storia di una vulnerabilità.
  "vulnerabilita.evento.fix_attempt": "tentativo di correzione ricevuto",
  "vulnerabilita.evento.fix_decision": "correzione firmata o respinta",
  "vulnerabilita.evento.fix_withdrawn": "correzione ritirata",

  // La vista e l'elenco.
  "vulnerabilita.fx.titolo": "Correzioni",
  "vulnerabilita.fx.elenco": "Elenco delle correzioni",
  "vulnerabilita.fx.spiega":
    "Le correzioni proposte dal correttore del CI. Regia le giudica: verde passa da sola, giallo e rosso aspettano una firma, e il rilascio della nuova versione resta fermo finché manca. Se una correzione rompe qualcosa, si ritira.",
  "vulnerabilita.fx.filtro.titolo": "Stato delle correzioni",
  "vulnerabilita.fx.filtro.open": "In corso",
  "vulnerabilita.fx.filtro.pending": "Da firmare",
  "vulnerabilita.fx.filtro.withdrawn": "Ritirate",
  "vulnerabilita.fx.filtro.all": "Tutte",
  "vulnerabilita.fx.n_correzioni": { one: "{count} correzione", other: "{count} correzioni" },
  "vulnerabilita.fx.nessuna": "Nessuna correzione con questi filtri.",
  "vulnerabilita.fx.nessuna_da_firmare": "Nessuna correzione aspetta una firma.",
  "vulnerabilita.fx.corregge": { one: "corregge {count} vulnerabilità", other: "corregge {count} vulnerabilità" },
  "vulnerabilita.fx.corregge_cve": "corregge {cves}",

  // Verdetto.
  "vulnerabilita.fx.verdetto.etichetta": "Verdetto",
  "vulnerabilita.fx.verdetto.titolo": "Verdetto",
  "vulnerabilita.fx.verdetto.green": "verde",
  "vulnerabilita.fx.verdetto.yellow": "giallo",
  "vulnerabilita.fx.verdetto.red": "rosso",
  "vulnerabilita.fx.verdetto.nessun_motivo": "Niente da segnalare: la correzione rispetta la politica.",

  // Stato della correzione.
  "vulnerabilita.fx.stato.proposed": "proposta",
  "vulnerabilita.fx.stato.ready": "pronta",
  "vulnerabilita.fx.stato.merged": "unita al ramo principale",
  "vulnerabilita.fx.stato.released": "rilasciata",
  "vulnerabilita.fx.stato.failed": "non riuscita",
  "vulnerabilita.fx.stato.abandoned": "abbandonata",
  "vulnerabilita.fx.stato.withdrawn": "ritirata",

  // Strade (per la politica) e mosse di una libreria (nei dettagli tecnici).
  "vulnerabilita.fx.strada.update": "Aggiornamento",
  "vulnerabilita.fx.strada.major": "Nuova versione principale",
  "vulnerabilita.fx.strada.override": "Forzatura di una dipendenza indiretta",
  "vulnerabilita.fx.strada.none": "Nessuna libreria cambiata",
  "vulnerabilita.fx.mossa.lockfile": "aggiornata solo nel file dei lock",
  "vulnerabilita.fx.mossa.direct": "aggiornata direttamente",
  "vulnerabilita.fx.mossa.parent": "aggiornata la libreria che la usa",
  "vulnerabilita.fx.mossa.major": "nuova versione principale",
  "vulnerabilita.fx.mossa.override": "forzata (override)",
  "vulnerabilita.fx.mossa.base_image": "nuova immagine di base",
  "vulnerabilita.fx.mossa.os_packages": "pacchetti del sistema operativo",
  "vulnerabilita.fx.mossa.remove": "tolta",
  "vulnerabilita.fx.mossa.undeclared": "cambiata senza dirlo",

  // Firma.
  "vulnerabilita.fx.firma.pending": "da firmare da {who} ({done} di {needed})",
  "vulnerabilita.fx.firma.who.security": "chi fa sicurezza",
  "vulnerabilita.fx.firma.who.security_or_lead": "chi fa sicurezza o il responsabile dell'applicazione",
  "vulnerabilita.fx.firma.rejected": "respinta",
  "vulnerabilita.fx.firma.signed": "firmata",
  "vulnerabilita.fx.firma.none": "firma non necessaria",
  "vulnerabilita.fx.firma.titolo": "Firma {code}",
  "vulnerabilita.fx.firma.spiega":
    "Firmando dici che la correzione ({verdict}) può andare avanti: il rilascio della nuova versione non resta più fermo per questa correzione.",
  "vulnerabilita.fx.firma.nota": "Nota (facoltativa)",
  "vulnerabilita.fx.firma.conferma": "Firma",
  "vulnerabilita.fx.respingi.titolo": "Respingi {code}",
  "vulnerabilita.fx.respingi.spiega":
    "La correzione respinta non si rilascia: il rilascio della nuova versione resta fermo. Chi la rifà leggerà la tua nota.",
  "vulnerabilita.fx.respingi.perche": "Perché la respingi",
  "vulnerabilita.fx.respingi.conferma": "Respingi",
  "vulnerabilita.fx.chi_firma.red": "Una correzione rossa la firma chi fa sicurezza.",
  "vulnerabilita.fx.chi_firma.yellow":
    "Questa correzione la firma chi fa sicurezza o, se la politica lo prevede, il referente del team.",
  "vulnerabilita.fx.firme.titolo": "Firme",
  "vulnerabilita.fx.firme.firmata": "Firmata",
  "vulnerabilita.fx.firme.respinta": "Respinta",
  "vulnerabilita.fx.firme.da": "da {who}, {when}",
  "vulnerabilita.fx.firme.livello": "verdetto {level}",
  "vulnerabilita.fx.ritirata.da": "Ritirata da {who} il {day}",

  // Azioni ed esiti.
  "vulnerabilita.fx.azione.firma": "Firma",
  "vulnerabilita.fx.azione.respingi": "Respingi",
  "vulnerabilita.fx.azione.ritira": "Ritira",
  "vulnerabilita.fx.ritira.titolo": "Ritira {code}",
  "vulnerabilita.fx.ritira.spiega":
    "Ritira una correzione che ha rotto qualcosa o che non va più rilasciata. Il correttore non la rimette in gioco.",
  "vulnerabilita.fx.ritira.conta":
    "Conta tra le correzioni ritirate del cruscotto. Le vulnerabilità che correggeva non si chiudono per questo: se la produzione torna indietro, i report le riaprono da soli.",
  "vulnerabilita.fx.ritira.perche": "Cosa si è rotto",
  "vulnerabilita.fx.ritira.esempio": "Per esempio: dopo il rilascio il checkout non risponde.",
  "vulnerabilita.fx.ritira.conferma": "Ritira la correzione",
  "vulnerabilita.fx.esito.firmata": "{code} firmata.",
  "vulnerabilita.fx.esito.manca": {
    one: "{code}: firma registrata, ne manca ancora {count}.",
    other: "{code}: firma registrata, ne mancano ancora {count}.",
  },
  "vulnerabilita.fx.esito.respinta": "{code} respinta.",
  "vulnerabilita.fx.esito.ritirata": "{code} ritirata.",

  // Dettaglio.
  "vulnerabilita.fx.tempo.titolo": "Linea del tempo",
  "vulnerabilita.fx.tempo.da_fare": "Da fare:",
  "vulnerabilita.fx.vulnerabilita.titolo": "Vulnerabilità che corregge",
  "vulnerabilita.fx.vulnerabilita.nessuna": "Il correttore non ha indicato vulnerabilità.",
  "vulnerabilita.fx.vulnerabilita.non_trovate": "Nessuna tra quelle seguite da Regia: {cves}",

  // Dettagli tecnici.
  "vulnerabilita.fx.tecnici.titolo": "Dettagli tecnici",
  "vulnerabilita.fx.tecnici.ramo": "Ramo",
  "vulnerabilita.fx.tecnici.correttore": "Correttore",
  "vulnerabilita.fx.tecnici.proposta": "Proposta di modifica",
  "vulnerabilita.fx.tecnici.apri_proposta": "Apri la proposta",
  "vulnerabilita.fx.tecnici.riassunto": "Riassunto",
  "vulnerabilita.fx.tecnici.prove": "Prove automatiche",
  "vulnerabilita.fx.tecnici.non_misurate": "non misurate",
  "vulnerabilita.fx.tecnici.prima_dopo": "{before} prima, {after} dopo",
  "vulnerabilita.fx.tecnici.copertura": "Copertura delle prove",
  "vulnerabilita.fx.tecnici.non_misurata": "non misurata",
  "vulnerabilita.fx.tecnici.copertura_valori": "{before}% prima, {after}% dopo",
  "vulnerabilita.fx.tecnici.punti_persi": "{n} punti persi",
  "vulnerabilita.fx.tecnici.codice": "Codice dell'applicazione",
  "vulnerabilita.fx.tecnici.nessun_codice": "non toccato",
  "vulnerabilita.fx.tecnici.righe": {
    one: "{count} riga cambiata in {files} file",
    other: "{count} righe cambiate in {files} file",
  },
  "vulnerabilita.fx.tecnici.rimaste": "Vulnerabilità rimaste",
  "vulnerabilita.fx.tecnici.override": "Forzature rimaste",
  "vulnerabilita.fx.tecnici.librerie": "Librerie cambiate",
  "vulnerabilita.fx.tecnici.libreria": "Libreria",
  "vulnerabilita.fx.tecnici.da_a": "Versione",
  "vulnerabilita.fx.tecnici.strada": "Come",
  "vulnerabilita.fx.tecnici.strato": "Dove",
  "vulnerabilita.fx.tecnici.tramite": "tramite {parent}",
  "vulnerabilita.fx.tecnici.immagine": "immagine",
  "vulnerabilita.fx.tecnici.applicazione": "applicazione",
  "vulnerabilita.fx.tecnici.controlli": "Controlli del CI",
  "vulnerabilita.fx.tecnici.controllo": "Controllo",
  "vulnerabilita.fx.tecnici.prima": "Prima",
  "vulnerabilita.fx.tecnici.dopo": "Dopo",
  "vulnerabilita.fx.controllo.passed": "riuscito",
  "vulnerabilita.fx.controllo.failed": "fallito",
  "vulnerabilita.fx.controllo.skipped": "saltato",

  // Override da togliere.
  "vulnerabilita.fx.debito.titolo": "Override da togliere",
  "vulnerabilita.fx.debito.spiega":
    "Forzature di dipendenze indirette entrate nel ramo principale e non ancora tolte. Vanno tolte quando la libreria che le usa si aggiorna: il debito si chiude quando un resoconto del correttore dice che non ci sono più.",
  "vulnerabilita.fx.debito.n": { one: "{count} da togliere", other: "{count} da togliere" },
  "vulnerabilita.fx.debito.nessuno": "Nessun override da togliere.",
  "vulnerabilita.fx.debito.pacchetto": "Libreria forzata",
  "vulnerabilita.fx.debito.aperto_da": "Aperto da",
  "vulnerabilita.fx.debito.da_quanto": "Da quanto",
  "vulnerabilita.fx.debito.giorni": { one: "{count} giorno", other: "{count} giorni" },

  // Indicatori del cruscotto.

  // Politica (Configurazione › Vulnerabilità).
  "vulnerabilita.fx.politica.titolo": "Correzioni: quando serve una firma",
  "vulnerabilita.fx.politica.predefinita": "valori di partenza, non ancora salvati",
  "vulnerabilita.fx.politica.spiega":
    "Il correttore del CI manda il resoconto di ogni tentativo di correzione. Regia gli dà un verdetto: verde passa da solo, giallo e rosso aspettano una firma prima del rilascio. Il verdetto parte da questa tabella (come è stata corretta la libreria e quanto è critica l'applicazione) e sale se le soglie qui sotto non sono rispettate.",
  "vulnerabilita.fx.politica.tabella": "Verdetto di partenza per strada della correzione e criticità dell'applicazione",
  "vulnerabilita.fx.politica.strada_criticita": "Strada / criticità",
  "vulnerabilita.fx.politica.cella": "{strada}, criticità {criticita}",
  "vulnerabilita.fx.politica.update_hint": "la libreria passa a una versione compatibile",
  "vulnerabilita.fx.politica.major_hint": "la libreria cambia versione principale e può cambiare comportamento",
  "vulnerabilita.fx.politica.override_hint": "si impone una versione a una libreria usata da un'altra (override)",
  "vulnerabilita.fx.politica.legenda":
    "Verde: passa senza firma. Giallo: una firma. Rosso: la firma chi fa sicurezza. Le applicazioni senza criticità valgono come «media».",
  "vulnerabilita.fx.politica.copertura": "Copertura delle prove che si può perdere",
  "vulnerabilita.fx.politica.punti": "punti",
  "vulnerabilita.fx.politica.copertura_hint": "Oltre, la correzione diventa rossa.",
  "vulnerabilita.fx.politica.righe": "Codice dell'applicazione che si può cambiare restando verde",
  "vulnerabilita.fx.politica.righe_unita": "righe",
  "vulnerabilita.fx.politica.righe_hint": "Oltre, la correzione diventa almeno gialla.",
  "vulnerabilita.fx.politica.prove": "Chiedi le prove prima e dopo",
  "vulnerabilita.fx.politica.prove_hint":
    "Senza il numero di prove misurato prima e dopo la correzione, il verdetto è almeno giallo.",
  "vulnerabilita.fx.politica.due_firme": "Il rosso chiede due firme",
  "vulnerabilita.fx.politica.due_firme_hint": "Due persone diverse che fanno sicurezza.",
  "vulnerabilita.fx.politica.chi_firma": "Chi firma il giallo",
  "vulnerabilita.fx.politica.solo_sicurezza": "solo chi fa sicurezza",
  "vulnerabilita.fx.politica.anche_referente": "anche il referente del team che possiede l'applicazione",
  "vulnerabilita.fx.politica.rosso_sicurezza": "Il rosso lo firma sempre chi fa sicurezza.",
  "vulnerabilita.fx.politica.sola_lettura": "Solo chi configura DevSecOps può cambiare questa politica.",
  "vulnerabilita.fx.politica.salva": "Salva e rivaluta le correzioni in corso",
  "vulnerabilita.fx.politica.salvata": {
    one: "Salvata: {count} correzione rivalutata.",
    other: "Salvata: {count} correzioni rivalutate.",
  },
} satisfies Source;
