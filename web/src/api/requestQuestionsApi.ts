// Le domande aperte di una richiesta e la verifica della stima (internal/api/demand/questions.go). Si leggono con la
// sintesi della richiesta (summaryApi.ts).
import { call, q } from "./";

export type RequestQuestion = {
  id: string;
  question: string;
  who?: string;
  member_id?: string;
  asked_at: string;
  answer?: string;
  answered_by?: string;
  answered_at?: string;
  mine?: boolean;
  can_answer?: boolean;
};
export type RequestQuestions = { items: RequestQuestion[]; can_edit: boolean };
/** A che punto è la verifica della stima; `expected` è falso se nessun ruolo dell'organizzazione la fa. */
export type EstimateCheck = {
  expected: boolean;
  verified: boolean;
  by?: string;
  at?: string;
  who?: string;
  can_verify: boolean;
  /** Tocca proprio a chi guarda. */
  mine: boolean;
  /** La campagna ha dato meno di quanto chiesto: chi guarda può dire che non basta, finché il budget non è firmato. */
  can_object?: boolean;
  /** In questa fase la stima non si cambia. */
  locked?: boolean;
  proposal?: EstimateProposal;
};
/** La stima di chi non è d'accordo; `declined` è il motivo di chi ha tenuto quella della richiesta. */
export type EstimateProposal = {
  low_cents: number | null;
  high_cents: number;
  reason: string;
  by: string;
  at: string;
  own: boolean;
  /** La stima resta quella della richiesta: dice che con i soldi decisi il lavoro non si fa. */
  same?: boolean;
  can_decide: boolean;
  mine: boolean;
  who?: string;
  declined?: string;
  declined_by?: string;
};
type Amounts = { low_cents: number | null; high_cents: number; reason: string };
/** Una domanda che aspetta la risposta di chi guarda. */
export type QuestionForMe = { id: string; question: string; asked_by: string; asked_at: string };
export type RequestToAnswer = { key: string; title: string; questions: QuestionForMe[] };
export type NewQuestion = { question: string; who: string; member_id: string };

const base = (key: string) => `/demand/requests/${q(key)}`;
export const requestQuestionsApi = {
  /** Le domande affidate a chi guarda e senza risposta, raccolte per richiesta. */
  mine: () => call<{ items: RequestToAnswer[] }>("GET", "/demand/questions"),
  ask: (key: string, body: NewQuestion) => call<void>("POST", `${base(key)}/questions`, body),
  change: (id: string, body: NewQuestion) => call<void>("PATCH", `/demand/questions/${q(id)}`, body),
  answer: (id: string, answer: string) => call<void>("PUT", `/demand/questions/${q(id)}/answer`, { answer }),
  drop: (id: string) => call<void>("DELETE", `/demand/questions/${q(id)}`),
  /** Gli importi sono quelli che la persona ha letto: se sono cambiati il server lo dice. */
  verify: (key: string, verified: boolean, low?: number | null, high?: number | null) =>
    call<void>("PUT", `${base(key)}/estimate-check`, { verified, low_cents: low ?? null, high_cents: high ?? null }),
  propose: (key: string, body: Amounts) => call<void>("PUT", `${base(key)}/estimate-proposal`, body),
  withdrawProposal: (key: string) => call<void>("DELETE", `${base(key)}/estimate-proposal`),
  answerProposal: (key: string, body: Amounts & { accept: boolean }) =>
    call<void>("PUT", `${base(key)}/estimate-proposal/answer`, body),
};
