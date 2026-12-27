// Responsible unit, asked when an item is created.
import type { Translation } from "../types";
import type it from "../it/ownerUnit";

export default {
  "ownerUnit.choose": "Choose a unit",
  "ownerUnit.later": "To be set later",
  "ownerUnit.everyone": "It belongs to the whole company",
  "ownerUnit.hint":
    "Whoever leads it finds it among the unit's items and can edit it. You can change it later from the card.",
  "ownerUnit.everyoneHint":
    "It is not tied to one department: everyone in the company can read it. You can change it later from the card.",
  "ownerUnit.restricted": "Says which unit it belongs to. You can change it later from the card.",
} satisfies Translation<typeof it>;
