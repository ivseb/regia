// Metriche di consegna (/devsecops/metrics, web/src/pages/risk/Dora.tsx): che cosa ha contato ogni
// metrica nel periodo, che cosa manca quando è vuota, e i deploy per ambiente.
import type { Source } from "../types";

export default {
  "metrics.explained.scope_empty":
    "Nessun {ambito} ha rilasci in produzione nel periodo: per questo ambito non c'è ancora niente da mostrare. Scegli un altro ambito o un periodo più lungo.",
  "metrics.explained.what_counts": "Cosa ha contato",
  "metrics.explained.dettaglio": "Dettaglio",
  "metrics.explained.and_others": { one: "e un altro", other: "e altri {count}" },
  "metrics.explained.per_service": "Per servizio",
  "metrics.explained.per_application": "Per applicazione",
  "metrics.explained.da_dove": "Da dove arriva",

  "metrics.explained.freq.count": {
    one: "{count} deploy riuscito in produzione nel periodo",
    other: "{count} deploy riusciti in produzione nel periodo",
  },
  "metrics.explained.lead.count": "{counted} deploy su {total} hanno un inizio della modifica: la mediana è su questi",
  "metrics.explained.fail.count": "{counted} falliti su {total} tentativi in produzione",
  "metrics.explained.fail.nessuno": {
    one: "Il tentativo in produzione non è fallito",
    other: "Nessuno dei {count} tentativi in produzione è fallito",
  },
  "metrics.explained.fail.regola":
    "Conta come fallito un deploy con stato «fallito» o «annullato», oppure seguito entro {ore} ore da un incidente sull'applicazione, dal ritorno alla versione precedente o da un hotfix (parole: {parole}), oppure collegato a mano a un incidente.",
  "metrics.explained.rest.count":
    "{counted} incidenti risolti su {total} nati nel periodo: la mediana va dalla rilevazione alla risoluzione",

  "metrics.explained.fonte.release": "rilasci dichiarati dalla pipeline",
  "metrics.explained.fonte.pipeline": "deploy inviati dalla pipeline",
  "metrics.explained.fonte.gitops": "deploy GitOps",
  "metrics.explained.fonte.manual": "deploy registrati a mano",
  "metrics.explained.motivo.status": "deploy fallito o annullato",
  "metrics.explained.motivo.incident": "incidente subito dopo",
  "metrics.explained.motivo.rollback": "ritorno alla versione precedente",
  "metrics.explained.motivo.hotfix": "hotfix subito dopo",
  "metrics.explained.motivo.linked": "collegato a mano a un incidente",
  "metrics.explained.incidenti.regia": "incidenti di Regia",
  "metrics.explained.incidenti.connector": "incidenti letti da un connettore",

  "metrics.explained.manca.no_production_env":
    "Nessun ambiente è segnato come produzione: le quattro metriche guardano solo la produzione. Segna come produzione l'ambiente dove girano gli utenti (per esempio prod).",
  "metrics.explained.manca.no_production_deploys":
    "Nessun deploy in produzione nel periodo. Servono rilasci o deploy riusciti, inviati dalla pipeline o letti dai connettori, in un ambiente di produzione.",
  "metrics.explained.manca.other_environments":
    "Ci sono deploy in altri ambienti: li trovi sotto, in «Deploy per ambiente».",
  "metrics.explained.manca.no_start": {
    one: "{count} deploy senza un inizio non entra nella mediana.",
    other: "{count} deploy senza un inizio non entrano nella mediana.",
  },
  "metrics.explained.manca.lead.auto":
    "Per l'inizio serve una di queste: commit che citano un elemento (per esempio HL-12), letti dal connettore del repository; l'esito dei controlli dello stesso commit rilasciato (la pipeline manda i check-runs e il rilascio porta il commit); un change sul rilascio creato prima del deploy.",
  "metrics.explained.manca.lead.commit":
    "L'inizio è il primo commit: servono commit che citano un elemento (per esempio HL-12), letti dal connettore del repository.",
  "metrics.explained.manca.lead.check_run":
    "L'inizio è il primo esito dei controlli: la pipeline deve mandare i check-runs del commit rilasciato, e il rilascio deve portare quel commit.",
  "metrics.explained.manca.lead.change":
    "L'inizio è la creazione del change: il rilascio deve portare un change creato prima del deploy.",
  "metrics.explained.manca.lead.request":
    "L'inizio è la creazione della richiesta: il change del rilascio deve essere collegato a una richiesta.",
  "metrics.explained.manca.no_incidents":
    "Nessun incidente nel periodo. Il tempo di ripristino viene dagli incidenti collegati a un'applicazione o a un asset (relazione «impatta»), con rilevazione e risoluzione, o da quelli letti da un connettore e confermati. I deploy di correzione non contano qui: pesano sul tasso di fallimento.",
  "metrics.explained.manca.no_incidents_service":
    "Per un singolo servizio il tempo di ripristino non si calcola: gli incidenti sono collegati alle applicazioni e agli asset.",
  "metrics.explained.manca.open_incidents": {
    one: "{count} incidente nel periodo, non ancora risolto: il tempo si calcola alla risoluzione.",
    other: "{count} incidenti nel periodo, nessuno ancora risolto: il tempo si calcola alla risoluzione.",
  },

  "metrics.explained.ambienti.titolo": "Deploy per ambiente",
  "metrics.explained.ambienti.aiuto":
    "Deploy riusciti nel periodo, per ambiente. È un'informazione in più: le quattro metriche guardano solo la produzione.",
  "metrics.explained.ambienti.nessuno": "Nessun deploy riuscito nel periodo, in nessun ambiente.",
  "metrics.explained.ambienti.ambiente": "Ambiente",
  "metrics.explained.ambienti.deploy": "Deploy",
  "metrics.explained.ambienti.servizi": "Servizi",
  "metrics.explained.ambienti.produzione": "produzione",
  "metrics.explained.ambienti.per_week": "{n} a settimana",
} satisfies Source;
