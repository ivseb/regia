// Sospensione con passaggio di consegne.
//
// Prima di sospendere una persona, Regia mostra cosa resterebbe senza responsabile
// (GET /admin/members/{id}/handover, internal/api/handover.go) e offre di passare tutto a
// un'altra persona nello stesso passo: i ruoli sugli elementi uno per uno con l'editor dei ruoli
// (PUT /elements/{ref}/stakeholders/{role}), il resto in blocco (POST …/handover), poi la
// sospensione. Se un ruolo non passa, la sospensione aspetta e l'errore resta sulla riga.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call, q } from "../../api";
import { ApiError } from "../../http";
import { rolesApi } from "../../api/rolesApi";
import { EntitySelect } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { tr } from "../../i18n/core";
import type { Key } from "../../i18n/core";
import { ConfirmButton } from "../../components/adminUi";

/** I tipi di voce, nell'ordine in cui si mostrano: il lavoro che non può aspettare sta prima delle responsabilità. */
const KINDS = [
  "approval",
  "role",
  "work",
  "condition",
  "finding",
  "test",
  "audit_request",
  "control",
  "body",
  "team",
  "space",
  "unit",
  "assignment",
  "config",
  "delegation",
] as const;
type Kind = (typeof KINDS)[number];
/** Chi ha centinaia di attività non le scorre tutte: il numero del gruppo resta quello vero. */
const SHOWN = 50;

export type HandoverItem = {
  kind: Kind;
  id: string;
  key: string;
  title: string;
  role?: string;
  role_name?: string;
  single?: boolean;
  others?: number;
  detail?: string;
};
export type Handover = { member: string; items: HandoverItem[] };

export const handoverApi = {
  get: (id: string) => call<Handover>("GET", `/admin/members/${q(id)}/handover`),
  apply: (id: string, to: string, reason: string) =>
    call<{ moved: Record<string, number>; left: { id: string; code: string; detail: string }[] }>(
      "POST",
      `/admin/members/${q(id)}/handover`,
      { to, reason },
    ),
};

const LINKED: Kind[] = ["role", "control", "approval", "work", "condition", "audit_request"];

/** Il collegamento della voce, dove c'è una pagina. */
function ItemLink({ it }: { it: HandoverItem }) {
  if (LINKED.includes(it.kind) && it.key)
    return (
      <Link
        to="/e/$key"
        params={{ key: it.key }}
        className="font-mono text-[12px] text-accent no-underline hover:underline"
      >
        {it.key}
      </Link>
    );
  if (it.kind === "body")
    return (
      <Link to="/governance" className="font-mono text-[12px] text-accent no-underline hover:underline">
        {tr("bodies.consegne.open")}
      </Link>
    );
  if (it.kind === "space" && it.detail === "knowledge" && it.key)
    return (
      <Link
        to="/documents/spaces/$space"
        params={{ space: it.key }}
        className="font-mono text-[12px] text-accent no-underline hover:underline"
      >
        {it.key}
      </Link>
    );
  return null;
}

/** Il testo della voce. */
function itemText(it: HandoverItem): string {
  switch (it.kind) {
    case "role":
      return tr("handover.page.ruolo", {
        role: it.role_name ?? it.role ?? "",
        title: it.title,
        type: it.detail ?? "",
      });
    case "body":
      // Key = il ruolo nell'organo (chair, secretary, member); Detail dice se il membro vota.
      return it.key === "chair"
        ? tr("bodies.consegne.presidente", { title: it.title })
        : it.key === "secretary"
          ? tr("bodies.consegne.secretary", { title: it.title })
          : tr(it.detail === "voting" ? "bodies.consegne.memberVotes" : "bodies.consegne.memberWithoutVote", {
              title: it.title,
            });
    case "approval":
      return tr("handover.page.passo", { title: it.title, step: it.detail ?? "" });
    case "assignment":
      return tr("handover.page.incarico", { role: it.detail ?? "", unit: it.title });
    case "config":
      return it.title
        ? tr("handover.page.delegateSubject", { area: tr(`owners.area.${it.detail}` as Key), key: it.key })
        : tr("handover.page.delegateArea", { area: tr(`owners.area.${it.detail}` as Key) });
    case "work":
    case "test":
      return tr("handover.page.withDetail", { title: it.title, detail: it.detail ?? "" });
    case "finding": {
      const title = [it.key, it.title].filter(Boolean).join(" ");
      return it.detail ? tr("handover.page.withDetail", { title, detail: it.detail }) : title;
    }
    case "delegation":
      return tr("handover.page.sostituto", { who: it.title, until: it.detail ?? "" });
    default:
      return it.title;
  }
}

/** Le prime voci del gruppo, con davanti quelle che non sono passate. */
const shownItems = (list: HandoverItem[], failed: Record<string, unknown>) =>
  [...list]
    .sort((a, b) => Number(`${b.id}:${b.role ?? ""}` in failed) - Number(`${a.id}:${a.role ?? ""}` in failed))
    .slice(0, SHOWN);

