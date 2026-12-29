import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import type { Asked, PictureItem, Reply } from "../../api/discoveryAssistantApi";
import { useSingleSubmission } from "../../components/ui";
import { readDraft, writeDraft } from "../../lib/formDraft";
import { send, type Desk, type View } from "./model";
import { rootKey } from "./notebook";
import { replyOn, stopChange } from "./talk";

/** Ciò che si sta scrivendo resta nella sessione del browser: si ritrova dopo aver guardato un'altra voce. */
function useTyped(key: string) {
  const [text, set] = useState(() => readDraft<string>(key) ?? "");
  const write = (value: string) => {
    writeDraft(key, value || null);
    set(value);
  };
  return [text, write] as const;
}

/**
 * La risposta di chi guarda a una voce. Al lavoro ci pensa il server: cambiando voce o pagina continua, e tornando qui
 * si ritrova a che punto è.
 */
export function useReply(d: Desk, item: PictureItem) {
  const cache = useQueryClient();
  const [text, write] = useTyped(["discovery", d.member, d.view.space.id, "own", item.id].join(":"));
  const reply = replyOn(d.view.replies, item.id);
  const from = reply && { chat: reply.chat, seq: reply.exchange.seq };
  const refresh = () => cache.invalidateQueries({ queryKey: rootKey(d) });
  const ask = useSingleSubmission({
    mutationFn: (said: string) =>
      send<Asked>(
        d,
        { action: "ask", text: said, items: [item.id], reply: true, consent: true, chat: reply?.chat ?? "" },
        true,
      ),
    onSuccess: ({ chat, exchange }: Asked) => {
      const now: Reply = { item: item.id, chat: chat.id, exchange };
      cache.setQueryData<View>(
        rootKey(d),
        (old) => old && { ...old, replies: [...old.replies.filter((r) => r.item !== item.id), now] },
      );
      write("");
    },
    onSettled: refresh,
  });
  const stop = useSingleSubmission({
    mutationFn: () => send<{ stopped: boolean }>(d, stopChange(from!), true),
    onSuccess: (r: { stopped: boolean }) => {
      if (r.stopped) write(reply!.exchange.question);
    },
    onSettled: refresh,
  });
  return { text, write, reply, from, ask, stop };
}
