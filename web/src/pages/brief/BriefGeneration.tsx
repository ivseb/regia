import { AiMark } from "../../components/AiMark";
import { useEffect, useRef, useState } from "react";
import { ApiError } from "../../api";
import { readAIStream, type AIStatus } from "../../api/aiApi";
import type { Packet } from "./brief";
import { useT } from "../../i18n/react";

export type Output = { answer: unknown; usage?: { input: number; output: number; ms: number; usd?: number } };
type Stage = "preparing" | "generating" | "validating";
type Failure =
  "billing" | "cancelled" | "timeout" | "network" | "budget" | "disabled" | "incomplete" | "failed" | "limited";

function failure(e: unknown): Failure {
  if (e instanceof ApiError) {
    if (e.code === "ai.provider_billing") return "billing";
    if (e.code.startsWith("ai.budget_")) return "budget";
    if (e.code === "ai.brief_timeout" || e.status === 504 || e.params?.reason === "timeout") return "timeout";
    if (e.code === "ai.brief_incomplete") return "incomplete";
    if (e.code === "ai.stream_interrupted" || e.params?.reason === "network") return "network";
    if (e.status === 403 || e.code === "ai.disabled" || e.code === "ai.not_configured") return "disabled";
    if (e.status === 429 || e.params?.reason === "rate_limit") return "limited";
  }
  return e instanceof TypeError ? "network" : "failed";
}

export function useBriefGeneration() {
  const active = useRef<AbortController | null>(null);
  const [stage, show] = useState<Stage>();
  const [error, fail] = useState<Failure>();
  useEffect(() => () => active.current?.abort(), []);
  async function start({ tenant, sources, apps }: Packet, project: boolean) {
    if (active.current) return;
    const controller = new AbortController();
    const { signal } = controller;
    active.current = controller;
    fail(undefined);
    show("preparing");
    let reason: Failure = "cancelled";
    function stop(why: Failure) {
      if (!signal.aborted) {
        reason = why;
        controller.abort();
      }
    }
    // Server deadline is 150 s. A silent proxy must not leave the form locked.
    const limit = setTimeout(() => stop("timeout"), 165_000);
    let idle = setTimeout(() => stop("network"), 35_000);
    try {
      // The settings may have changed since the panel was opened. Only this
      // request checks availability. It contains no excerpts and costs nothing.
      const res = await fetch("/api/v1/ai/status", { signal, cache: "no-store" });
      if (!res.ok) throw new ApiError(res.status, "unknown", "");
      const status: AIStatus = await res.json();
      if (status.billing_paused?.drafts || (apps.length && status.billing_paused?.impacts)) {
        fail("billing");
        return;
      }
      if (!status.enabled || !status.features?.drafts || (apps.length && !status.features.impacts)) {
        fail("disabled");
        return;
      }
      if (status.budget?.state === "blocked") {
        fail("budget");
        return;
      }
      const response = await fetch("/api/v1/ai/brief", {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
        body: JSON.stringify({ tenant, sources, apps, project }),
        signal,
      });
      const result = await readAIStream<Output, { stage: Stage | "heartbeat" }>(response, ({ stage }) => {
        if (signal.aborted) return;
        clearTimeout(idle);
        idle = setTimeout(() => stop("network"), 35_000);
        if (stage === "preparing" || stage === "generating" || stage === "validating") show(stage);
      });
      signal.throwIfAborted();
      if (!result.answer) {
        fail("incomplete");
        return;
      }
      return result;
    } catch (e) {
      fail(signal.aborted ? reason : failure(e));
    } finally {
      clearTimeout(limit);
      clearTimeout(idle);
      active.current = null;
      show(undefined);
    }
  }
  return { start, stage, error, reset: () => fail(undefined), cancel: () => active.current?.abort() };
}

export function GenerationProgress({ stage, cancel }: { stage: Stage; cancel: () => void }) {
  const t = useT();
  const [elapsed, setElapsed] = useState(0);
  useEffect(() => {
    const start = Date.now();
    const tick = setInterval(() => setElapsed(Math.floor((Date.now() - start) / 1000)), 1000);
    return () => clearInterval(tick);
  }, []);
  return (
    <div className="flex flex-col gap-2 rounded-lg border border-accent bg-sel p-3" data-testid="brief-progress">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <strong role="status">{t(`work.br.gen.${stage}`)}</strong>
        <AiMark busy />
        <span className="tabular-nums" role="timer">
          {t("work.br.gen.elapsed", { n: elapsed })}
        </span>
      </div>
      <progress className="w-full" aria-label={t(`work.br.gen.${stage}`)} />
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-muted">{t(elapsed >= 30 ? "work.br.gen.slow" : "work.br.gen.wait")}</span>
        <button className="btn touch-44" type="button" onClick={cancel}>
          {t("work.br.gen.cancel")}
        </button>
      </div>
    </div>
  );
}
