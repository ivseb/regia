// Testi dei gruppi di chiavi «sandbox.block.».
import type { Source } from "../types";

export default {
  // Ambiente di prova: blocchi per fase nel confronto (Sandbox.tsx, sandbox_diff.go).
  "sandbox.block.blocco": "Blocco per fase: {name}",
  "sandbox.block.upTo": "modificabile fino a {phase}",
  "sandbox.block.neverBlocked": "sempre modificabile",
  "sandbox.block.fix": "Correzione di «{name}»",
  "sandbox.block.fixBack": "si torna indietro di fase",
  "sandbox.block.fixHere": "si corregge con motivazione: {who}",
  "sandbox.block.modo.configured": "configurati da chi amministra il processo",
  "sandbox.block.modo.proposed": "proposti, da accettare",
  "sandbox.block.modo.dismissed": "proposta scartata",
  "sandbox.block.modo.default": "quelli del processo di partenza",
} satisfies Source;
