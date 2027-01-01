import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { aiApi, aiPatience } from "../../api/aiApi";
import { planScenarioApi, type Step, type Preview } from "../../api/planScenarioApi";
import { fmt, today } from "../../lib/calendar";
import { useT } from "../../i18n/react";
import type { ProjectPlan } from "../../api/projectsApi";
import { ErrorNote } from "../../components/ui";
import { AiMark } from "../../components/AiMark";
import { ScenarioPreview } from "./ScenarioPreview";
import { ScenarioSettings, field } from "./ScenarioSettings";
import { ScenarioSteps } from "./ScenarioSteps";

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
      const result = await planScenarioApi.suggest(refKey, { goal, consent, scenario }, abort.signal);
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
      const result = await planScenarioApi.compute(refKey, scenario, confirm);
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
            <ScenarioSettings
              delay={delay}
              busy={busy}
              move={move}
              days={days}
              parent={parent}
              phase={phase}
              from={from}
              options={options}
              parents={parents}
              phases={plan.phases}
              setMove={(value) => {
                reset();
                setMove(value);
              }}
              setDays={(value) => {
                reset();
                setDays(value);
              }}
              setParent={(value) => {
                reset();
                setParent(value);
                setPhase("");
              }}
              setPhase={(value) => {
                reset();
                setPhase(value);
              }}
              setFrom={(value) => {
                clear();
                setFrom(value);
              }}
              compute={compute}
            />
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
              <ScenarioSteps steps={steps} busy={busy} from={from} edit={edit} remove={remove} compute={compute} />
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
          {preview && <ScenarioPreview plan={plan} preview={preview} delay={delay} busy={busy} compute={compute} />}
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
