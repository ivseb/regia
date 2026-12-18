// Viste per ambiente di DevSecOps: «Cosa porta la promozione» nella scheda dell'applicazione
// (pages/devsecops/Promozione.tsx).
import type { Source } from "../types";

export default {
  "ambienti.promozione.titolo": "Cosa porta la promozione",
  "ambienti.promozione.aside": "tra ambienti con versioni diverse",
  "ambienti.promozione.sostituisce": "{nuova} sostituisce {vecchia}",
  "ambienti.promozione.prima_volta": "{nuova} arriva per la prima volta",
  "ambienti.promozione.non_si_puo_dire": "Non si può dire: manca l'analisi di una delle due versioni.",
  "ambienti.promozione.esito_critiche": {
    one: "Attenzione: porta {count} critica",
    other: "Attenzione: porta {count} critiche",
  },
  "ambienti.promozione.esito_kev": "Attenzione: porta vulnerabilità usate in attacchi nel mondo",
  "ambienti.promozione.esito_meglio": "Migliora: toglie vulnerabilità e non ne porta",
  "ambienti.promozione.esito_misto": "Toglie e porta vulnerabilità: guarda il dettaglio",
  "ambienti.promozione.esito_porta": "Porta vulnerabilità nuove, nessuna critica",
  "ambienti.promozione.esito_uguale": "Nessuna differenza nelle vulnerabilità",
  "ambienti.promozione.toglie": "toglie {elenco}",
  "ambienti.promozione.porta": "porta {elenco}",
  "ambienti.promozione.sev_critical": { one: "{count} critica", other: "{count} critiche" },
  "ambienti.promozione.sev_high": { one: "{count} alta", other: "{count} alte" },
  "ambienti.promozione.sev_medium": { one: "{count} media", other: "{count} medie" },
  "ambienti.promozione.sev_low": { one: "{count} bassa", other: "{count} basse" },
  "ambienti.promozione.sev_altre": { one: "{count} senza gravità", other: "{count} senza gravità" },
  "ambienti.promozione.di_cui_kev": {
    one: "{count} usata in attacchi nel mondo",
    other: "{count} usate in attacchi nel mondo",
  },
  "ambienti.promozione.componenti": {
    zero: "nessun componente cambia",
    one: "{count} componente cambia",
    other: "{count} componenti cambiano",
  },
  "ambienti.promozione.senza_sbom": "componenti: manca l'SBOM di una delle due versioni",
  "ambienti.promozione.dettaglio": "Vedi il dettaglio",
  "ambienti.promozione.cve_tolte": "Vulnerabilità che toglie",
  "ambienti.promozione.cve_portate": "Vulnerabilità che porta",
  "ambienti.promozione.corretta_in": "corretta in {version}",
  "ambienti.promozione.kev": "usata in attacchi nel mondo",
  "ambienti.promozione.kev_title":
    "Nel catalogo KEV della CISA: qualcuno l'ha già usata in attacchi reali. Non vuol dire che sia successo a voi.",
  "ambienti.promozione.aggiunti": "Componenti aggiunti",
  "ambienti.promozione.tolti": "Componenti tolti",
  "ambienti.promozione.cambiati": "Componenti aggiornati",
  "ambienti.promozione.troncato": "Sono mostrate solo le prime {n} voci di ogni elenco.",
} satisfies Source;
