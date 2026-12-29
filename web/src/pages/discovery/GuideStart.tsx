import { useQuery } from "@tanstack/react-query";
import { discoveryAssistantApi } from "../../api/discoveryAssistantApi";
import { ErrorNote } from "../../components/ui";
import { fmtRelative } from "../../i18n/format";
import { useA } from "./assistant";
import type { Desk } from "./model";
import { hasPicture } from "./picture";
import { quickQuestions } from "./QuickAsk";
import { useTalkText } from "./useTalkText";

export type Scope = { own_notes: boolean; company: boolean };

/** Prima domanda: che cosa può leggere, con il consenso dato una volta per la conversazione, e le conversazioni salvate. */
export function GuideStart({
  d,
  scope,
  change,
  consent,
  allow,
  fill,
  open,
}: {
  d: Desk;
  scope: Scope;
  change: (s: Scope) => void;
  consent: boolean;
  allow: (v: boolean) => void;
  fill: (text: string) => void;
  open: (chat: string) => void;
}) {
  const t = useA();
  const tt = useTalkText();
  const chats = useQuery({
    queryKey: ["discovery", d.tenant, d.member, d.view.space.id, "chats"],
    queryFn: ({ signal }) => discoveryAssistantApi.chats(d.view.space.id, signal),
    gcTime: 0,
    retry: false,
  });
  const list = chats.data?.items ?? [];
  const own = d.view.sources.some((s) => s.private && s.mine);
  const start = d.edit && hasPicture(d) ? [tt("start")] : [];
  const examples = [...start, ...quickQuestions.map((k) => t(`chat.example.${k}`))];
  return (
    <>
      <p>{t("chat.what")}</p>
      {d.edit && <p>{tt("what")}</p>}
      <div className="ds-stack dn-tight">
        {examples.map((x) => (
          <button key={x} type="button" className="ds-link ds-fit" onClick={() => fill(x)}>
            {x}
          </button>
        ))}
      </div>
      <div>
        {own && (
          <label className="ds-check">
            <input
              type="checkbox"
              checked={scope.own_notes}
              onChange={(ev) => change({ ...scope, own_notes: ev.target.checked })}
            />
            {t("chat.own")}
          </label>
        )}
        <label className="ds-check">
          <input
            type="checkbox"
            checked={scope.company}
            onChange={(ev) => change({ ...scope, company: ev.target.checked })}
          />
          {t("chat.company")}
        </label>
        <label className="ds-check">
          <input type="checkbox" checked={consent} onChange={(ev) => allow(ev.target.checked)} />
          {t("chat.consent")}
        </label>
      </div>
      <ErrorNote error={chats.error} />
      {!!list.length && (
        <details>
          <summary>{t("chat.saved", { count: list.length })}</summary>
          {list.map((c) => (
            <button key={c.id} type="button" className="ds-trigger dn-row" onClick={() => open(c.id)}>
              <span>{c.title}</span>
              <small>{fmtRelative(c.at)}</small>
            </button>
          ))}
        </details>
      )}
    </>
  );
}
