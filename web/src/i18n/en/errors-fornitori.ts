// Errors of delegated suppliers and their perimeter (internal/api/fornitori.go, migration 0231).
import type { Source } from "../types";

export default {
  "errors.perimeter.outside": "This page is not available to supplier people.",
  "errors.perimeter.not_supplier": "The portal is for supplier people.",
  "errors.validation.supplier_exists": "A supplier with this name already exists.",
  "errors.validation.supplier_archived": "The supplier is archived: reactivate it first.",
  "errors.validation.supplier_application": "Choose an application from the catalogue.",
  "errors.validation.supplier_ends_on": "The assignment needs an end date.",
  "errors.validation.supplier_period": "The end must be after the start, at most one year later.",
  "errors.validation.supplier_assigned": "The application is already assigned to this supplier: revoke the current assignment to change its dates.",
  "errors.validation.supplier_action": "Action not available to suppliers.",
  "errors.validation.supplier_no_roles": "A supplier person gets no roles or groups: they only see the applications assigned to their supplier.",
} satisfies Source;
