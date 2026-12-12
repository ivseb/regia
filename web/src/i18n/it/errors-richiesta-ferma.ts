// La richiesta ferma dopo l'ingresso in portafoglio (internal/modules/demand/congelata.go).
import type { Source } from "../types";

export default {
  "errors.validation.demand.frozen": "La richiesta è in portafoglio: si cambia solo il budget. Per cambiare il perimetro serve una change request del progetto.",
} satisfies Source;
