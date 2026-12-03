// Errors of the work package delivery mode (accordatura B, see it/errors-accordatura-b.ts).
import type { Translation } from "../types";
import type it from "../it/errors-accordatura-b";

export default {
  "errors.validation.projects.mode_locked_epic": "The work package already has an epic on the board: the delivery mode cannot be changed.",
  "errors.validation.projects.mode_locked_activities": "The work package already has activities: the delivery mode cannot be changed.",
} satisfies Translation<typeof it>;
