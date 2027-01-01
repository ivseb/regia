import { call } from "../http";

export type Regulations = { dora: boolean; can_edit: boolean };

const path = "/regulations";
export const regulationsApi = {
  get: () => call<Regulations>("GET", path),
  save: (dora: boolean) => call<Regulations>("PUT", path, { dora }),
};
