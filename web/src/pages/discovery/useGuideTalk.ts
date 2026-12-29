import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  discoveryAssistantApi,
  type Asked,
  type Chat,
  type ChatAnswer,
  type Exchange,
} from "../../api/discoveryAssistantApi";
import { useSingleSubmission } from "../../components/ui";
import { readDraft, writeDraft } from "../../lib/formDraft";
import { send, type Desk } from "./model";
import { stopChange } from "./talk";

type Talk = { chat: Chat; exchanges: Exchange[] };

/** La conversazione aperta resta nella sessione del browser, così si ritrova cambiando pagina. */
export function useGuideTalk(d: Desk) {
  const cache = useQueryClient();
  const root = ["discovery", d.tenant, d.member, d.view.space.id];
  const draft = ["discovery", d.member, d.view.space.id, "chat"].join(":");
  const [id, setId] = useState(() => readDraft<string>(draft) ?? "");
  const open = (chat: string) => {
    writeDraft(draft, chat || null);
    setId(chat);
  };
  const key = (chat: string) => [...root, "chat", chat];
  const talk = useQuery({
    queryKey: key(id),
    enabled: !!id,
    queryFn: ({ signal }) => discoveryAssistantApi.chat(d.view.space.id, id, signal),
    retry: false,
    // L'AI risponde per conto suo: si guarda se ha finito.
    refetchInterval: (q) => (q.state.data?.exchanges.at(-1)?.answer.state === "running" ? 1500 : false),
  });
  const keep = (r: Asked) => {
    cache.setQueryData<Talk>(key(r.chat.id), (old) => ({
      chat: r.chat,
      exchanges: [...(old?.exchanges ?? []).filter((x) => !x.answer.state), r.exchange],
    }));
    open(r.chat.id);
    void cache.invalidateQueries({ queryKey: [...root, "chats"] });
  };
  /** Segna com'è finita la bozza dell'ultima risposta, senza rileggere la conversazione. */
  const settle = (answer: Pick<ChatAnswer, "closed" | "saved">) =>
    cache.setQueryData<Talk>(
      key(id),
      (old) =>
        old && {
          ...old,
          exchanges: old.exchanges.map((x, i) =>
            i === old.exchanges.length - 1 ? { ...x, answer: { ...x.answer, ...answer } } : x,
          ),
        },
    );
  const remove = useSingleSubmission({
    mutationFn: () => discoveryAssistantApi.deleteChat(d.view.space.id, id),
    onSuccess: () => {
      open("");
      void cache.invalidateQueries({ queryKey: [...root, "chats"] });
    },
  });
  /** Interrompe la domanda in attesa; se era la prima, la conversazione non c'è più. */
  const stop = useSingleSubmission({
    mutationFn: (x: Exchange) => send<{ stopped: boolean }>(d, stopChange({ chat: id, seq: x.seq }), true),
    onSuccess: (r: { stopped: boolean }) => {
      if (r.stopped && talk.data?.exchanges.length === 1) open("");
      return cache.invalidateQueries({ queryKey: [...root, "chat"] });
    },
  });
  return { id, open, talk, keep, settle, remove, stop };
}
