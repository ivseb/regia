// La risposta a una domanda diventa un'opzione del campo: per una domanda sì/no o a scelta le risposte si leggono dal
// questionario, una riga ciascuna; solo per le altre (numeri, scale, testo) la risposta si scrive a mano.
import type { ReactNode } from "react";
import type { Question } from "../../lib/condition";
import { useT } from "../../i18n/react";

/** Le risposte possibili con il valore che il server confronta (sì e no sono «true» e «false»); undefined se sono libere. */
function knownAnswers(
  q: Question | undefined,
  yes: string,
  no: string,
): { value: string; label: string }[] | undefined {
  if (q?.type === "yes_no")
    return [
      { value: "true", label: yes },
      { value: "false", label: no },
    ];
  if (q?.type === "single") return (q.options ?? []).map((o) => ({ value: o.value, label: o.label || o.value }));
  return undefined;
}

export function ReviewOutputAnswers({
  n,
  question,
  map,
  first,
  setMap,
  pick,
}: {
  n: number;
  question?: Question;
  map: Record<string, string>;
  /** L'opzione proposta per una risposta aggiunta a mano. */
  first: string;
  setMap: (m: Record<string, string>) => void;
  pick: (value: string, onPick: (v: string) => void, label: string) => ReactNode;
}) {
  const t = useT();
  const known = knownAnswers(question, t("fields.yes"), t("fields.no"));
  const without = (k: string) => Object.fromEntries(Object.entries(map).filter(([x]) => x !== k));
  // Una traduzione di una risposta che il questionario non prevede non scatterebbe mai: resta in vista, da togliere.
  const typed = Object.entries(map).filter(([k]) => !known?.some((a) => a.value === k));
  return (
    <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
      {known?.map((a) => (
        <li key={a.value} className="flex flex-wrap items-center gap-2 text-[13px]">
          <span>{t("settings.reviewOutputs.ifAnswerIs", { answer: a.label })}</span>
          {pick(
            map[a.value] ?? "",
            (v) => setMap({ ...map, [a.value]: v }),
            t("settings.reviewOutputs.answerOption", { from: a.label }),
          )}
        </li>
      ))}
      {typed.map(([from, to]) => (
        <li key={from} className="flex flex-wrap items-center gap-2 text-[13px]">
          <span>{t("settings.reviewOutputs.ifAnswer")}</span>
          <input
            className="field w-32"
            aria-label={t("settings.reviewOutputs.answerN", { n })}
            defaultValue={from}
            onBlur={(e) => {
              const v = e.target.value.trim();
              if (v === from || v === "") return void (e.target.value = from);
              setMap({ ...without(from), [v]: to });
            }}
          />
          {pick(to, (v) => setMap({ ...map, [from]: v }), t("settings.reviewOutputs.answerOption", { from }))}
          <button
            type="button"
            className="min-h-11 text-[12px] text-muted underline hover:text-danger md:min-h-0"
            onClick={() => setMap(without(from))}
          >
            {t("settings.common.drop")}
          </button>
        </li>
      ))}
      {!known && (
        <li>
          <button
            type="button"
            className="min-h-11 text-[12.5px] font-semibold text-accent hover:underline md:min-h-0"
            onClick={() => setMap({ ...map, [`risposta${Object.keys(map).length + 1}`]: first })}
          >
            {t("settings.reviewOutputs.addAnswer")}
          </button>
        </li>
      )}
    </ul>
  );
}
