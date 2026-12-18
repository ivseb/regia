// Metriche di consegna (/devsecops/metriche, web/src/pages/Dora.tsx): che cosa ha contato ogni
// metrica nel periodo, che cosa manca quando è vuota, e i deploy per ambiente.
import type { Source } from "../types";

export default {
  "metriche.spiegate.ambito_vuoto":
    "Nessun {ambito} ha rilasci in produzione nel periodo: per questo ambito non c'è ancora niente da mostrare. Scegli un altro ambito o un periodo più lungo.",
  "metriche.spiegate.cosa_conta": "Cosa ha contato",
  "metriche.spiegate.dettaglio": "Dettaglio",
  "metriche.spiegate.e_altri": { one: "e un altro", other: "e altri {count}" },
  "metriche.spiegate.per_servizio": "Per servizio",
  "metriche.spiegate.per_applicazione": "Per applicazione",
  "metriche.spiegate.da_dove": "Da dove arriva",

  "metriche.spiegate.freq.conteggio": {
    one: "{count} deploy riuscito in produzione nel periodo",
    other: "{count} deploy riusciti in produzione nel periodo",
  },
  "metriche.spiegate.lead.conteggio":
    "{counted} deploy su {total} hanno un inizio della modifica: la mediana è su questi",
  "metriche.spiegate.fail.conteggio": "{counted} falliti su {total} tentativi in produzione",
  "metriche.spiegate.fail.nessuno": {
    one: "Il tentativo in produzione non è fallito",
    other: "Nessuno dei {count} tentativi in produzione è fallito",
  },
  "metriche.spiegate.fail.regola":
    "Conta come fallito un deploy con stato «fallito» o «annullato», oppure seguito entro {ore} ore da un incidente sull'applicazione, dal ritorno alla versione precedente o da un hotfix (parole: {parole}), oppure collegato a mano a un incidente.",
  "metriche.spiegate.rest.conteggio":
    "{counted} incidenti risolti su {total} nati nel periodo: la mediana va dalla rilevazione alla risoluzione",

  "metriche.spiegate.fonte.release": "rilasci dichiarati dalla pipeline",
  "metriche.spiegate.fonte.pipeline": "deploy inviati dalla pipeline",
  "metriche.spiegate.fonte.gitops": "deploy GitOps",
  "metriche.spiegate.fonte.manual": "deploy registrati a mano",
  "metriche.spiegate.motivo.status": "deploy fallito o annullato",
  "metriche.spiegate.motivo.incident": "incidente subito dopo",
  "metriche.spiegate.motivo.rollback": "ritorno alla versione precedente",
  "metriche.spiegate.motivo.hotfix": "hotfix subito dopo",
  "metriche.spiegate.motivo.linked": "collegato a mano a un incidente",
  "metriche.spiegate.incidenti.regia": "incidenti di Regia",
  "metriche.spiegate.incidenti.connector": "incidenti letti da un connettore",

  "metriche.spiegate.manca.no_production_env":
    "Nessun ambiente è segnato come produzione: le quattro metriche guardano solo la produzione. Segna come produzione l'ambiente dove girano gli utenti (per esempio prod).",
  "metriche.spiegate.manca.no_production_deploys":
    "Nessun deploy in produzione nel periodo. Servono rilasci o deploy riusciti, inviati dalla pipeline o letti dai connettori, in un ambiente di produzione.",
  "metriche.spiegate.manca.altri_ambienti":
    "Ci sono deploy in altri ambienti: li trovi sotto, in «Deploy per ambiente».",
  "metriche.spiegate.manca.senza_inizio": {
    one: "{count} deploy senza un inizio non entra nella mediana.",
    other: "{count} deploy senza un inizio non entrano nella mediana.",
  },
  "metriche.spiegate.manca.lead.auto":
    "Per l'inizio serve una di queste: commit che citano un elemento (per esempio HL-12), letti dal connettore del repository; l'esito dei controlli dello stesso commit rilasciato (la pipeline manda i check-runs e il rilascio porta il commit); un change sul rilascio creato prima del deploy.",
  "metriche.spiegate.manca.lead.commit":
    "L'inizio è il primo commit: servono commit che citano un elemento (per esempio HL-12), letti dal connettore del repository.",
  "metriche.spiegate.manca.lead.check_run":
    "L'inizio è il primo esito dei controlli: la pipeline deve mandare i check-runs del commit rilasciato, e il rilascio deve portare quel commit.",
  "metriche.spiegate.manca.lead.change":
    "L'inizio è la creazione del change: il rilascio deve portare un change creato prima del deploy.",
  "metriche.spiegate.manca.lead.request":
    "L'inizio è la creazione della richiesta: il change del rilascio deve essere collegato a una richiesta.",
  "metriche.spiegate.manca.no_incidents":
    "Nessun incidente nel periodo. Il tempo di ripristino viene dagli incidenti collegati a un'applicazione o a un asset (relazione «impatta»), con rilevazione e risoluzione, o da quelli letti da un connettore e confermati. I deploy di correzione non contano qui: pesano sul tasso di fallimento.",
  "metriche.spiegate.manca.no_incidents_servizio":
    "Per un singolo servizio il tempo di ripristino non si calcola: gli incidenti sono collegati alle applicazioni e agli asset.",
  "metriche.spiegate.manca.open_incidents": {
    one: "{count} incidente nel periodo, non ancora risolto: il tempo si calcola alla risoluzione.",
    other: "{count} incidenti nel periodo, nessuno ancora risolto: il tempo si calcola alla risoluzione.",
  },

  "metriche.spiegate.ambienti.titolo": "Deploy per ambiente",
  "metriche.spiegate.ambienti.aiuto":
    "Deploy riusciti nel periodo, per ambiente. È un'informazione in più: le quattro metriche guardano solo la produzione.",
  "metriche.spiegate.ambienti.nessuno": "Nessun deploy riuscito nel periodo, in nessun ambiente.",
  "metriche.spiegate.ambienti.ambiente": "Ambiente",
  "metriche.spiegate.ambienti.deploy": "Deploy",
  "metriche.spiegate.ambienti.servizi": "Servizi",
  "metriche.spiegate.ambienti.produzione": "produzione",
  "metriche.spiegate.ambienti.a_settimana": "{n} a settimana",
} satisfies Source;
