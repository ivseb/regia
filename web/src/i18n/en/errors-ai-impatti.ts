import type { Translation } from "../types";
import type it from "../it/errors-ai-impatti";

export default {
  "errors.ai.impacts_request_only": "Impacts are proposed for a request.",
  "errors.ai.backtest_limit": "At most 100 requests per test.",
  "errors.validation.demand.ai_impacts_nothing": "Choose at least one proposal to create or discard.",
} satisfies Translation<typeof it>;
