// Viste per ambiente di DevSecOps: «Cosa porta la promozione» nella scheda dell'applicazione
// (pages/devsecops/Promotion.tsx).
import type { Source } from "../types";

export default {
  "environments.promozione.titolo": "Cosa porta la promozione",
  "environments.promozione.aside": "tra ambienti con versioni diverse",
  "environments.promozione.sostituisce": "{nuova} sostituisce {vecchia}",
  "environments.promozione.prima_volta": "{nuova} arriva per la prima volta",
  "environments.promozione.non_si_puo_dire": "Non si può dire: manca l'analisi di una delle due versioni.",
  "environments.promozione.esito_critiche": {
    one: "Attenzione: porta {count} critica",
    other: "Attenzione: porta {count} critiche",
  },
  "environments.promozione.esito_kev": "Attenzione: porta vulnerabilità usate in attacchi nel mondo",
  "environments.promozione.esito_meglio": "Migliora: toglie vulnerabilità e non ne porta",
  "environments.promozione.esito_misto": "Toglie e porta vulnerabilità: guarda il dettaglio",
  "environments.promozione.esito_porta": "Porta vulnerabilità nuove, nessuna critica",
  "environments.promozione.esito_uguale": "Nessuna differenza nelle vulnerabilità",
  "environments.promozione.toglie": "toglie {elenco}",
  "environments.promozione.porta": "porta {elenco}",
  "environments.promozione.sev_critical": { one: "{count} critica", other: "{count} critiche" },
  "environments.promozione.sev_high": { one: "{count} alta", other: "{count} alte" },
  "environments.promozione.sev_medium": { one: "{count} media", other: "{count} medie" },
  "environments.promozione.sev_low": { one: "{count} bassa", other: "{count} basse" },
  "environments.promozione.sev_altre": { one: "{count} senza gravità", other: "{count} senza gravità" },
  "environments.promozione.di_cui_kev": {
    one: "{count} usata in attacchi nel mondo",
    other: "{count} usate in attacchi nel mondo",
  },
  "environments.promozione.componenti": {
    zero: "nessun componente cambia",
    one: "{count} componente cambia",
    other: "{count} componenti cambiano",
  },
  "environments.promozione.senza_sbom": "componenti: manca l'SBOM di una delle due versioni",
  "environments.promozione.dettaglio": "Vedi il dettaglio",
  "environments.promozione.cve_tolte": "Vulnerabilità che toglie",
  "environments.promozione.cve_portate": "Vulnerabilità che porta",
  "environments.promozione.corretta_in": "corretta in {version}",
  "environments.promozione.kev": "usata in attacchi nel mondo",
  "environments.promozione.kev_title":
    "Nel catalogo KEV della CISA: qualcuno l'ha già usata in attacchi reali. Non vuol dire che sia successo a voi.",
  "environments.promozione.aggiunti": "Componenti aggiunti",
  "environments.promozione.tolti": "Componenti tolti",
  "environments.promozione.cambiati": "Componenti aggiornati",
  "environments.promozione.troncato": "Sono mostrate solo le prime {n} voci di ogni elenco.",
} satisfies Source;
