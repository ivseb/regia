import { createContext, useContext } from "react";
import {
  call,
  portfolioApi,
  type GovBody,
  type MeetingDetail,
  type MeetingInput,
  type MeetingSummary,
  type MeetingStatus,
  q,
} from "./";
import { comitatiApi, cleanConditions, type ConditionInput, type MeetingMore } from "./committeesApi";

export const CabContext = createContext(false);
const root = "/devsecops/cab";
const meeting = (id: string) => `${root}/meetings/${q(id)}`;

// Stessi comandi della seduta. Il percorso dedicato limita l'accesso a CAB
// e CAB ristretto e resta disponibile anche con il portafoglio disattivato.
export const cabSession = {
  bodies: () => call<Awaited<ReturnType<typeof portfolioApi.bodies>>>("GET", root + "/bodies"),
  meetings: () => call<{ items: MeetingSummary[] }>("GET", root + "/meetings"),
  createBody: (body: Parameters<typeof portfolioApi.createBody>[0]) => call<GovBody>("POST", root + "/bodies", body),
  updateBody: (id: string, body: Parameters<typeof portfolioApi.createBody>[0]) =>
    call<GovBody>("PATCH", root + "/bodies/" + q(id), body),
  createMeeting: (input: MeetingInput) => call<MeetingDetail>("POST", root + "/meetings", input),
  meeting: (id: string) => call<MeetingMore>("GET", meeting(id)),
  meetingStatus: (id: string, status: MeetingStatus) =>
    call<MeetingDetail>("POST", meeting(id) + "/status", { status }),
  update: (id: string, input: MeetingInput) => call<MeetingMore>("PATCH", meeting(id), input),
  start: (id: string) => call<MeetingMore>("POST", meeting(id) + "/status", { status: "held" }),
  cancel: (id: string, reason: string) =>
    call<MeetingMore>("POST", meeting(id) + "/status", { status: "cancelled", reason }),
  attendance: (id: string, attendance: Parameters<typeof portfolioApi.attendance>[1]) =>
    call<MeetingDetail>("PUT", meeting(id) + "/attendance", { attendance }),
  addItem: (id: string, element: string) => call<MeetingDetail>("POST", meeting(id) + "/items", { element }),
  removeItem: (id: string, element: string, reason: string) =>
    call<MeetingDetail>("DELETE", meeting(id) + "/items/" + q(element), { reason }),
  decide: (
    id: string,
    element: string,
    decision: string,
    note: string,
    conditions: ConditionInput[],
    conflictConfirmed = false,
    version?: string,
  ) =>
    call<MeetingMore>("POST", meeting(id) + "/items/" + q(element) + "/decision", {
      decision,
      note,
      condition_items: cleanConditions(conditions),
      conflict_confirmed: conflictConfirmed,
      evidence_version: version,
    }),
  correct: (id: string, element: string, input: Parameters<typeof comitatiApi.correct>[2]) =>
    call<MeetingMore>("POST", meeting(id) + "/items/" + q(element) + "/correction", input),
  saveMinutes: (id: string, text: string, based_at: string | null) =>
    call<MeetingDetail>("PUT", meeting(id) + "/minutes", { text, based_at }),
  approveMinutes: (id: string) => call<MeetingDetail>("POST", meeting(id) + "/minutes/approve"),
  compose: (id: string) => call<MeetingMore>("POST", meeting(id) + "/compose"),
};
// Espone ai componenti comuni soltanto le operazioni delle sedute.
export function useMeetingApi() {
  const cab = useContext(CabContext);
  return {
    bodies: cab ? cabSession.bodies : portfolioApi.bodies,
    createBody: cab ? cabSession.createBody : portfolioApi.createBody,
    updateBody: cab ? cabSession.updateBody : portfolioApi.updateBody,
    createMeeting: cab ? cabSession.createMeeting : portfolioApi.createMeeting,
    meeting: cab ? cabSession.meeting : comitatiApi.meeting,
    meetingStatus: cab ? cabSession.meetingStatus : portfolioApi.meetingStatus,
    update: cab ? cabSession.update : comitatiApi.update,
    start: cab ? cabSession.start : comitatiApi.start,
    cancel: cab ? cabSession.cancel : comitatiApi.cancel,
    attendance: cab ? cabSession.attendance : portfolioApi.attendance,
    addItem: cab ? cabSession.addItem : portfolioApi.addItem,
    removeItem: cab ? cabSession.removeItem : portfolioApi.removeItem,
    decide: cab ? cabSession.decide : comitatiApi.decide,
    correct: cab ? cabSession.correct : comitatiApi.correct,
    saveMinutes: cab ? cabSession.saveMinutes : portfolioApi.saveMinutes,
    approveMinutes: cab ? cabSession.approveMinutes : portfolioApi.approveMinutes,
  };
}
