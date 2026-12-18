// Traduzione inglese di it/entities.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/entities";

export default {
  "entities.tab": "Group entities",
  "entities.intro":
    "The DORA register of information states who maintains it, which financial entities of the group are in scope and which of them use each contract with ICT providers. Structure inspired by the register templates: to be checked against the text in force.",
  "entities.new": "New entity",
  "entities.none": "No entities in the register yet. Start with the one that maintains it.",
  "entities.col.lei": "LEI",
  "entities.col.name": "Entity",
  "entities.col.country": "Country",
  "entities.col.authority": "Competent authority",
  "entities.col.perimeter": "Scope",
  "entities.col.parent": "Parent entity",
  "entities.col.contracts": "Contracts used",
  "entities.holder": "maintains the register",
  "entities.in_scope": "in scope",
  "entities.out_of_scope": "out of scope",
  "entities.from": "from {date}",
  "entities.until": "until {date}",
  "entities.edit": "Edit",
  "entities.delete": "Delete",
  "entities.delete_confirm":
    "Delete the entity {name}? Its links to contracts are removed too. If it left the scope, it is better to record the exclusion date.",
  "entities.actions": "Actions on {name}",

  "entities.form.title_new": "New register entity",
  "entities.form.title_edit": "Edit {name}",
  "entities.form.lei": "LEI code",
  "entities.form.lei_hint": "20 characters: 18 capital letters or digits and 2 check digits.",
  "entities.form.name": "Name",
  "entities.form.country": "Country",
  "entities.form.type": "Type of financial entity",
  "entities.form.authority": "Competent authority",
  "entities.form.holder": "It maintains the register",
  "entities.form.parent_lei": "Parent entity LEI",
  "entities.form.parent_name": "Parent entity name",
  "entities.form.parent_hint": "If the parent is in the register the LEI is enough: the name is read from there.",
  "entities.form.included": "In scope from",
  "entities.form.excluded": "Out of scope from",
  "entities.form.notes": "Notes",
  "entities.form.create": "Create the entity",
  "entities.form.save": "Save",
  "entities.form.cancel": "Cancel",

  "entities.export.title": "Register export by entity",
  "entities.export.list": "List of entities",
  "entities.export.uses": "Entities and contracts used",
  "entities.export.hint":
    "Columns are chosen in the register of information, on the ICT providers tab: rows by entity are there too.",
  "entities.grain.entity": "entity",
  "entities.grain.entity_contract": "entity and contract",

  "entities.contract.legend": "Entities using the contract",
  "entities.contract.none_defined":
    'No entities in the register: add them on the "Group entities" tab of Risks and incidents.',
  "entities.contract.fact": "Used by",
} satisfies Translation<typeof it>;
