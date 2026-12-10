import type { Translation } from "../types";
import type it from "../it/errors-agenda";

export default {
  "errors.validation.agenda.not_bookable": "This body has no bookable agenda: switch it on in the body's settings.",
  "errors.validation.agenda.not_a_window": "This meeting is not a bookable window.",
  "errors.validation.agenda.window_closed": "The window is {status}: it can no longer be booked.",
  "errors.validation.agenda.window_past": "The window is already in the past: pick a future date.",
  "errors.validation.agenda.window_exists": "There is already a window at that date and time: pick another day or time.",
  "errors.validation.agenda.window_full": "The window is full: it holds {capacity} items.",
  "errors.validation.agenda.element_type": "An item of type \"{type}\" cannot be booked: use a project, a request or a work package.",
  "errors.validation.agenda.already_booked": "{key} is already booked: cancel the existing booking before picking another.",
  "errors.validation.agenda.attachment_invalid": "One of the chosen attachments does not belong to the item.",
  "errors.validation.agenda.booking_locked": "The booking can no longer be cancelled: the meeting has already taken place.",
  "errors.validation.agenda.promise_before": "The promised date cannot be before the meeting.",
  "errors.validation.agenda.promise_after": "The outcome is promised and delivered once the meeting has been held.",
  "errors.validation.agenda.already_delivered": "The outcome has already been delivered.",
  "errors.validation.agenda.time_invalid": "The time is not valid: write it as hours and minutes, for example 10:00.",
} satisfies Translation<typeof it>;
