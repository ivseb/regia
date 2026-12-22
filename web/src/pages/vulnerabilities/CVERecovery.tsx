import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../../api";
import { useT } from "../../i18n/react";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";

type Gap = { id: string; started_at: string; resumed_at: string | null; checked_at?: string };
type Receipt = { id: string; event_id: string; received_at: string; occurred_at: string; attempts: number };
type Manifest = { retention_days: number; replay: string; expected: string[]; none: boolean };
type Source = Manifest & { service_id: string; service: string; source: string; kind: string; received: Receipt[] };
type Check = { sources: Source[]; evidence?: string; checked_at?: string; checked_by?: string };
type Draft = { retention: string; replay: string; events: string; none: boolean };
const url = "/tenant/cve-gaps";
const date = (d: string) => new Date(d).toLocaleString();

function compare(f: Source, draft?: Draft) {
  const values = draft ?? {
    retention: String(f.retention_days || ""),
    replay: f.replay,
    events: f.expected?.join("\n") ?? "",
    none: f.none,
  };
  const expected = values.none
    ? []
    : values.events
        .split("\n")
        .map((v) => v.trim())
        .filter(Boolean);
  const known = new Set(f.received.map((r) => r.event_id));
  const pending = new Set(expected);
  const duplicate = pending.size !== expected.length;
  const missing = expected.filter((k) => !known.has(k));
  const extra = Array.from(known).filter((k) => !pending.has(k));
  const days = Number(values.retention);
  const ok =
    days > 0 &&
    days <= 36500 &&
    Number.isInteger(days) &&
    values.replay !== "" &&
    !missing.length &&
    !extra.length &&
    !duplicate &&
    (values.none || (values.replay !== "none" && expected.length > 0));
  const manifest = {
    service_id: f.service_id,
    source: f.source,
    kind: f.kind,
    retention_days: days,
    replay: values.replay,
    expected,
    none: values.none,
  };
  return { values, manifest, missing, extra, duplicate, ok };
}

