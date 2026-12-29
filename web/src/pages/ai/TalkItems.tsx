import { useEffect, useRef, useState } from "react";
import { useQueries } from "@tanstack/react-query";
import { useRouterState } from "@tanstack/react-router";
import { api } from "../../api";
import type { ChatMessage } from "../../api/aiApi";
import { EntitySelect } from "../../components/select";
import { useT } from "../../i18n/react";
import { addItems, itemOfPath, MAX_ITEMS } from "./items";

/**
 * Gli elementi di cui si parla nella chat. Si parte da quelli scelti in una lista o, se non ce ne
 * sono, dall'elemento della pagina aperta. Dopo, cambiare pagina non cambia la conversazione: la
 * pagina nuova si aggiunge solo se la persona lo chiede. Riaprendo una conversazione tornano gli
 * elementi della sua ultima domanda.
 */
export function useTalkItems(
  asked: string[] | undefined,
  conv: { conversation: { id: string }; messages: ChatMessage[] } | undefined,
) {
  const page = itemOfPath(useRouterState({ select: (s) => s.location.pathname }));
  const [items, setItems] = useState<string[]>(() => (asked?.length ? asked : page ? [page] : []));
  useEffect(() => {
    if (asked?.length) setItems((have) => addItems(asked, have));
  }, [asked]);
  const restored = useRef("");
  const id = conv?.conversation.id;
  useEffect(() => {
    if (!conv || !id || restored.current === id) return;
    restored.current = id;
    const last = conv.messages.filter((m) => m.role === "user").at(-1);
    setItems((last?.refs ?? []).map((r) => r.key));
  }, [conv, id]);
  return {
    items,
    page,
    add: (item: string) => setItems((have) => addItems(have, [item])),
    remove: (item: string) => setItems((have) => have.filter((x) => x !== item)),
    /** La conversazione nata adesso tiene gli elementi scelti, senza rileggerli dai messaggi. */
    keep: (conversation: string) => {
      restored.current = conversation;
    },
  };
}

/** Gli elementi scelti, sempre in vista sopra la casella, e «Tiriamo le somme» quando c'è di che. */
export function TalkItems({
  talk,
  onSumUp,
}: {
  talk: ReturnType<typeof useTalkItems>;
  onSumUp?: (question: string) => void;
}) {
  const t = useT();
  const { items, page } = talk;
  const found = useQueries({
    queries: items.map((item) => ({
      queryKey: ["element", item],
      queryFn: () => api.element(item),
      staleTime: 60_000,
    })),
  });
  const known = found.map((f) => f.data?.element);
  const pageIn = items.includes(page) || known.some((el) => el?.key === page);
  const full = items.length >= MAX_ITEMS;
  return (
    <div className="flex flex-col gap-1.5" data-testid="talk-items">
      {items.length > 0 && (
        <>
          <span className="text-[12.5px] text-muted">{t("ai.items.title")}</span>
          <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
            {items.map((item, i) => {
              const name = known[i] ? `${known[i].key} ${known[i].title}` : item;
              return (
                <li
                  key={item}
                  className="flex min-w-0 max-w-full items-center gap-1 border border-accent bg-sel px-2 text-[12.5px]"
                >
                  <span className="truncate">{name}</span>
                  <button
                    type="button"
                    className="min-h-[28px] min-w-[24px] font-bold"
                    aria-label={t("ai.items.remove", { name })}
                    onClick={() => talk.remove(item)}
                  >
                    ×
                  </button>
                </li>
              );
            })}
          </ul>
        </>
      )}
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[12.5px]">
        {!full && (
          <EntitySelect
            kind="element"
            className="field w-auto py-1 text-[12.5px]"
            aria-label={t(items.length ? "ai.items.addMore" : "ai.items.add")}
            placeholder={t(items.length ? "ai.items.addMore" : "ai.items.add")}
            value=""
            onChange={(v) => v && talk.add(v)}
          />
        )}
        {page && !pageIn && !full && (
          <button type="button" className="text-accent underline" onClick={() => talk.add(page)}>
            {t("ai.items.addPage", { key: page })}
          </button>
        )}
        {onSumUp && items.length > 0 && (
          <button type="button" className="text-accent underline" onClick={() => onSumUp(t("ai.items.sumUpAsk"))}>
            {t("ai.items.sumUp")}
          </button>
        )}
      </div>
    </div>
  );
}

const STARTERS = ["ai.items.start.gaps", "ai.items.start.ways", "ai.items.start.next"] as const;

/** Tre modi per cominciare a ragionare sugli elementi scelti. */
export function Starters({ onPick }: { onPick: (question: string) => void }) {
  const t = useT();
  return (
    <div className="flex flex-col items-start gap-1.5">
      {STARTERS.map((key) => (
        <button key={key} type="button" className="btn py-1 text-left" onClick={() => onPick(t(key))}>
          {t(key)}
        </button>
      ))}
    </div>
  );
}