export function SuspensionWithDeliveries({
  memberId,
  onSuspend,
  pending,
}: {
  memberId: string;
  onSuspend: () => void;
  pending: boolean;
}) {
  const qc = useQueryClient();
  const h = useQuery({ queryKey: ["admin-handover", memberId], queryFn: () => handoverApi.get(memberId) });
  const [to, setTo] = useState("");
  const [failed, setFailed] = useState<Record<string, unknown>>({});
  const [done, setDone] = useState<number | null>(null);
  const run = useMutation({
    mutationFn: async () => {
      const items = h.data?.items ?? [];
      const errs: Record<string, unknown> = {};
      let moved = 0;
      // I ruoli, uno per uno, con le regole dell'editor dei ruoli: la motivazione è il passaggio di consegne.
      const reason = tr("handover.page.motivo", { who: h.data?.member ?? "" });
      for (const it of items.filter((x) => x.kind === "role")) {
        try {
          if ((it.others ?? 0) === 0 || it.single) {
            await rolesApi.set(it.key, it.role!, { member_id: to, replace: true, reason });
          } else {
            await rolesApi.set(it.key, it.role!, { member_id: to });
            await rolesApi.remove(it.key, it.role!, { member_id: memberId, group_id: null, name: "" }, reason);
          }
          moved++;
        } catch (e) {
          errs[`${it.id}:${it.role ?? ""}`] = e;
        }
      }
      // Il resto in blocco.
      if (items.some((x) => x.kind !== "role")) {
        const r = await handoverApi.apply(memberId, to, tr("handover.page.motivo", { who: h.data?.member ?? "" }));
        moved += Object.values(r.moved).reduce((a, b) => a + b, 0);
        for (const x of r.left) errs[`${x.id}:`] = new ApiError(422, x.code, x.detail);
      }
      return { errs, moved };
    },
    onSuccess: ({ errs, moved }) => {
      setFailed(errs);
      setDone(moved);
      qc.invalidateQueries({ queryKey: ["admin-handover", memberId] });
      if (Object.keys(errs).length === 0) onSuspend();
    },
  });
  if (h.error) return <ErrorNote error={h.error} />;
  if (!h.data) return <Loading className="m-0 text-muted" />;
  const items = h.data.items;
  const groups = KINDS.map((k) => ({ k, list: items.filter((x) => x.kind === k) })).filter((g) => g.list.length > 0);
  const suspendPlain = (
    <ConfirmButton
      label={items.length ? tr("handover.page.suspendWithout") : tr("settings.admin.suspend")}
      confirm={tr("settings.admin.suspendNow")}
      danger
      pending={pending}
      onConfirm={onSuspend}
    />
  );
  return (
    <div className="flex flex-col gap-2" data-testid="consegne">
      {items.length === 0 ? (
        <p className="m-0 text-[12.5px] text-muted">{tr("handover.page.niente")}</p>
      ) : (
        <>
          <p className="m-0 text-[13px] font-medium">
            {tr("handover.page.titolo", { count: items.length, who: h.data.member })}
          </p>
          <div className="flex flex-col gap-1">
            {groups.map((g) => (
              <details
                key={g.k}
                className="border-b border-hair py-1"
                open={g.list.length <= 5 || g.list.some((it) => `${it.id}:${it.role ?? ""}` in failed)}
              >
                <summary className="cursor-pointer text-[13px]">
                  {tr(`handover.page.kind.${g.k}` as Key)}{" "}
                  <span className="font-mono text-[12px] text-muted tabular">{g.list.length}</span>
                </summary>
                <ul className="m-0 flex list-none flex-col gap-0.5 py-1 pl-4">
                  {shownItems(g.list, failed).map((it) => {
                    const err = failed[`${it.id}:${it.role ?? ""}`];
                    return (
                      <li key={`${it.id}:${it.role ?? ""}`} className="flex flex-col text-[12.5px]">
                        <span className="flex flex-wrap items-baseline gap-x-2">
                          <ItemLink it={it} />
                          <span>{itemText(it)}</span>
                        </span>
                        {err ? <ErrorNote error={err} /> : null}
                      </li>
                    );
                  })}
                  {g.list.length > SHOWN && (
                    <li className="text-[12.5px] text-muted">
                      {tr("handover.page.more", { count: g.list.length - SHOWN })}
                    </li>
                  )}
                </ul>
              </details>
            ))}
          </div>
          {items.some((x) => x.kind === "body") && (
            <p className="m-0 text-[12px] text-muted">{tr("bodies.consegne.nota")}</p>
          )}
          {items.some((x) => x.kind === "delegation") && (
            <p className="m-0 text-[12px] text-muted">{tr("handover.page.substitutesNote")}</p>
          )}
          <div className="flex flex-wrap items-end gap-2">
            <label className="flex min-w-[220px] flex-col gap-1">
              <span className="label">{tr("handover.page.switchTo")}</span>
              <EntitySelect
                kind="member"
                className="field"
                value={to}
                onChange={(v) => setTo(v)}
                filter={(o) => o.value !== memberId && !o.requester}
              />
            </label>
            <button
              className="btn btn-primary"
              disabled={!to || run.isPending || pending}
              onClick={() => run.mutate()}
              data-testid="consegne-passa"
            >
              {tr("handover.page.switchAndSuspend")}
            </button>
          </div>
          {done !== null && Object.keys(failed).length > 0 && (
            <p role="status" className="m-0 text-[12.5px] text-danger">
              {tr("handover.page.parziale", { moved: done, failed: Object.keys(failed).length })}
            </p>
          )}
          <ErrorNote error={run.error} />
        </>
      )}
      <div>{suspendPlain}</div>
    </div>
  );
}