function Reconciliation({ gap }: { gap: Gap }) {
  const t = useT();
  const qc = useQueryClient();
  const [note, setNote] = useState("");
  const [none, setNone] = useState(false);
  const [inputs, setInputs] = useState<Record<string, Draft>>({});
  const endpoint = url + "/" + gap.id;
  const q = useQuery({ queryKey: ["cve-profile", "recovery", gap.id], queryFn: () => call<Check>("GET", endpoint) });
  const checks = (q.data?.sources ?? []).map((f) => {
    const key = JSON.stringify([f.service_id, f.source, f.kind]);
    return { f, key, ...compare(f, inputs[key]) };
  });
  const save = useMutation({
    mutationFn: () =>
      call<void>("POST", endpoint, {
        evidence: note.trim(),
        no_sources: !checks.length && none,
        sources: checks.map((c) => c.manifest),
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["cve-profile"] }),
  });
  if (!q.data) return q.isPending ? <span role="status">{t("proof.loading")}</span> : <ErrorNote error={q.error} />;
  const locked = !!q.data.checked_at;
  const ready = checks.length ? checks.every((c) => c.ok) : none;
  return (
    <div className="flex min-w-0 flex-col gap-3 [overflow-wrap:anywhere]">
      <span>{t("proof.scope")}</span>
      {!locked && (
        <div className="flex flex-wrap items-center gap-3">
          <Link to="/settings/links">{t("adoption.receipts")}</Link>
          <button type="button" className="btn" disabled={q.isFetching} onClick={() => void q.refetch()}>
            {t("proof.refresh")}
          </button>
        </div>
      )}
      {checks.map(({ f, key, values, missing, extra, duplicate, ok }) => {
        const change = (patch: Partial<Draft>) => setInputs({ ...inputs, [key]: { ...values, ...patch } });
        return (
          <fieldset
            key={key}
            className="flex min-w-0 flex-col gap-2 border border-hair p-3"
            disabled={locked || save.isPending}
          >
            <legend className="font-semibold">
              {f.service} · {f.source} · {f.kind}
            </legend>
            <div className="grid gap-3 sm:grid-cols-2">
              <label className="flex min-w-0 flex-col gap-1">
                {t("proof.retention")}
                <input
                  type="number"
                  className="field"
                  min={1}
                  max={36500}
                  value={values.retention}
                  onChange={(e) => change({ retention: e.target.value })}
                />
              </label>
              <label className="flex min-w-0 flex-col gap-1">
                {t("proof.replay")}
                <Select
                  className="field"
                  disabled={locked}
                  value={values.replay}
                  onChange={(e) => change({ replay: e.target.value })}
                >
                  <option value="">{t("proof.select")}</option>
                  {(["manual", "automatic", "none"] as const).map((v) => (
                    <option key={v} value={v}>
                      {t(`proof.${v}`)}
                    </option>
                  ))}
                </Select>
              </label>
            </div>
            {!values.none && (
              <label className="flex min-w-0 flex-col gap-1">
                {t("proof.expected")}
                <textarea
                  className="field font-mono"
                  value={values.events}
                  onChange={(e) => change({ events: e.target.value })}
                />
              </label>
            )}
            {!f.received.length && (
              <label>
                <input type="checkbox" checked={values.none} onChange={(e) => change({ none: e.target.checked })} />{" "}
                {t("proof.noEvents")}
              </label>
            )}
            <details>
              <summary className="cursor-pointer">{t("proof.received", { n: f.received.length })}</summary>
              {f.received.map((r) => (
                <p key={r.id} className="my-2 flex flex-col gap-1 text-[13px]">
                  <code>{r.event_id}</code>
                  <span>{t("proof.eventTime", { event: date(r.occurred_at), received: date(r.received_at) })}</span>
                  <span>{t("proof.receipt", { id: r.id, attempts: r.attempts })}</span>
                </p>
              ))}
            </details>
            {duplicate && <span className="text-flag">{t("proof.duplicate")}</span>}
            {!!missing.length && (
              <span className="text-flag">{t("proof.missingEvents", { ids: missing.join(", ") })}</span>
            )}
            {!!extra.length && <span className="text-flag">{t("proof.extraEvents", { ids: extra.join(", ") })}</span>}
            {ok && <strong className="text-ok">{t("proof.matched", { n: f.received.length })}</strong>}
          </fieldset>
        );
      })}
      {locked ? (
        <span>
          {t("proof.checked", { at: date(q.data.checked_at!), who: q.data.checked_by ?? "—" })} · {q.data.evidence}
        </span>
      ) : (
        <>
          {!checks.length && (
            <label>
              <input type="checkbox" checked={none} onChange={(e) => setNone(e.target.checked)} />{" "}
              {t("proof.noneAvailable")}
            </label>
          )}
          <label className="flex flex-col gap-1">
            {t("proof.evidence")}
            <input className="field" value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
          </label>
          <button
            type="button"
            className="btn self-start"
            disabled={!ready || note.trim().length < 5 || save.isPending || q.isFetching || q.isError}
            onClick={() => save.mutate()}
          >
            {t("adoption.confirm")}
          </button>
          <ErrorNote error={save.error ?? q.error} />
        </>
      )}
    </div>
  );
}

export function Recovery({ gap }: { gap: Gap }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  return (
    <section className="flex min-w-0 flex-col gap-2 border-l-4 border-flag px-3 py-1">
      <strong>
        {t("adoption.gap")} · {date(gap.started_at)} – {gap.resumed_at ? date(gap.resumed_at) : t("adoption.paused")}
      </strong>
      {gap.resumed_at && (
        <details onToggle={(e) => setOpen(e.currentTarget.open)}>
          <summary className="cursor-pointer py-2">{t("proof.recovery")}</summary>
          {open && <Reconciliation gap={gap} />}
        </details>
      )}
    </section>
  );
}

export function RecoveryHistory() {
  const t = useT();
  const [open, setOpen] = useState(false);
  const q = useQuery({
    queryKey: ["cve-profile", "recovery"],
    queryFn: () => call<{ items: Gap[] }>("GET", url),
    enabled: open,
  });
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer py-2">{t("proof.history")}</summary>
      {open && q.isPending && <span role="status">{t("proof.loading")}</span>}
      {q.data && !q.data.items?.length && <span>{t("proof.noHistory")}</span>}
      {q.data?.items?.map((g) => (
        <Recovery key={g.id} gap={g} />
      ))}
      <ErrorNote error={q.error} />
    </details>
  );
}
