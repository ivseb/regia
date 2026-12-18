// Un prodotto di terze parti, più installazioni (pages/devsecops/GatherProduct.tsx e ThirdPartiesTab.tsx).
import type { Source } from "../types";

export default {
  "application.prodotto.open": "Riunisci altre copie di questo prodotto",
  "application.prodotto.spiega":
    "Se lo stesso software è installato in più posti, qui ne basta uno: i servizi delle applicazioni che scegli passano a «{title}», con le loro versioni, installazioni e analisi.",
  "application.prodotto.choose": "Applicazioni da riunire qui",
  "application.prodotto.cerca": "Scegli le applicazioni…",
  "application.prodotto.nessuna": "Non ci sono altre applicazioni di terze parti.",
  "application.prodotto.passano": { one: "passa il servizio {elenco}", other: "passano {count} servizi: {elenco}" },
  "application.prodotto.no_services": "non ha servizi",
  "application.prodotto.vex_perse": {
    one: "{count} dichiarazione «VEX» di queste applicazioni smette di valere: se riguarda tutto il prodotto, riscrivila qui.",
    other:
      "{count} dichiarazioni «VEX» di queste applicazioni smettono di valere: se riguardano tutto il prodotto, riscrivile qui.",
  },
  "application.prodotto.extended_vex": {
    one: "{count} dichiarazione «VEX» di «{title}» varrà anche per i servizi che arrivano.",
    other: "{count} dichiarazioni «VEX» di «{title}» varranno anche per i servizi che arrivano.",
  },
  "application.prodotto.withdrawn_many":
    "Le applicazioni riunite restano nel catalogo con la loro storia, segnate come riunite. Per tornare indietro, riassocia il servizio in Configurazione → DevSecOps.",
  "application.prodotto.conferma": "Riunisci in «{title}»",
  "application.prodotto.annulla": "Annulla",
  "application.prodotto.convened_in": "Riunita in",
  "application.prodotto.convened_explain": "I suoi servizi, le versioni e le vulnerabilità sono là.",
  "application.prodotto.convened_short": "riunita in {title}",
  "application.prodotto.different_versions": "Non sono tutte alla stessa versione: {elenco}.",
  "application.prodotto.version_on": {
    one: "{version} su {count} installazione",
    other: "{version} su {count} installazioni",
  },
  "application.prodotto.count_per_service": "Una vulnerabilità presente in più servizi conta una volta per ciascuno.",
  "application.prodotto.su": "su {elenco}",
} satisfies Source;
