import { useState } from "react";
import type { Prepared } from "../../api/discoveryAssistantApi";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { AskAi } from "./AskAi";
import { useA } from "./assistant";
import { send, type Desk } from "./model";
import { useN } from "./notebook";

/** Domande proposte per un incontro, da aggiungere una alla volta. */
export function ProposedQuestions({
  d,
  source,
  busy,
  add,
}: {
  d: Desk;
  source: string;
  busy: boolean;
  add: (text: string, done: () => void) => void;
}) {
  const t = useA();
  const tr = useN();
  const [list, set] = useState<Prepared["questions"]>();
  const ask = useSingleSubmission({
    mutationFn: () => send<Prepared>(d, { action: "prepare", consent: true, item: source }, true),
    onSuccess: (r: Prepared) => set(r.questions),
  });
  return (
    <>
      {!!list?.length && (
        <div className="ds-inset" data-testid="discovery-proposed">
          {list.map((x) => (
            <div key={x.text} className="dn-do">
              <div>
                <strong>{x.text}</strong>
                <small>{x.why}</small>
              </div>
              <button
                type="button"
                className="btn"
                disabled={busy}
                aria-label={tr("add") + ": " + x.text}
                onClick={() => add(x.text, () => set((old) => old?.filter((y) => y !== x)))}
              >
                {tr("add")}
              </button>
            </div>
          ))}
        </div>
      )}
      {list && !list.length && <p role="status">{t("prepare.none")}</p>}
      {!list?.length && (
        <AskAi
          d={d}
          label={t("prepare")}
          working={ask.isPending ? t("prepare.busy") : undefined}
          run={() => ask.mutate(undefined)}
        />
      )}
      <ErrorNote error={ask.error} />
    </>
  );
}
