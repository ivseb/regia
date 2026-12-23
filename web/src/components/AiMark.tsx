import { useEffect, useSyncExternalStore } from "react";
import { useQuery } from "@tanstack/react-query";
import { aiApi } from "../api/aiApi";
import { useT } from "../i18n/react";

// Conta solo le elaborazioni attive. Smontaggio, errore e annullamento liberano
// l'indicatore. Due operazioni contemporanee non si spengono a vicenda.
let active = 0;
const listeners = new Set<() => void>();
function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
function change(n: number) {
  active += n;
  listeners.forEach((f) => f());
}

export function AiMark({ busy = false }: { busy?: boolean }) {
  const t = useT();
  useEffect(() => {
    if (!busy) return;
    change(1);
    return () => change(-1);
  }, [busy]);
  return (
    <span
      aria-hidden="true"
      data-ai-mark={busy ? "busy" : "ready"}
      title={t("ai.live.hint")}
      className="inline-flex shrink-0 items-center gap-0.5 rounded border border-current px-1 align-middle text-[11px] leading-4 font-bold tracking-normal"
    >
      <svg
        className={busy ? "motion-safe:animate-spin" : undefined}
        width="12"
        height="12"
        viewBox="0 0 16 16"
        fill="currentColor"
      >
        <path d="M7 1Q7.8 7.3 14 8Q7.8 8.7 7 15Q6.3 8.7 0 8Q6.3 7.3 7 1M13 0L14 2L16 3L14 4L13 6L12 4L10 3L12 2Z" />
      </svg>
      AI
    </span>
  );
}

/** Con un modello della rete interna (local) dice anche se la richiesta sta aspettando il proprio turno. */
export function AiActivity({ background, local }: { background: boolean; local: boolean }) {
  const t = useT();
  const running = useSyncExternalStore(
    subscribe,
    () => active > 0,
    () => false,
  );
  const queue = useQuery({
    queryKey: ["ai-queue"],
    queryFn: aiApi.queue,
    enabled: running && local,
    refetchInterval: 3000,
    gcTime: 0,
    retry: false,
  });
  if (!running && !background) return null;
  const waiting = running && local && queue.data?.waiting ? queue.data : undefined;
  return (
    <div
      role="status"
      data-testid="ai-activity"
      className="flex items-center gap-2 border-b border-hair bg-sel px-4 py-1.5 text-[13px] font-medium text-fg print:hidden"
    >
      <span
        className="size-3 rounded-full border-2 border-accent border-t-transparent motion-safe:animate-spin"
        aria-hidden="true"
      />
      {waiting
        ? waiting.ahead
          ? t("ai.live.queued", { count: waiting.ahead })
          : t("ai.live.next")
        : background
          ? t("ai.live.background")
          : t("ai.live.running")}
    </div>
  );
}
