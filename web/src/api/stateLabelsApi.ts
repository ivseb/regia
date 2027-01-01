import { call } from "../http";

/** Il primo indice è il nome della fase, il secondo è il codice della lingua. */
export type StateLabelMap = Record<string, Record<string, string>>;

export const stateLabelsApi = {
  list: () => call<{ items: StateLabelMap }>("GET", "/state-labels"),
};
