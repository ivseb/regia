// Errors of the manageable project pages: request removed, deliverable edited, epic linked, document author.
import type { Translation } from "../types";
import type it from "../it/errors-progetti-gestibili";

export default {
  "errors.validation.projects.request_origin_started": "Request {request} started the project and {count} work packages created from its impacts are already under way: it cannot be removed.",
  "errors.validation.projects.item_has_proofs": "There are progress claims or delivered deliverables: it cannot be deleted, cancel it from the header.",
  "errors.validation.projects.deliverable_edit_status": "Only a deliverable that is still to be delivered can be edited.",
  "errors.validation.work.epic_already_here": "Epic {epic} already belongs to this work package.",
  "errors.validation.work.epic_other_wp": "Epic {epic} already belongs to work package {work_package}: detach it from there first.",
  "errors.validation.work.epic_has_parent": "Epic {epic} already depends on {parent}.",
  "errors.validation.work.epic_detach_impact": "Epic {epic} comes from the request's impact: it cannot be detached.",
  "errors.validation.work.epic_confidential": "A confidential item cannot be linked: ask the administrator.",
  "errors.validation.pianodoc.author_one": "Choose a person or a group.",
  "errors.validation.pianodoc.author_status": "The author can be changed until the document is approved.",
  "errors.validation.pianodoc.author_inactive": "This person is not active: choose someone else.",
  "errors.validation.pianodoc.author_group": "The group does not exist.",
} satisfies Translation<typeof it>;
