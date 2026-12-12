// The priority order of the areas a request touches (internal/modules/architecture/impacts_ordine.go).
import type { Source } from "../types";

export default {
  "richieste.ordine.col": "Priority",
  "richieste.ordine.up": "Move up: {name}",
  "richieste.ordine.down": "Move down: {name}",
  "richieste.ordine.none": "No priority order has been set yet.",
  "richieste.ordine.noneHow": "Move the areas up or down, or confirm the order they are in.",
  "richieste.ordine.confirm": "Confirm this order",
  "richieste.ordine.noPlace": "no order",
  "richieste.ordine.moved": "{name}: priority {n} of {total}.",
  "richieste.ordine.saved": "Priority order saved.",
  "richieste.ordine.history": "put the areas touched in priority order: {list}",
} satisfies Source;
