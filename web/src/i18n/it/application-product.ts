// Un prodotto di terze parti, più installazioni (pages/devsecops/GatherProduct.tsx e ThirdPartiesTab.tsx).
import type { Source } from "../types";

export default {
  "application.prodotto.apri": "Riunisci altre copie di questo prodotto",
  "application.prodotto.spiega":
    "Se lo stesso software è installato in più posti, qui ne basta uno: i servizi delle applicazioni che scegli passano a «{title}», con le loro versioni, installazioni e analisi.",
  "application.prodotto.scegli": "Applicazioni da riunire qui",
  "application.prodotto.cerca": "Scegli le applicazioni…",
  "application.prodotto.nessuna": "Non ci sono altre applicazioni di terze parti.",
  "application.prodotto.passano": { one: "passa il servizio {elenco}", other: "passano {count} servizi: {elenco}" },
  "application.prodotto.senza_servizi": "non ha servizi",
  "application.prodotto.vex_perse": {
    one: "{count} dichiarazione «VEX» di queste applicazioni smette di valere: se riguarda tutto il prodotto, riscrivila qui.",
    other:
      "{count} dichiarazioni «VEX» di queste applicazioni smettono di valere: se riguardano tutto il prodotto, riscrivile qui.",
  },
  "application.prodotto.vex_estese": {
    one: "{count} dichiarazione «VEX» di «{title}» varrà anche per i servizi che arrivano.",
    other: "{count} dichiarazioni «VEX» di «{title}» varranno anche per i servizi che arrivano.",
  },
  "application.prodotto.ritirate":
    "Le applicazioni riunite restano nel catalogo con la loro storia, segnate come riunite. Per tornare indietro, riassocia il servizio in Configurazione → DevSecOps.",
  "application.prodotto.conferma": "Riunisci in «{title}»",
  "application.prodotto.annulla": "Annulla",
  "application.prodotto.riunita_in": "Riunita in",
  "application.prodotto.riunita_spiega": "I suoi servizi, le versioni e le vulnerabilità sono là.",
  "application.prodotto.riunita_breve": "riunita in {title}",
  "application.prodotto.versioni_diverse": "Non sono tutte alla stessa versione: {elenco}.",
  "application.prodotto.versione_su": {
    one: "{version} su {count} installazione",
    other: "{version} su {count} installazioni",
  },
  "application.prodotto.conta_per_servizio": "Una vulnerabilità presente in più servizi conta una volta per ciascuno.",
  "application.prodotto.su": "su {elenco}",
} satisfies Source;
