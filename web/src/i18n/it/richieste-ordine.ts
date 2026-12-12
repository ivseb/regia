// L'ordine di priorità delle aree toccate della richiesta (internal/modules/architecture/impacts_ordine.go).
import type { Source } from "../types";

export default {
  "richieste.ordine.col": "Priorità",
  "richieste.ordine.up": "Sposta su: {name}",
  "richieste.ordine.down": "Sposta giù: {name}",
  "richieste.ordine.none": "L'ordine di priorità non è ancora stato dato.",
  "richieste.ordine.noneHow": "Sposta le aree su o giù, oppure conferma l'ordine in cui sono.",
  "richieste.ordine.confirm": "Conferma quest'ordine",
  "richieste.ordine.noPlace": "senza ordine",
  "richieste.ordine.moved": "{name}: priorità {n} di {total}.",
  "richieste.ordine.saved": "Ordine di priorità salvato.",
  "richieste.ordine.history": "ha messo le aree toccate in ordine di priorità: {list}",
} satisfies Source;
