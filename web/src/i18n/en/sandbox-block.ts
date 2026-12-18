// Traduzione inglese di it/sandbox-block.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/sandbox-block";

export default {
  "sandbox.block.blocco": "Phase lock: {name}",
  "sandbox.block.upTo": "editable until {phase}",
  "sandbox.block.neverBlocked": "always editable",
  "sandbox.block.modo.configured": "set by whoever manages the process",
  "sandbox.block.modo.proposed": "proposed, waiting to be accepted",
  "sandbox.block.modo.dismissed": "proposal dismissed",
  "sandbox.block.modo.default": "those of the starter process",
} satisfies Translation<typeof it>;
