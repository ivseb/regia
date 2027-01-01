import { Fragment, type ReactNode } from "react";
import type { Notification } from "../../../api";
import { useMe } from "../../../shell";
import { useT } from "../../../i18n/react";
import type { Key, Params } from "../../../i18n/core";
import { str } from "./groups";

/** Chi ha solo il portale (membri «requester», shell.tsx): niente menu interni, frasi da richiedente. */
export function usePortalOnly(): boolean {
  return useMe().data?.active_tenant?.member_type === "requester";
}

const TONE: Record<string, string> = {
  b: "font-semibold",
  d: "font-semibold text-danger",
  f: "font-semibold text-flag",
};

/**
 * Frase del catalogo con pezzi di JSX (`slots`) e con tre segni di enfasi: <b>…</b> grassetto,
 * <d>…</d> grassetto rosso, <f>…</f> grassetto arancio. Come <Trans>, ma con questi segni.
 */
export function Rich({ k, params, slots }: { k: Key; params?: Params; slots?: Record<string, ReactNode> }) {
  const t = useT();
  const keep: Params = { ...params };
  for (const name of Object.keys(slots ?? {})) keep[name] = `{${name}}`;
  const fill = (text: string) =>
    text.split(/(\{\w+\})/g).map((p, i) => {
      const m = /^\{(\w+)\}$/.exec(p);
      return m && slots && m[1] in slots ? (
        <Fragment key={i}>{slots[m[1]]}</Fragment>
      ) : (
        <Fragment key={i}>{p}</Fragment>
      );
    });
  return (
    <>
      {t(k, keep)
        .split(/(<[bdf]>.*?<\/[bdf]>)/g)
        .map((part, i) => {
          const m = /^<([bdf])>(.*)<\/\1>$/.exec(part);
          return m ? (
            <span key={i} className={TONE[m[1]]}>
              {fill(m[2])}
            </span>
          ) : (
            <Fragment key={i}>{fill(part)}</Fragment>
          );
        })}
    </>
  );
}

// La chiave, la persona e la citazione si compongono allo stesso modo in tutte le aree.
export function useNotificationText(n: Notification) {
  const t = useT();
  const portal = usePortalOnly();
  const key = n.element_key ? (
    <span className="font-mono text-[12.5px] font-medium text-accent">{n.element_key}</span>
  ) : n.kind === "approval" && n.payload.title ? (
    <span className="font-semibold">{str(n.payload.title)}</span>
  ) : (
    t("work.notifications.anItem")
  ); // un trasferimento tra due aree
  const actor = <span className="font-semibold">{n.actor_name}</span>;
  const by = <span className="text-muted"> · {n.actor_name}</span>;
  const p = n.payload;
  const quote = p.quote ? (
    <span className="text-muted">{t("work.notifications.quote", { quote: str(p.quote) })}</span>
  ) : null;
  const message = (k: string, params?: Params, slots?: Record<string, ReactNode>) => (
    <Rich k={`work.notifications.${k}` as Key} params={params} slots={{ actor, key, by, quote, ...slots }} />
  );
  const event = str(p.event);
  return { n, p, event, portal, t, actor, key, by, quote, message };
}
export type NotificationText = ReturnType<typeof useNotificationText>;
