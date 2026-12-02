// Errors when editing an application and its kinds of data (usability review, B2 and G32).
import type { Translation } from "../types";
import type it from "../it/errors-applicazione";

export default {
  "errors.validation.architecture.data_kind": "«{value}» is not a kind of data we know: choose from personal, special categories, criminal records, financial, credentials, none.",
  "errors.validation.architecture.data_none_alone": "«None of these» can't go with the other kinds of data.",
  "errors.validation.architecture.data_company_only": "«Company data only» qualifies financial data or credentials: choose at least one.",
  "errors.validation.architecture.name_ambiguous": "More than one application is called «{name}»: put the code in the row.",
} satisfies Translation<typeof it>;
