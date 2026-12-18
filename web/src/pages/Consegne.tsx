// Sospensione con passaggio di consegne (verifica di usabilità, G36).
//
// Prima di sospendere una persona, Regia mostra cosa resterebbe senza responsabile
// (GET /admin/members/{id}/handover, internal/api/consegne.go) e offre di passare tutto a
// un'altra persona nello stesso passo: i ruoli sugli elementi uno per uno con l'editor dei ruoli
// (PUT /elements/{ref}/stakeholders/{role}), il resto in blocco (POST …/handover), poi la
// sospensione. Se un ruolo non passa, la sospensione aspetta e l'errore resta sulla riga.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../api";
import { ruoliApi } from "../ruoliApi";
import { EntitySelect } from "../select";
import { ErrorNote, Loading } from "../ui";
import { tr } from "../i18n/core";
import type { Key } from "../i18n/core";
import { ConfirmButton } from "./adminUi";

type Kind =
  "role" | "control" | "approval" | "body" | "team" | "space" | "unit" | "review_team" | "config" | "delegation";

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

const q = encodeURIComponent;
export const handoverApi = {
  get: (id: string) => call<Handover>("GET", `/admin/members/${q(id)}/handover`),
  apply: (id: string, to: string, reason: string) =>
    call<{ moved: Record<string, number> }>("POST", `/admin/members/${q(id)}/handover`, { to, reason }),
};

const KINDS: Kind[] = [
  "role",
  "control",
  "approval",
  "body",
  "team",
  "space",
  "unit",
  "review_team",
  "config",
  "delegation",
];

/** Il collegamento della voce, dove c'è una pagina. */
function ItemLink({ it }: { it: HandoverItem }) {
  if ((it.kind === "role" || it.kind === "control" || it.kind === "approval") && it.key)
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
        {tr("organi.consegne.apri")}
      </Link>
    );
  if (it.kind === "space" && it.detail === "knowledge" && it.key)
    return (
      <Link
        to="/documenti/spazi/$space"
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
      return tr("usabilita.b4.ho.ruolo", {
        role: it.role_name ?? it.role ?? "",
        title: it.title,
        type: it.detail ?? "",
      });
    case "body":
      // Key = il ruolo nell'organo (chair, secretary, member); Detail dice se il membro vota.
      return it.key === "chair"
        ? tr("organi.consegne.presidente", { title: it.title })
        : it.key === "secretary"
          ? tr("organi.consegne.segretario", { title: it.title })
          : tr(it.detail === "voting" ? "organi.consegne.membroVota" : "organi.consegne.membroSenzaVoto", {
              title: it.title,
            });
    case "approval":
      return tr("usabilita.b4.ho.passo", { title: it.title, step: it.detail ?? "" });
    case "config":
      return it.title
        ? tr("usabilita.b4.ho.delegaOggetto", { area: tr(`responsabili.area.${it.detail}` as Key), key: it.key })
        : tr("usabilita.b4.ho.delegaArea", { area: tr(`responsabili.area.${it.detail}` as Key) });
    case "delegation":
      return tr("usabilita.b4.ho.sostituto", { who: it.title, until: it.detail ?? "" });
    default:
      return it.title;
  }
}

export function SospensioneConConsegne({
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
      const reason = tr("usabilita.b4.ho.motivo", { who: h.data?.member ?? "" });
      for (const it of items.filter((x) => x.kind === "role")) {
        try {
          if ((it.others ?? 0) === 0 || it.single) {
            await ruoliApi.set(it.key, it.role!, { member_id: to, replace: true, reason });
          } else {
            await ruoliApi.set(it.key, it.role!, { member_id: to });
            await ruoliApi.remove(it.key, it.role!, { member_id: memberId, group_id: null, name: "" }, reason);
          }
          moved++;
        } catch (e) {
          errs[`${it.id}:${it.role}`] = e;
        }
      }
      // Il resto in blocco.
      if (items.some((x) => x.kind !== "role")) {
        const r = await handoverApi.apply(memberId, to, tr("usabilita.b4.ho.motivo", { who: h.data?.member ?? "" }));
        moved += Object.values(r.moved).reduce((a, b) => a + b, 0);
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
      label={items.length ? tr("usabilita.b4.ho.sospendiSenza") : tr("configurazione.admin.sospendi")}
      confirm={tr("configurazione.admin.sospendiOra")}
      danger
      pending={pending}
      onConfirm={onSuspend}
    />
  );
  return (
    <div className="flex flex-col gap-2" data-testid="consegne">
      {items.length === 0 ? (
        <p className="m-0 text-[12.5px] text-muted">{tr("usabilita.b4.ho.niente")}</p>
      ) : (
        <>
          <p className="m-0 text-[13px] font-medium">
            {tr("usabilita.b4.ho.titolo", { count: items.length, who: h.data.member })}
          </p>
          <div className="flex flex-col gap-1">
            {groups.map((g) => (
              <details key={g.k} className="border-b border-hair py-1" open={g.list.length <= 5}>
                <summary className="cursor-pointer text-[13px]">
                  {tr(`usabilita.b4.ho.kind.${g.k}` as Key)}{" "}
                  <span className="font-mono text-[12px] text-muted tabular">{g.list.length}</span>
                </summary>
                <ul className="m-0 flex list-none flex-col gap-0.5 py-1 pl-4">
                  {g.list.map((it) => {
                    const err = failed[`${it.id}:${it.role}`];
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
                </ul>
              </details>
            ))}
          </div>
          {items.some((x) => x.kind === "body") && (
            <p className="m-0 text-[12px] text-muted">{tr("organi.consegne.nota")}</p>
          )}
          {items.some((x) => x.kind === "delegation") && (
            <p className="m-0 text-[12px] text-muted">{tr("usabilita.b4.ho.sostitutiNota")}</p>
          )}
          <div className="flex flex-wrap items-end gap-2">
            <label className="flex min-w-[220px] flex-col gap-1">
              <span className="label">{tr("usabilita.b4.ho.passaA")}</span>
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
              {tr("usabilita.b4.ho.passaESospendi")}
            </button>
          </div>
          {done !== null && Object.keys(failed).length > 0 && (
            <p role="status" className="m-0 text-[12.5px] text-danger">
              {tr("usabilita.b4.ho.parziale", { moved: done, failed: Object.keys(failed).length })}
            </p>
          )}
          <ErrorNote error={run.error} />
        </>
      )}
      <div>{suspendPlain}</div>
    </div>
  );
}
