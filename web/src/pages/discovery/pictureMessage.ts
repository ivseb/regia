import type { PictureItem } from "../../api/discoveryAssistantApi";

export const questionOf = (x: PictureItem) => x.ask || x.text;

// Uffici e gruppi non si salutano per nome.
const office =
  /^(uffici|direzion|area|repart|team|grupp|serviz|centr|call|tecnic|fornitor|client|il|lo|la|i|gli|le|chi|office|department|group|service|the|who)(\b|[aeio]\b)/iu;

/** Il nome con cui salutare una persona; vuoto se è un ufficio o una descrizione. */
export function firstName(who: string): string {
  const words = who.split(/[,(/]/)[0].trim().split(/\s+/);
  const named = words.length <= 3 && words.every((w) => /^\p{Lu}/u.test(w)) && !office.test(words[0]);
  return named ? words[0] : "";
}

/** Il nome da scrivere sul pulsante; vuoto se è una descrizione, che lì suonerebbe male o non ci starebbe. */
export const buttonName = (who: string) =>
  who.length > 40 || /^(il|lo|la|i|gli|le|l’|l'|chi|the|who|whoever)(\s|(?<=[’']))/iu.test(who) ? "" : who;

const line = (question: string) => "- " + question;

/** Il messaggio pronto per una persona: saluto, a che cosa serve, una domanda per riga. */
export const composeMessage = (hello: string, intro: string, questions: string[], end: string) =>
  [hello, intro, ...questions.map(line), end].join("\n");

/** Toglie o rimette una domanda in un messaggio già ritoccato a mano, senza toccare il resto. */
export function toggleQuestion(text: string, question: string, on: boolean): string {
  const lines = text.split("\n");
  const at = lines.indexOf(line(question));
  if (on === at >= 0) return text;
  if (!on) return lines.filter((_, i) => i !== at).join("\n");
  // La domanda torna in coda alle altre, prima dei saluti.
  const last = lines.map((x) => x.startsWith("- ")).lastIndexOf(true);
  const after = last < 0 ? lines.length : last + 1;
  return [...lines.slice(0, after), line(question), ...lines.slice(after)].join("\n");
}
