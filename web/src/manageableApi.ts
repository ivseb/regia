// Client del lavoro gestibile dalla scheda: scadenza, etichette, eliminazione, spostamento in un altro team,
// cambio di tipo e chi segue un elemento (internal/modules/work/manageable.go, internal/api/work_manageable.go).
import { call, type Element, type Tag } from "./api";

const q = encodeURIComponent;

export type ElementLabels = { labels: Tag[]; suggestions: string[] };
export type LabelUse = { id: string; name: string; color?: string; uses: number };

export type DeleteInfo = {
  can_delete: boolean;
  allowed: boolean;
  children: number;
  minutes: number;
  blocker?: "children" | "logged";
  sprint?: string;
  links: number;
};

export type MoveInfo = {
  targets: { key: string; name: string; team: string }[];
  children: number;
  parent?: string;
  sprint?: string;
  space: string;
};

export type TypeChoice = {
  key: string;
  name: string;
  lost_fields: string[];
  blocker?: string;
  blocker_params?: Record<string, unknown>;
  blocker_message?: string;
};

export type Follower = { member_id: string; name: string; reason: "watcher" | "reporter" | "stakeholder" };
export type WatchersView = { items: Follower[]; can_manage: boolean };

export const gestibileApi = {
  setDue: (ref: string, due: string) => call<Element>("PUT", `/work/elements/${q(ref)}/due`, { due }),
  labels: (ref: string) => call<ElementLabels>("GET", `/work/elements/${q(ref)}/labels`),
  setLabels: (ref: string, c: { add?: string[]; remove?: string[] }) =>
    call<ElementLabels>("PUT", `/work/elements/${q(ref)}/labels`, { add: c.add ?? [], remove: c.remove ?? [] }),
  labelList: () => call<{ items: LabelUse[] }>("GET", "/work/labels"),
  renameLabel: (id: string, name: string) => call<LabelUse>("PUT", `/work/labels/${q(id)}`, { name }),
  deleteLabel: (id: string) => call<void>("DELETE", `/work/labels/${q(id)}`),
  deletion: (ref: string) => call<DeleteInfo>("GET", `/work/elements/${q(ref)}/deletion`),
  moveInfo: (ref: string) => call<MoveInfo>("GET", `/work/elements/${q(ref)}/move`),
  move: (ref: string, space: string) => call<Element>("POST", `/work/elements/${q(ref)}/move`, { space }),
  typeChoices: (ref: string) => call<{ items: TypeChoice[] }>("GET", `/work/elements/${q(ref)}/change-type`),
  changeType: (ref: string, type: string) => call<Element>("POST", `/work/elements/${q(ref)}/change-type`, { type }),
  watchers: (ref: string) => call<WatchersView>("GET", `/elements/${q(ref)}/watchers`),
  addWatcher: (ref: string, member_id: string) =>
    call<WatchersView>("POST", `/elements/${q(ref)}/watchers`, { member_id }),
  removeWatcher: (ref: string, member: string) =>
    call<WatchersView>("DELETE", `/elements/${q(ref)}/watchers/${q(member)}`),
};
