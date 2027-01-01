import { call, q } from "../http";

type AwaitedEstimate = {
  key: string;
  application: string;
  team: string;
  who: string;
  nudged: boolean;
  can_nudge: boolean;
};

type NoticeResult = { sent: number; already: boolean };

const estimatesPath = (elementKey: string) => `/elements/${q(elementKey)}/estimates-awaited`;

export const remedyApi = {
  estimatesAwaited: (elementKey: string) => call<{ items: AwaitedEstimate[] }>("GET", estimatesPath(elementKey)),
  nudgeEstimate: (elementKey: string, impactKey: string) =>
    call<NoticeResult>("POST", `${estimatesPath(elementKey)}/${q(impactKey)}/nudge`),
  askBudget: (elementKey: string) => call<NoticeResult>("POST", `/elements/${q(elementKey)}/budget-ask`),
};
