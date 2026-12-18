import type { Translation } from "../types";
import type it from "../it/entita";

export default {
  // "Group entities" tab
  "entita.tab": "Group entities",
  "entita.intro":
    "The DORA register of information states who maintains it, which financial entities of the group are in scope and which of them use each contract with ICT providers. Structure inspired by the register templates: to be checked against the text in force.",
  "entita.new": "New entity",
  "entita.none": "No entities in the register yet. Start with the one that maintains it.",
  "entita.col.lei": "LEI",
  "entita.col.name": "Entity",
  "entita.col.country": "Country",
  "entita.col.authority": "Competent authority",
  "entita.col.perimeter": "Scope",
  "entita.col.parent": "Parent entity",
  "entita.col.contracts": "Contracts used",
  "entita.holder": "maintains the register",
  "entita.in_scope": "in scope",
  "entita.out_of_scope": "out of scope",
  "entita.from": "from {date}",
  "entita.until": "until {date}",
  "entita.edit": "Edit",
  "entita.delete": "Delete",
  "entita.delete_confirm":
    "Delete the entity {name}? Its links to contracts are removed too. If it left the scope, it is better to record the exclusion date.",
  "entita.actions": "Actions on {name}",

  // Entity form
  "entita.form.title_new": "New register entity",
  "entita.form.title_edit": "Edit {name}",
  "entita.form.lei": "LEI code",
  "entita.form.lei_hint": "20 characters: 18 capital letters or digits and 2 check digits.",
  "entita.form.name": "Name",
  "entita.form.country": "Country",
  "entita.form.type": "Type of financial entity",
  "entita.form.authority": "Competent authority",
  "entita.form.holder": "It maintains the register",
  "entita.form.parent_lei": "Parent entity LEI",
  "entita.form.parent_name": "Parent entity name",
  "entita.form.parent_hint": "If the parent is in the register the LEI is enough: the name is read from there.",
  "entita.form.included": "In scope from",
  "entita.form.excluded": "Out of scope from",
  "entita.form.notes": "Notes",
  "entita.form.create": "Create the entity",
  "entita.form.save": "Save",
  "entita.form.cancel": "Cancel",

  // Export
  "entita.export.title": "Register export by entity",
  "entita.export.list": "List of entities",
  "entita.export.uses": "Entities and contracts used",
  "entita.export.hint":
    "Columns are chosen in the register of information, on the ICT providers tab: rows by entity are there too.",
  "entita.grain.entity": "entity",
  "entita.grain.entity_contract": "entity and contract",

  // Contract
  "entita.contract.legend": "Entities using the contract",
  "entita.contract.none_defined":
    'No entities in the register: add them on the "Group entities" tab of Risks and incidents.',
  "entita.contract.fact": "Used by",
} satisfies Translation<typeof it>;
