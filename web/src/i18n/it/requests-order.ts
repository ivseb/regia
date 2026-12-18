// L'ordine di priorità delle aree toccate della richiesta (internal/modules/architecture/impacts_order.go).
import type { Source } from "../types";

export default {
  "requests.ordine.col": "Priorità",
  "requests.ordine.up": "Sposta su: {name}",
  "requests.ordine.down": "Sposta giù: {name}",
  "requests.ordine.none": "L'ordine di priorità non è ancora stato dato.",
  "requests.ordine.noneHow": "Sposta le aree su o giù, oppure conferma l'ordine in cui sono.",
  "requests.ordine.confirm": "Conferma quest'ordine",
  "requests.ordine.noPlace": "senza ordine",
  "requests.ordine.moved": "{name}: priorità {n} di {total}.",
  "requests.ordine.saved": "Ordine di priorità salvato.",
  "requests.ordine.history": "ha messo le aree toccate in ordine di priorità: {list}",
} satisfies Source;
