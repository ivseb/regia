import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { aiApi, aiPatience } from "../../api/aiApi";
import { call } from "../../http";
import { fmt, today } from "../../lib/calendar";
import { useT } from "../../i18n/react";
import type { ProjectPlan } from "../../api/projectsApi";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { AiMark } from "../../components/AiMark";

type Step = { title: string; effort: number; after: number; milestone: boolean; reason?: string };
type Suggestion = { steps: Step[]; advice: string };
type Preview = {
  fingerprint: string;
  finish: string;
  late: number;
  outside: boolean;
  capacity: number;
  lines: {
    title: string;
    start: string;
    end: string;
    original_start?: string;
    original_end?: string;
    overlap?: boolean;
  }[];
};

// Le barre usano la stessa scala per tutte le righe dell’anteprima.
function timeline(lines: Preview["lines"]) {
  const starts = lines.map((l) => Date.parse(l.original_start ?? l.start));
  const origin = Math.min(...starts);
  const day = 86_400_000;
  const span = Math.max(...lines.map((l) => Date.parse(l.end))) + day - origin;
  return (start: string, end: string) => ({
    marginLeft: `${(100 * (Date.parse(start) - origin)) / span}%`,
    width: `${(100 * (Date.parse(end) - Date.parse(start) + day)) / span}%`,
  });
}

const range = (s: string, e: string) => (s === e ? s : s + " – " + e);
const field = "flex min-w-0 flex-col gap-1 text-[13px]";
const row = "grid grid-cols-[repeat(auto-fit,minmax(min(100%,14rem),1fr))] gap-3";
type Props = { plan: ProjectPlan; refKey: string; invalidate: () => Promise<void> };

