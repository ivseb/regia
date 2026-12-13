import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../api";
import { useT } from "../i18n/react";
import { useMe } from "../shell";
import { ErrorNote } from "../ui";

const switches = [
  "coverage",
  "independent_reviews",
  "controlled_docs",
  "independent_bia",
  "benefits",
  "mandates",
  "config_reason",
] as const;
type Rules = Partial<Record<(typeof switches)[number], boolean>>;
type State = {
  revision: number;
  rules: Rules;
  tom: boolean;
  groups: { id: string; name: string; size: number; uses: number }[];
  bodies: { name: string; size: number; quorum: number; shared: string[] }[];
  named: { name: string; person: string; active: boolean; backups: string[] }[];
  offices: { area: string; kind: string; key: string; size: number }[];
  reviews: {
    id: string;
    action: string;
    actor: string;
    mine: boolean;
    reason: string;
    at: string;
    ref?: string;
  }[];
  pending: number;
};
const path = "/admin/responsibilities";
function useStateOfDuties() {
  const me = useMe().data?.active_tenant;
  const key = ["responsibilities", me?.member_id];
  const state = useQuery({
    queryKey: key,
    queryFn: () => call<State>("GET", path),
    staleTime: 15000,
    enabled: !!me,
  });
  return { key, state };
}

export function DerivedAccess({ permissions: p }: { permissions: string[] }) {
  const t = useT(),
    { state } = useStateOfDuties();
  const additional = [
    p.includes("architecture.write") &&
      !p.includes("devsecops.admin") &&
      t("progetti.mandati.dev"),
    p.includes("portfolio.admin") &&
      !p.includes("projects.plan") &&
      t("progetti.mandati.plan"),
    p.includes("process.admin") &&
      !p.includes("requirements.admin") &&
      t("progetti.mandati.req"),
  ].filter(Boolean);
  const overlap =
    p.includes("continuity.write") && p.includes("continuity.approve");
  if (!state.data || (!additional.length && !overlap)) return null;
  return (
    <span className="block text-xs text-flag">
      {additional.length > 0 && (
        <span>
          {t(
            state.data.rules.mandates
              ? "progetti.mandati.separate"
              : "progetti.mandati.implicit",
          )}{" "}
          · {additional.join(", ")}
        </span>
      )}
      {overlap && <span>{t("progetti.mandati.biaCombined")}</span>}
    </span>
  );
}

