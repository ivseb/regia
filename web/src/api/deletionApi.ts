import { call, q } from "../http";

type DeletionCheck = {
  allowed: boolean;
  can_delete: boolean;
  blockers: { code: string; count: number }[];
  relations: number;
};

export const deletionApi = {
  check: (ref: string) => call<DeletionCheck>("GET", `/elements/${q(ref)}/deletion`),
  remove: (ref: string) => call<void>("DELETE", `/elements/${q(ref)}`),
};
