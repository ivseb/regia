// Viste per ambiente di DevSecOps: «Cosa porta la promozione» nella scheda dell'applicazione
// (pages/devsecops/Promotion.tsx).
import type { Source } from "../types";

export default {
  "environments.promotion.titolo": "Cosa porta la promozione",
  "environments.promotion.aside": "tra ambienti con versioni diverse",
  "environments.promotion.replaces": "{nuova} sostituisce {vecchia}",
  "environments.promotion.prima_volta": "{nuova} arriva per la prima volta",
  "environments.promotion.cannot_say": "Non si può dire: manca l'analisi di una delle due versioni.",
  "environments.promotion.outcome_criticals": {
    one: "Attenzione: porta {count} critica",
    other: "Attenzione: porta {count} critiche",
  },
  "environments.promotion.outcome_kev": "Attenzione: porta vulnerabilità usate in attacchi nel mondo",
  "environments.promotion.outcome_better": "Migliora: toglie vulnerabilità e non ne porta",
  "environments.promotion.outcome_mixed": "Toglie e porta vulnerabilità: guarda il dettaglio",
  "environments.promotion.outcome_leads": "Porta vulnerabilità nuove, nessuna critica",
  "environments.promotion.outcome_same": "Nessuna differenza nelle vulnerabilità",
  "environments.promotion.toglie": "toglie {elenco}",
  "environments.promotion.porta": "porta {elenco}",
  "environments.promotion.sev_critical": { one: "{count} critica", other: "{count} critiche" },
  "environments.promotion.sev_high": { one: "{count} alta", other: "{count} alte" },
  "environments.promotion.sev_medium": { one: "{count} media", other: "{count} medie" },
  "environments.promotion.sev_low": { one: "{count} bassa", other: "{count} basse" },
  "environments.promotion.sev_altre": { one: "{count} senza gravità", other: "{count} senza gravità" },
  "environments.promotion.of_which_kev": {
    one: "{count} usata in attacchi nel mondo",
    other: "{count} usate in attacchi nel mondo",
  },
  "environments.promotion.componenti": {
    zero: "nessun componente cambia",
    one: "{count} componente cambia",
    other: "{count} componenti cambiano",
  },
  "environments.promotion.no_sbom": "componenti: manca l'SBOM di una delle due versioni",
  "environments.promotion.dettaglio": "Vedi il dettaglio",
  "environments.promotion.cve_removed": "Vulnerabilità che toglie",
  "environments.promotion.cve_brought": "Vulnerabilità che porta",
  "environments.promotion.fixed_in": "corretta in {version}",
  "environments.promotion.kev": "usata in attacchi nel mondo",
  "environments.promotion.kev_title":
    "Nel catalogo KEV della CISA: qualcuno l'ha già usata in attacchi reali. Non vuol dire che sia successo a voi.",
  "environments.promotion.added_pl": "Componenti aggiunti",
  "environments.promotion.removed": "Componenti tolti",
  "environments.promotion.changed_pl": "Componenti aggiornati",
  "environments.promotion.truncated": "Sono mostrate solo le prime {n} voci di ogni elenco.",
} satisfies Source;
