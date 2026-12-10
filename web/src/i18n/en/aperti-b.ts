import type { Translation } from "../types";
import type it from "../it/aperti-b";

export default {
  "aperti.b.portale.obbligatori": "They are required to send the request.",
  "aperti.b.portale.vaiAl": "Go to “{cosa}”",
  "aperti.b.rinvia.approvazione": "“Defer” does not decide: the request stays where it is or goes back to the stage the approval path sets, and whoever follows it receives your reason. “Reject” closes it instead: it will not be done.",
  "aperti.b.back.withdraw": "Closes it at the requester's request: it will not be done.",
  "aperti.b.back.withdrawM": "Closes it at the requester's request: it will not be done.",
} satisfies Translation<typeof it>;
