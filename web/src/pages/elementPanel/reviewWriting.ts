// Come si scrivono le regole di una valutazione: su quali campi può scattare e che nome prendono.
import { useT } from "../../i18n/react";
import { ruleSentence } from "../processEditor/rulePhrases";
import type { Panel } from "./context";

/** La lunghezza massima del nome di una regola. */
export const RULE_NAME = 80;

export const writing = (t: ReturnType<typeof useT>, p: Panel) => ({
  fields: p.meta.fields ?? [],
  name: (r: Parameters<typeof ruleSentence>[1]) =>
    ruleSentence(t, r, p.refs, p.names).replace(/\.$/, "").slice(0, RULE_NAME),
});
