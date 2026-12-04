// Il flusso di correzione delle vulnerabilità (pages/vulnerabilita/Rimedi.tsx, Avviso.tsx;
// internal/modules/devsecops/remedies.go): l'avviso, i rimedi raggruppati, la scheda d'impatto.
import type { Source } from "../types";

export default {
  "rimedi.avviso.leggi": "Leggi l'avviso",
  "rimedi.avviso.leggi_n": "Avviso {n}",
  "rimedi.avviso.senza_descrizione": "Lo scanner non ha riportato una descrizione: l'avviso originale dice di cosa si tratta.",

  // Il pulsante «Prepara la correzione» spento: perché e dove si sblocca.
  "rimedi.op.spento.none": "Azione non ancora approvata per questa applicazione: nessuna azione configurata per il suo servizio.",
  "rimedi.op.sblocca.prepara": "Vai in «Prepara le vulnerabilità»",
  "rimedi.op.sblocca.azioni": "Vai alle azioni consentite",
  // Raggruppare l'elenco «Da correggere» per rimedio (pages/vulnerabilita/Rimedi.tsx).
  "rimedi.raggruppa.titolo": "Raggruppa",
  "rimedi.raggruppa.per_vulnerabilita": "Per vulnerabilità",
  "rimedi.raggruppa.per_rimedio": "Per rimedio",
  "rimedi.titolo": "Cosa correggere",
  "rimedi.spiega": "Le vulnerabilità da correggere raggruppate per l'intervento che le chiude: un solo intervento può chiuderne molte. Un'immagine si ricostruisce, una libreria si porta alla versione più bassa che chiude tutte le sue vulnerabilità, il resto va deciso.",
  "rimedi.nessuno": "Nessun intervento da fare con questi filtri.",
  "rimedi.riepilogo": { zero: "Nessun intervento risolutivo.", one: "{count} intervento chiude {chiuse} vulnerabilità.", other: "{count} interventi chiudono {chiuse} vulnerabilità." },
  "rimedi.riepilogo_da_decidere": { one: "{count} non ha una correzione disponibile e va decisa.", other: "{count} non hanno una correzione disponibile e vanno decise." },
  "rimedi.troncato": "Ci sono più vulnerabilità di quante se ne leggono qui: restringi i filtri per vederle tutte.",
  "rimedi.tipo.image": "Ricostruisci l'immagine di base",
  "rimedi.tipo.library": "Aggiorna {pkg}",
  "rimedi.tipo.no_fix": "Nessuna correzione per {pkg}",
  "rimedi.tipo.no_fix_immagine": "Nessuna correzione per i pacchetti di sistema",
  "rimedi.sotto.image": { one: "{count} pacchetto di sistema, corretto nelle versioni più recenti dell'immagine", other: "{count} pacchetti di sistema, corretti nelle versioni più recenti dell'immagine" },
  "rimedi.sotto.library": "da {da} a {a}",
  "rimedi.sotto.library_senza": "fino a {a}",
  "rimedi.sotto.no_fix": "Va deciso: eccezione o mitigazione",
  "rimedi.salto.patch": "Salto di patch",
  "rimedi.salto.minor": "Salto minor",
  "rimedi.salto.major": "Salto MAJOR: può rompere la compatibilità",
  "rimedi.salto.unknown": "Salto non classificabile",
  "rimedi.chiude": { one: "Chiude {count} vulnerabilità", other: "Un solo intervento chiude {count} vulnerabilità" },
  "rimedi.chiude.no_fix": { one: "{count} vulnerabilità senza correzione", other: "{count} vulnerabilità senza correzione" },
  "rimedi.scaduta": "Scaduta dal",
  "rimedi.scade": "Scade il",
  "rimedi.cve_chiuse": "Vulnerabilità chiuse",
  "rimedi.altre_cve": { one: "e altra {count}", other: "e altre {count}" },
  "rimedi.pacchetti_di_sistema": "Pacchetti di sistema coinvolti",
  // La stessa CVE su più pacchetti dello stesso servizio: una riga sola.
  "rimedi.stessa_cve": { one: "Stessa CVE in un altro pacchetto:", other: "Stessa CVE in altri {count} pacchetti:" },
} satisfies Source;
