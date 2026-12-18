// Un prodotto di terze parti, più installazioni (pages/devsecops/RiunisciProdotto.tsx e SchedaTerzeParti.tsx).
import type { Source } from "../types";

export default {
  "applicazione.prodotto.apri": "Riunisci altre copie di questo prodotto",
  "applicazione.prodotto.spiega":
    "Se lo stesso software è installato in più posti, qui ne basta uno: i servizi delle applicazioni che scegli passano a «{title}», con le loro versioni, installazioni e analisi.",
  "applicazione.prodotto.scegli": "Applicazioni da riunire qui",
  "applicazione.prodotto.cerca": "Scegli le applicazioni…",
  "applicazione.prodotto.nessuna": "Non ci sono altre applicazioni di terze parti.",
  "applicazione.prodotto.passano": { one: "passa il servizio {elenco}", other: "passano {count} servizi: {elenco}" },
  "applicazione.prodotto.senza_servizi": "non ha servizi",
  "applicazione.prodotto.vex_perse": {
    one: "{count} dichiarazione «VEX» di queste applicazioni smette di valere: se riguarda tutto il prodotto, riscrivila qui.",
    other:
      "{count} dichiarazioni «VEX» di queste applicazioni smettono di valere: se riguardano tutto il prodotto, riscrivile qui.",
  },
  "applicazione.prodotto.vex_estese": {
    one: "{count} dichiarazione «VEX» di «{title}» varrà anche per i servizi che arrivano.",
    other: "{count} dichiarazioni «VEX» di «{title}» varranno anche per i servizi che arrivano.",
  },
  "applicazione.prodotto.ritirate":
    "Le applicazioni riunite restano nel catalogo con la loro storia, segnate come riunite. Per tornare indietro, riassocia il servizio in Configurazione → DevSecOps.",
  "applicazione.prodotto.conferma": "Riunisci in «{title}»",
  "applicazione.prodotto.annulla": "Annulla",
  "applicazione.prodotto.riunita_in": "Riunita in",
  "applicazione.prodotto.riunita_spiega": "I suoi servizi, le versioni e le vulnerabilità sono là.",
  "applicazione.prodotto.riunita_breve": "riunita in {title}",
  "applicazione.prodotto.versioni_diverse": "Non sono tutte alla stessa versione: {elenco}.",
  "applicazione.prodotto.versione_su": {
    one: "{version} su {count} installazione",
    other: "{version} su {count} installazioni",
  },
  "applicazione.prodotto.conta_per_servizio": "Una vulnerabilità presente in più servizi conta una volta per ciascuno.",
  "applicazione.prodotto.su": "su {elenco}",
} satisfies Source;
