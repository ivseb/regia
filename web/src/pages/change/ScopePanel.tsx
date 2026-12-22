import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { changeApi, type ScopeTarget, type ChangeView } from "../../api/changeApi";
import { useFilteredPages } from "../../components/Pages";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { ErrorNote } from "../../components/ui";

const key = (r: ScopeTarget) =>
  [r.application, r.title, r.service, r.version, r.digest, r.environment].filter(Boolean).join(" · ");
function Targets({ rows }: { rows: ScopeTarget[] }) {
  const t = useT();
  const page = useFilteredPages(rows, (r) => [key(r)], 5);
  return (
    <>
      {page.controls}
      <ul className="m-0 list-none divide-y divide-hair p-0">
        {page.items.map((r, i) => (
          <li key={i} className="flex flex-wrap items-baseline gap-x-3 gap-y-1 py-1 text-[13px]">
            <strong>{r.application}</strong>
            {r.title && <span>{r.title}</span>}
            {r.service && <span>{r.service}</span>}
            <span className="font-semibold">{r.version || t("scale.scope.unbound")}</span>
            {r.digest && <code className="text-xs [overflow-wrap:anywhere]">{r.digest}</code>}
            {r.environment && <span>{r.environment}</span>}
            {r.origin && <span className="text-muted">{t(`scale.scope.${r.origin}`)}</span>}
          </li>
        ))}
      </ul>
    </>
  );
}
export function ScopePanel({ c, cab = false }: { c: ChangeView; cab?: boolean }) {
  const t = useT();
  const cache = useQueryClient();
  const s = c.scope!;
  const [confirm, choose] = useState<boolean>();
  const [reason, setReason] = useState("");
  const save = useMutation({
    mutationFn: () => changeApi.review(c.key, { revision: s.revision, stamp: s.stamp, confirm: !!confirm, reason }),
    onSuccess: (v) => {
      cache.setQueryData(["change", c.key], v);
      void cache.invalidateQueries({
        predicate: (q) =>
          ["element", "inbox", "change-calendar", "change-register", "cab-file", "approvals", "cab-inbox"].includes(
            String(q.queryKey[0]),
          ),
      });
      choose(undefined);
      setReason("");
    },
  });
  const last = s.history[0];
  const bound =
    last?.granted_at &&
    !last.legacy &&
    !s.review &&
    last.targets.some((x) => !x.version && s.targets.some((y) => y.application === x.application && y.version));
  const different = (a: ScopeTarget[], b: ScopeTarget[]) => {
    const before = new Set(b.map(key));
    return a.map(key).filter((k) => !before.has(k));
  };
  const added = s.review && last ? different(s.targets, last.targets) : [];
  const removed = s.review && last ? different(last.targets, s.targets) : [];
  return (
    <div data-testid="scope-panel" className="min-w-0 border-t border-hair pt-2 [overflow-wrap:anywhere]">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <strong>{t(s.review ? "scale.scope.current" : "scale.scope.scope")}</strong>
        {s.revision > 0 && !s.review && c.state !== "Registrato" && (
          <span className="text-muted">{t("scale.scope.revision", { n: s.revision })}</span>
        )}
      </div>
      {s.review && (
        <div role="status" className="my-1 border-l-2 border-flag pl-2 text-flag">
          {cab && <strong>{t("scale.scope.review")} </strong>}
          {t(s.review === "plan" ? "scale.scope.planChange" : `scale.scope.${s.review}`)}
          {!!added.length && (
            <div>
              {t("scale.scope.plus")} · {added.join(", ")}
            </div>
          )}
          {!!removed.length && (
            <div>
              {t("scale.scope.minus")} · {removed.join(", ")}
            </div>
          )}
        </div>
      )}
      <Targets rows={s.targets} />
      {!s.targets.length && <p className="my-1 text-muted">{t("scale.scope.none")}</p>}
      {s.targets.some((row) => !row.version) && <p className="my-1 text-xs text-muted">{t("scale.scope.first")}</p>}
      {bound && <p className="my-1 text-xs text-muted">{t("scale.scope.bound")}</p>}
      {last?.legacy && <p className="my-1 text-xs text-muted">{t("scale.scope.legacy")}</p>}

      {last && (
        <details className="text-[13px]">
          <summary className="touch-44 w-fit cursor-pointer py-1 text-accent">
            {t(s.history.length < s.revision ? "scale.scope.latest" : "scale.scope.log")} ({s.history.length})
          </summary>
          {s.history.map((r) => (
            <div key={r.revision} className="mb-2 border-l-2 border-hair pl-3">
              <b>{t("scale.scope.revision", { n: r.revision })}</b> ·{" "}
              {t(r.admin ? "scale.scope.admin" : r.granted_at ? "scale.scope.approved" : "scale.scope.sent")} ·{" "}
              {fmtDateTime(r.granted_at || r.submitted_at)} {r.by && " · " + r.by}
              {r.reason && <span className="text-flag"> · {t("scale.scope.expired")}</span>}
              {r.legacy && <div>{t("scale.scope.legacy")}</div>}
              <Targets rows={r.targets} />
            </div>
          ))}
        </details>
      )}
      {!cab && s.review && (s.may_reset || s.may_confirm) && (
        <div className="mt-2 flex flex-wrap items-center gap-2">
          {confirm === undefined ? (
            <>
              {s.may_reset && (
                <button type="button" className="btn touch-44" onClick={() => choose(false)}>
                  {t("scale.scope.reset")}
                </button>
              )}
              {s.may_confirm && (
                <button type="button" className="btn touch-44" onClick={() => choose(true)}>
                  {t("scale.scope.confirm")}
                </button>
              )}
            </>
          ) : (
            <>
              <label className="flex w-full flex-col gap-1">
                {t(confirm ? "scale.scope.confirm" : "scale.scope.reset")} · {t("scale.scope.reason")}
                <textarea
                  className="field"
                  rows={2}
                  maxLength={500}
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
              </label>
              <button
                type="button"
                className="btn btn-primary touch-44"
                disabled={!reason.trim() || save.isPending}
                onClick={() => save.mutate()}
              >
                {t("scale.scope.save")}
              </button>
              <button
                type="button"
                className="btn touch-44"
                disabled={save.isPending}
                onClick={() => choose(undefined)}
              >
                {t("scale.scope.back")}
              </button>
              <ErrorNote error={save.error} />
            </>
          )}
        </div>
      )}
    </div>
  );
}
