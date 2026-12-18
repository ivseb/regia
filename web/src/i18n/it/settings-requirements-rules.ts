// Requisiti veri dalle regole dei questionari (kind «requirement»). Vedi docs/development/requirements.md.
import type { Source } from "../types";

export default {
  "settings.requirementsQ.regola.requirementGuide":
    "Crea un requisito vero: alla chiusura della valutazione (esito favorevole o con prescrizioni) entra nel modulo Requisiti, di applicazione se la valutazione è di un impatto, di progetto se è della richiesta; lo verifica il team della valutazione.",
  "settings.requirementsQ.regola.prescriptionGuide":
    "Propone una prescrizione al team, che la accetta o la scarta; una prescrizione accettata diventa poi un requisito.",
  "settings.requirementsQ.regola.titolo": "Titolo del requisito (facoltativo)",
  "settings.requirementsQ.regola.titlePlaceholder": "Se manca si ricava dal testo",
  "settings.requirementsQ.regola.metodo": "Verifica",
  "settings.requirementsQ.regola.manuale": "Manuale, con firma",
  "settings.requirementsQ.regola.evidenza": "Automatica da evidenza",
  "settings.requirementsQ.regola.controllo": "Chiave del controllo",
} satisfies Source;
