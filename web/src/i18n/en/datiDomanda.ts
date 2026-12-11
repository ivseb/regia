// «Dati della domanda» modificabili dopo la creazione (verifica di usabilità, G5 e G7): DatiDomanda.tsx.
import type { Translation } from "../types";
import type it from "../it/datiDomanda";

export default {
  "datiDomanda.edit": "Edit the data",
  "datiDomanda.mandatory": "Regulatory obligation",
  "datiDomanda.mandatoryLong": "It's a regulatory obligation (the request goes to the top of the ranking)",
  "datiDomanda.deadline": "Regulatory deadline",
  "datiDomanda.approved": "Approved amount",
  "datiDomanda.yes": "yes",
  "datiDomanda.no": "no",
  "datiDomanda.clearHint": "To remove a date or an estimate, clear the field. Amounts are in thousands of euros.",
  "datiDomanda.lockedTitle": "Locked in “{phase}”",
  "datiDomanda.lockedUntil": "Editable until “{until}”",
  "datiDomanda.over": "The new estimate is {amount} above the approved amount ({approved}): a new approval is needed.",
  "datiDomanda.reason": "Why you're changing the data (optional, kept in the history)",
  "datiDomanda.reasonRequired": "Why you're changing the data (required: the regulatory obligation changes, or the estimate of an approved request)",
  "datiDomanda.history": "changed the demand data, reason “{reason}”",
  "datiDomanda.historyOver": "raised the estimate to {estimate}, {excess} above the approved amount: a new approval is needed. Reason “{reason}”",
} satisfies Translation<typeof it>;