export function Responsibilities({ groups }: { groups: boolean }) {
  const { key, state } = useStateOfDuties();
  if (state.error) return <ErrorNote error={state.error} />;
  if (!state.data) return null;
  return (
    <Panel key={key.join("-")} data={state.data} cache={key} groups={groups} />
  );
}
function Panel({
  data: d,
  cache,
  groups,
}: {
  data: State;
  cache: (string | undefined)[];
  groups: boolean;
}) {
  const t = useT(),
    qc = useQueryClient();
  const [chosen, select] = useState<string>(groups ? "teams" : "");
  const [note, setNote] = useState("");
  const [draft, setDraft] = useState<{ rules: Rules; revision: number }>();
  const rules = draft?.rules ?? d.rules;
  const action = useMutation({
    mutationFn: ({
      action,
      id,
      text,
    }: {
      action: string;
      id?: string;
      text?: string;
    }) =>
      call<State>("POST", path, {
        action,
        id,
        note: text ?? note,
        rules,
        revision: draft?.revision ?? d.revision,
      }),
    onSuccess: (value) => {
      qc.setQueryData(cache, value);
      setNote("");
      setDraft(undefined);
      for (const k of [
        "admin-roles",
        "admin-member",
        "admin-access",
        "admin-stakeholder",
        "admin-groups",
        "me",
      ])
        void qc.invalidateQueries({ queryKey: [k] });
    },
  });
  const empty = d.groups.filter((g) => !g.size);
  const panels = [
    ["teams", empty.length],
    ["bodies", d.bodies.filter((b) => b.size <= b.quorum).length],
    ["signers", d.named.filter((s) => !s.active || !s.backups.length).length],
    ["reviews", d.pending],
  ] as const;
  const toggle = (id: string) => {
    select(id === chosen ? "" : id);
    setNote("");
    action.reset();
  };
  const send = (kind: string, id?: string) => (
    <button
      type="button"
      className="btn btn-primary"
      disabled={
        action.isPending || !note.trim() || (kind === "rules" && !draft)
      }
      onClick={() => action.mutate({ action: kind, id })}
    >
      {kind === "tom"
        ? t("progetti.mandati.install")
        : kind === "rules"
          ? t("progetti.mandati.save")
          : t("progetti.mandati.review")}
    </button>
  );
  const reason = (
    <label className="grid gap-1">
      {t("progetti.mandati.note")}
      <textarea
        className="field w-full"
        rows={2}
        maxLength={1000}
        value={note}
        onChange={(e) => setNote(e.target.value)}
      />
    </label>
  );
  const blank = <p>{t("progetti.mandati.none")}</p>;
  return (
    <section
      className="mx-4 mt-4 grid min-w-0 gap-3 rounded-lg border border-hair p-4 text-sm md:mx-7"
      data-testid="responsibilities"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="m-0 text-base font-semibold">
          {t("progetti.mandati.title")}
        </h2>
        <div className="flex flex-wrap gap-2">
          {(["rules", "tom"] as const).map((k) => (
            <button
              type="button"
              key={k}
              className="btn"
              aria-expanded={chosen === k}
              onClick={() => toggle(k)}
            >
              {t(`progetti.mandati.${k}`)}
            </button>
          ))}
        </div>
      </div>
      <div className="grid grid-cols-2 gap-2 lg:grid-cols-4">
        {panels.map(([k, n]) => (
          <button
            type="button"
            key={k}
            className={`flex min-w-0 flex-col items-start gap-1 rounded-md border p-3 text-left hover:bg-sel ${chosen === k ? "border-accent bg-sel" : "border-hair"}`}
            aria-expanded={chosen === k}
            onClick={() => toggle(k)}
          >
            <span
              className={`text-xl font-semibold tabular-nums ${n ? "text-flag" : "text-fg"}`}
            >
              {n}
            </span>
            <span className="text-[13px]">{t(`progetti.mandati.${k}`)}</span>
          </button>
        ))}
      </div>
      {chosen && (
        <div className="grid min-w-0 gap-2 border-t border-hair pt-3 [overflow-wrap:anywhere]">
          {chosen === "teams" && (
            <>
              <p className="m-0 text-muted">{t("progetti.mandati.teamHelp")}</p>
              {!empty.length && blank}
              {empty.map((g) => (
                <div
                  key={g.id}
                  className="flex flex-wrap justify-between gap-1"
                >
                  <Link
                    className="font-semibold text-accent underline"
                    to="/configurazione/persone"
                    search={{ tab: "gruppi", sel: g.id }}
                  >
                    {g.name}
                  </Link>
                  <span>
                    {t("progetti.mandati.uses")} · {g.uses}
                  </span>
                </div>
              ))}
            </>
          )}
          {chosen === "bodies" && (
            <>
              <p className="m-0 text-muted">{t("progetti.mandati.bodyHelp")}</p>
              {!d.bodies.length && blank}
              {d.bodies.map((b, i) => (
                <div
                  key={i}
                  className="grid gap-x-2 gap-y-1 border-b border-hair py-2 md:grid-cols-3"
                >
                  <strong>{b.name}</strong>
                  <span className={b.size <= b.quorum ? "text-flag" : ""}>
                    {t("progetti.mandati.voters")} {b.size} ·{" "}
                    {t("progetti.governance.quorum", { n: b.quorum })}
                  </span>
                  <span className="text-muted">
                    {b.shared.length > 0 &&
                      t("progetti.mandati.other") + " " + b.shared.join(", ")}
                  </span>
                </div>
              ))}
            </>
          )}
          {chosen === "signers" && (
            <>
              <p className="m-0 text-muted">
                {t("progetti.mandati.namedHelp")}
              </p>
              {!d.named.length && blank}
              {d.named.map((x, i) => (
                <div key={i} className="grid gap-1 md:grid-cols-3">
                  <strong>{x.name}</strong>
                  <span>{x.person}</span>
                  <span
                    className={x.active && x.backups.length ? "" : "text-flag"}
                  >
                    {!x.active
                      ? t("progetti.governance.unset")
                      : x.backups.join(", ") ||
                        t("progetti.governance.noBackup")}
                  </span>
                </div>
              ))}
              <details>
                <summary className="cursor-pointer font-semibold">
                  {t("progetti.mandati.oversight")} · {d.offices.length}
                </summary>
                {d.offices.map((o, i) => (
                  <p key={i}>
                    {[o.area, o.kind, o.key].filter(Boolean).join(" · ")} ·{" "}
                    {t("progetti.mandati.active")} {o.size}
                  </p>
                ))}
              </details>
            </>
          )}
          {chosen === "reviews" && (
            <>
              {!d.pending && blank}
              {d.reviews.map((x) => (
                <details key={x.id} className="border-b border-hair py-2">
                  <summary className="cursor-pointer">
                    {x.at.slice(0, 10)} · {x.actor} · {x.action} {x.ref}
                  </summary>
                  <p>{x.reason || "—"}</p>
                  {x.mine ? (
                    <p>{t("progetti.mandati.mine")}</p>
                  ) : (
                    <ReviewNote
                      id={x.id}
                      pending={action.isPending}
                      submit={(text) => {
                        action.mutate({ action: "review", id: x.id, text });
                      }}
                    />
                  )}
                </details>
              ))}
            </>
          )}
          {chosen === "rules" && (
            <>
              <p className="m-0 text-muted">{t("progetti.mandati.guidance")}</p>
              {switches.map((k) => (
                <label key={k} className="flex items-start gap-2 py-1">
                  <input
                    className="mt-1"
                    type="checkbox"
                    checked={!!rules[k]}
                    onChange={(e) =>
                      setDraft({
                        rules: { ...rules, [k]: e.target.checked },
                        revision: draft?.revision ?? d.revision,
                      })
                    }
                  />
                  {t(`progetti.mandati.${k}`)}
                </label>
              ))}
              {reason}
              <div>{send("rules")}</div>
            </>
          )}
          {chosen === "tom" && (
            <>
              <p>{t("progetti.mandati.matrix")}</p>
              <div className="grid gap-3 md:grid-cols-3">
                {(["program", "stream", "service"] as const).map((k) => (
                  <div key={k} className="rounded-md bg-sel p-3">
                    {t(`progetti.mandati.${k}`)}
                  </div>
                ))}
              </div>
              {d.tom ? (
                <strong>{t("progetti.mandati.prepared")}</strong>
              ) : (
                <>
                  {reason}
                  <div>{send("tom")}</div>
                </>
              )}
            </>
          )}
          <ErrorNote error={action.error} />
          {action.isSuccess && (
            <span role="status">{t("progetti.mandati.done")}</span>
          )}
          <button
            type="button"
            className="justify-self-start text-accent underline"
            onClick={() => toggle(chosen)}
          >
            {t("progetti.mandati.close")}
          </button>
        </div>
      )}
      <p className="m-0 text-xs text-muted">
        {t("progetti.mandati.description")}
      </p>
    </section>
  );
}
function ReviewNote({
  submit,
  pending,
}: {
  id: string;
  pending: boolean;
  submit: (v: string) => void;
}) {
  const [v, set] = useState("");
  const t = useT();
  return (
    <div className="grid gap-2">
      <label>
        {t("progetti.mandati.note")}
        <textarea
          maxLength={1000}
          className="field w-full"
          value={v}
          onChange={(e) => set(e.target.value)}
        />
      </label>
      <button
        type="button"
        className="btn justify-self-start"
        disabled={pending || !v.trim()}
        onClick={() => submit(v)}
      >
        {t("progetti.mandati.review")}
      </button>
    </div>
  );
}