export function PlanScenario({ plan, refKey, invalidate }: Props) {
  const t = useT();
  const status = useQuery({ queryKey: ["ai-status"], queryFn: aiApi.status, staleTime: 60_000 });
  const ai = !!status.data?.enabled && !!status.data.features?.plan;
  const blocked = status.data?.budget?.state === "blocked";
  const open = plan.items.filter((i) => !i.restricted && !["done", "cancelled"].includes(i.state_category));
  const options = open.filter((i) => i.start && i.end);
  const parents = open.filter((i) => i.kind === "work_package" && i.delivery_mode === "waterfall");
  const [mode, setMode] = useState<"delay" | "plan" | null>(null);
  const [move, setMove] = useState("");
  const [parent, setParent] = useState("");
  const [phase, setPhase] = useState("");
  const [days, setDays] = useState(5);
  const [from, setFrom] = useState(() => [fmt(today()), plan.project.start ?? ""].sort()[1]);
  const [goal, setGoal] = useState("");
  const [consent, setConsent] = useState(false);
  const [steps, setSteps] = useState<Step[]>([]);
  const [advice, setAdvice] = useState("");
  const [preview, setPreview] = useState<Preview>();
  const [error, setError] = useState<unknown>();
  const [working, setWorking] = useState<"model" | "preview" | "save">();
  const [saved, setSaved] = useState(false);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  const delay = mode === "delay";
  const busy = !!working;
  const url = `/projects/${encodeURIComponent(refKey)}/plan/`;
  const scenario = delay ? { move: move || options[0]?.id, days } : { steps, from, phase, parent };
  const clear = () => {
    setError(undefined);
    setPreview(undefined);
    setSaved(false);
  };
  const reset = () => {
    clear();
    setAdvice("");
    setSteps([]);
    setConsent(false);
  };
  const edit = (index: number, patch: Partial<Step>) => {
    clear();
    setSteps(steps.map((s, i) => (i === index ? { ...s, ...patch } : s)));
  };
  const remove = (index: number) => {
    clear();
    setSteps(
      steps
        .filter((_, i) => i !== index)
        .map((s) => ({
          ...s,
          after: s.after === index + 1 ? steps[index].after : s.after > index + 1 ? s.after - 1 : s.after,
        })),
    );
  };
  const generate = async () => {
    const abort = new AbortController();
    controller.current = abort;
    const timeout = window.setTimeout(() => abort.abort("timeout"), aiPatience);
    setWorking("model");
    setError(undefined);
    try {
      const result = await call<Suggestion>(
        "POST",
        url + "suggest",
        { goal, consent, scenario },
        undefined,
        abort.signal,
      );
      if (abort.signal.aborted) return;
      setAdvice(result.advice);
      if (!delay) {
        setSteps(result.steps);
        setPreview(undefined);
      }
    } catch (e) {
      if (!abort.signal.aborted) setError(e);
      else if (abort.signal.reason === "timeout") setError(new Error(t("ai.plan.timeout")));
    } finally {
      clearTimeout(timeout);
      controller.current = null;
      setWorking(undefined);
      setConsent(false);
    }
  };
  const compute = async (confirm?: string) => {
    setWorking(confirm ? "save" : "preview");
    setError(undefined);
    try {
      const result = await call<Preview>("POST", url + "scenario", { scenario, confirm });
      if (confirm) {
        setMode(null);
        reset();
        setSaved(true);
        await invalidate();
      } else setPreview(result);
    } catch (e) {
      setPreview(undefined);
      setError(e);
    } finally {
      setWorking(undefined);
    }
  };
  const bar = preview && timeline(preview.lines);
  if (!plan.can_edit || ["done", "cancelled"].includes(plan.project.state_category) || (!ai && !options.length))
    return null;
  const active = delay ? options.length > 0 : ai && mode === "plan";
  return (
    <section className="flex min-w-0 flex-col gap-3" data-testid="plan-scenario">
      <div className="flex flex-wrap items-center gap-2">
        {ai && (
          <button
            type="button"
            className="btn"
            aria-expanded={mode === "plan"}
            disabled={busy || blocked}
            onClick={() => {
              reset();
              setMode(mode === "plan" ? null : "plan");
            }}
          >
            <AiMark /> {t("ai.plan.title")}
          </button>
        )}
        {options.length > 0 && (
          <button
            type="button"
            className="btn"
            aria-expanded={delay}
            disabled={busy}
            onClick={() => {
              reset();
              setMode(delay ? null : "delay");
            }}
          >
            {t("ai.plan.delay")}
          </button>
        )}
        {ai && blocked && <span className="text-[13px] text-muted">{t("ai.plan.unavailable")}</span>}
        {saved && (
          <span role="status" className="text-ok">
            {t("ai.plan.saved")}
          </span>
        )}
      </div>
      {active && (
        <div className="flex min-w-0 flex-col gap-3 rounded border border-hair bg-side/40 p-3 [overflow-wrap:anywhere]">
          <p className="m-0 text-[13px] text-muted">{delay ? t("ai.plan.delayHelp") : t("ai.plan.help")}</p>
          <fieldset className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0" disabled={busy}>
            <div className={row}>
              {delay ? (
                <>
                  <label className={field}>
                    {t("ai.plan.voice")}
                    <Select
                      className="field"
                      disabled={busy}
                      value={move || options[0]?.id}
                      onChange={(e) => {
                        reset();
                        setMove(e.target.value);
                      }}
                    >
                      {options.map((i) => (
                        <option key={i.id} value={i.id}>
                          {i.key} · {i.title}
                        </option>
                      ))}
                    </Select>
                  </label>
                  <label className={field}>
                    {t("ai.plan.days")}
                    <input
                      type="number"
                      className="field"
                      min={1}
                      max={365}
                      value={days || ""}
                      onChange={(e) => {
                        reset();
                        setDays(Number(e.target.value));
                      }}
                    />
                  </label>
                </>
              ) : (
                <>
                  <label className={field}>
                    {t("ai.plan.parent")}
                    <Select
                      className="field"
                      disabled={busy}
                      value={parent}
                      onChange={(e) => {
                        reset();
                        setParent(e.target.value);
                        setPhase("");
                      }}
                    >
                      <option value="">{t("ai.plan.root")}</option>
                      {parents.map((i) => (
                        <option key={i.id} value={i.id}>
                          {i.key} · {i.title}
                        </option>
                      ))}
                    </Select>
                  </label>
                  {!parent && (
                    <label className={field}>
                      {t("ai.plan.phase")}
                      <Select
                        className="field"
                        disabled={busy}
                        value={phase}
                        onChange={(e) => {
                          reset();
                          setPhase(e.target.value);
                        }}
                      >
                        <option value="">{t("ai.plan.none")}</option>
                        {plan.phases
                          .filter((p) => !p.frozen && !["approved", "pending"].includes(p.gate_status))
                          .map((p) => (
                            <option key={p.id} value={p.id}>
                              {p.name}
                            </option>
                          ))}
                      </Select>
                    </label>
                  )}
                  <label className={field}>
                    {t("ai.plan.from")}
                    <input
                      type="date"
                      className="field"
                      value={from}
                      onChange={(e) => {
                        clear();
                        setFrom(e.target.value);
                      }}
                    />
                  </label>
                </>
              )}
            </div>
            {delay && (
              <button
                type="button"
                className="btn self-start"
                disabled={days < 1 || days > 365 || !Number.isInteger(days)}
                onClick={() => compute()}
              >
                {t("ai.plan.check")}
              </button>
            )}
            {ai && !blocked && (!delay || preview) && !steps.length && (
              <>
                <label className={field}>
                  {t("ai.plan.goal")}
                  <textarea
                    className="field"
                    rows={2}
                    maxLength={2000}
                    value={goal}
                    onChange={(e) => setGoal(e.target.value)}
                  />
                </label>
                <label className="flex items-start gap-2 text-[13px]">
                  <input
                    type="checkbox"
                    className="mt-1 shrink-0"
                    checked={consent}
                    onChange={(e) => setConsent(e.target.checked)}
                  />
                  {t("ai.plan.send")}
                </label>
                <button
                  type="button"
                  className="btn btn-primary self-start"
                  disabled={!consent || busy || (!delay && !from)}
                  onClick={generate}
                >
                  <AiMark busy={working === "model"} /> {delay ? t("ai.plan.recover") : t("ai.plan.generate")}
                </button>
              </>
            )}
            {advice && (
              <p className="m-0 whitespace-pre-line border-l-2 border-accent pl-3 text-[13px]">
                <AiMark /> {advice}
              </p>
            )}
            {steps.length > 0 && (
              <>
                <strong>{t("ai.plan.edit")}</strong>
                {steps.map((s, i) => (
                  <div key={i} className="flex flex-col gap-1 border-t border-hair py-2">
                    <div className="flex flex-wrap items-end gap-2">
                      <label className={field + " flex-[2_1_15rem]"}>
                        {i + 1} · {s.milestone ? t("ai.plan.milestone") : t("ai.plan.item")}
                        <input
                          className="field"
                          value={s.title}
                          maxLength={180}
                          onChange={(e) => edit(i, { title: e.target.value })}
                        />
                      </label>
                      {!s.milestone && (
                        <label className={field}>
                          {t("ai.plan.effort")}
                          <input
                            type="number"
                            className="field w-32"
                            min={1}
                            max={120}
                            value={s.effort || ""}
                            onChange={(e) => edit(i, { effort: Number(e.target.value) })}
                          />
                        </label>
                      )}
                      <label className={field + " flex-[1_1_12rem]"}>
                        {t("ai.plan.deps")}
                        <Select
                          className="field"
                          disabled={busy}
                          value={String(s.after)}
                          onChange={(e) => edit(i, { after: Number(e.target.value) })}
                        >
                          <option value="0">{t("ai.plan.independent")}</option>
                          {steps.slice(0, i).map((v, n) => (
                            <option key={n} value={n + 1}>
                              {n + 1} · {v.title}
                            </option>
                          ))}
                        </Select>
                      </label>
                      <button type="button" className="btn" onClick={() => remove(i)}>
                        {t("ai.plan.remove")}
                      </button>
                    </div>
                    {s.reason && <span className="text-[12.5px] text-muted">{s.reason}</span>}
                  </div>
                ))}
                <button
                  type="button"
                  className="btn self-start"
                  disabled={
                    !from ||
                    steps.some(
                      (s) =>
                        !s.title.trim() ||
                        (!s.milestone && (!Number.isInteger(s.effort) || s.effort < 1 || s.effort > 120)),
                    )
                  }
                  onClick={() => compute()}
                >
                  {t("ai.plan.check")}
                </button>
              </>
            )}
          </fieldset>
          {working === "model" && (
            <div className="flex flex-wrap items-center gap-2" role="status">
              {t("ai.plan.wait")}
              <button type="button" className="btn" onClick={() => controller.current?.abort()}>
                {t("ai.plan.cancel")}
              </button>
            </div>
          )}
          {preview && (
            <div
              className="flex flex-col gap-2 rounded border border-rule bg-bg p-3 text-[13px]"
              data-testid="plan-compare"
            >
              <strong>{t("ai.plan.compare")}</strong>
              {preview.lines.map((l, i) => (
                <div key={i} className="flex flex-wrap items-baseline gap-x-4 gap-y-1 border-b border-hair pb-2">
                  <b className="min-w-0 flex-[1_1_13rem]">{l.title}</b>
                  {l.original_start && l.original_end && (
                    <span className="text-muted">
                      {t("ai.plan.old")} · {range(l.original_start, l.original_end)}
                    </span>
                  )}
                  <span className="text-accent">
                    {t("ai.plan.new")} · {range(l.start, l.end)}
                  </span>
                  {bar && (
                    <div
                      aria-hidden="true"
                      className="flex basis-full flex-col gap-0.5 overflow-hidden rounded-sm bg-side"
                    >
                      {l.original_start && l.original_end && (
                        <div
                          className="h-1.5 min-w-0.5 rounded-sm bg-muted"
                          style={bar(l.original_start, l.original_end)}
                        />
                      )}
                      <div className="h-2 min-w-0.5 rounded-sm bg-accent" style={bar(l.start, l.end)} />
                    </div>
                  )}
                  {l.overlap && <span className="basis-full text-flag">{t("ai.plan.overlap")}</span>}
                </div>
              ))}
              <b>
                {t("ai.plan.finish")} · {preview.finish}
                {plan.project.target && ` · ${t("ai.plan.target")} ${plan.project.target}`}
              </b>
              {preview.late > 0 && <span className="text-flag">{t("ai.plan.late", { n: preview.late })}</span>}
              {preview.outside && <span className="text-flag">{t("ai.plan.outside")}</span>}
              {!delay && (
                <span>{preview.capacity ? t("ai.plan.capacity", { n: preview.capacity }) : t("ai.plan.fallback")}</span>
              )}
              {plan.baseline && <span className="text-muted">{t("ai.plan.baseline")}</span>}
              <button
                type="button"
                className="btn btn-primary self-start"
                disabled={busy}
                onClick={() => compute(preview.fingerprint)}
              >
                {t("ai.plan.confirm")}
              </button>
            </div>
          )}
          <ErrorNote error={error} />
          <button
            type="button"
            className="btn self-start"
            disabled={busy}
            onClick={() => {
              reset();
              setMode(null);
            }}
          >
            {t("ai.plan.close")}
          </button>
        </div>
      )}
    </section>
  );
}
