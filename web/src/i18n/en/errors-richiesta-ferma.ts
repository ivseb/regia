// The request frozen after it enters the portfolio (internal/modules/demand/congelata.go).
import type { Source } from "../types";

export default {
  "errors.validation.demand.frozen": "The request is in the portfolio: only the budget can change. To change the scope, raise a change request on the project.",
} satisfies Source;
