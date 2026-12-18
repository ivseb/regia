// Requisiti veri dalle regole dei questionari (kind «requirement»). Vedi docs/sviluppo/requisiti.md.
import type { Source } from "../types";

export default {
  "settings.requisitiQ.regola.guidaRequisito":
    "Crea un requisito vero: alla chiusura della valutazione (esito favorevole o con prescrizioni) entra nel modulo Requisiti, di applicazione se la valutazione è di un impatto, di progetto se è della richiesta; lo verifica il team della valutazione.",
  "settings.requisitiQ.regola.guidaPrescrizione":
    "Propone una prescrizione al team, che la accetta o la scarta; una prescrizione accettata diventa poi un requisito.",
  "settings.requisitiQ.regola.titolo": "Titolo del requisito (facoltativo)",
  "settings.requisitiQ.regola.titoloPlaceholder": "Se manca si ricava dal testo",
  "settings.requisitiQ.regola.metodo": "Verifica",
  "settings.requisitiQ.regola.manuale": "Manuale, con firma",
  "settings.requisitiQ.regola.evidenza": "Automatica da evidenza",
  "settings.requisitiQ.regola.controllo": "Chiave del controllo",
} satisfies Source;
