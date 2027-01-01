// Pezzi di «Organi e sedute» (pages/committees/Governance.tsx): l'assenza di chi ha un ruolo nell'organo, «Dove interviene
// questo organo» dopo aver salvato, e «Riunisci questi organi» per chi ne ha due dello stesso tipo.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { portfolioApi, type BodyAway, type GovBody } from "../../api";
import { ErrorNote } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { dayOf } from "../agenda/parts";
import { Chip } from "../todo/TodoParts";
import type { Key } from "../../i18n/core";

/** dove si applica la regola, come lo dice «Chi approva» (documenti controllati, cancelli di fase, deroghe…). */
function whereApplies(t: ReturnType<typeof useT>, p: { area: string; stage: string }): string {
  if (p.area === "process") return t("whoApproves.approva.area.processNone", { phase: p.stage });
  if (p.area === "kb_document") return t("whoApproves.approva.area.kb_document", { phase: p.stage });
  if (p.area === "other") return p.stage.replace(/^@/, "");
  return t(`whoApproves.approva.area.${p.area}` as Key);
}

/** «assente fino al 20 dic»: chi ha un ruolo nell'organo e adesso è assente. Il sostituto decide le approvazioni, non presiede e non vota. */
export function Assenza({ away, role }: { away?: BodyAway; role: "chair" | "secretary" | "member" }) {
  const t = useT();
  if (!away) return null;
  return (
    <span className="ml-1 text-[12px] font-semibold text-flag" data-testid={`assente-${role}`}>
      {t(
        role === "chair"
          ? "bodies.assente.presidente"
          : role === "secretary"
            ? "bodies.assente.secretary"
            : "bodies.assente.membro",
        {
          date: dayOf(away.until, { day: "numeric", month: "short" }),
          name: away.substitute,
        },
      )}
    </span>
  );
}

/** I membri assenti adesso, in una riga: chi, fino a quando. */
export function AbsentMembers({ body }: { body: GovBody }) {
  const t = useT();
  const assenti = body.effective.filter((m) => m.away);
  if (assenti.length === 0) return null;
  return (
    <span className="text-flag" data-testid="membri-assenti">
      {t("bodies.assente.elenco", {
        names: assenti.map((m) => `${m.name} (${dayOf(m.away!.until, { day: "numeric", month: "short" })})`).join(", "),
      })}
    </span>
  );
}

/** «Dove interviene questo organo»: le regole di «Chi approva» che lo nominano, con il collegamento per aggiungerlo a un cancello. */
export function DoveInterviene({ body }: { body: GovBody }) {
  const t = useT();
  const usage = useQuery({ queryKey: ["bodies", "usage", body.id], queryFn: () => portfolioApi.bodyUsage(body.id) });
  const u = usage.data;
  return (
    <section
      className="flex flex-col gap-1.5 border-l-2 border-accent pl-3"
      aria-label={t("bodies.dove.titolo")}
      data-testid="organo-dove"
    >
      <h4 className="label m-0">{t("bodies.dove.titolo")}</h4>
      <ErrorNote error={usage.error} />
      {u && u.policies.length === 0 && (
        <p className="m-0 text-[12.5px] text-muted">{t("bodies.dove.nessuna", { name: body.name })}</p>
      )}
      {u && u.policies.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-0.5 p-0 text-[12.5px]">
          {u.policies.map((p) => (
            <li key={p.policy_id} className="flex flex-wrap items-baseline gap-x-2">
              <span className="font-semibold">{p.name}</span>
              <span className="text-muted">
                {[p.area === "process" ? p.type : "", whereApplies(t, p)].filter(Boolean).join(" · ")}
              </span>
              {p.by_kind && <Chip>{t("bodies.dove.perType")}</Chip>}
              {p.ambiguous && <Chip tone="flag">{t("bodies.dove.ambiguous")}</Chip>}
            </li>
          ))}
        </ul>
      )}
      {u && u.open_steps > 0 && (
        <p className="m-0 text-[12.5px]">{t("bodies.dove.pending", { count: u.open_steps })}</p>
      )}
      <p className="m-0 text-[12.5px]">
        <Link to="/settings/who-approves" className="text-accent underline" data-testid="organo-aggiungi-cancello">
          {t("bodies.dove.add")}
        </Link>
      </p>
    </section>
  );
}

/** Due organi dello stesso tipo: si propone di riunirli (con anteprima di cosa si sposta). */
export function DuplicateBodies({ bodies }: { bodies: GovBody[] }) {
  // L'esito resta qui, non nel riquadro: a riunione fatta i due organi non sono più doppi e il riquadro sparisce.
  const [done, setDone] = useState<string | null>(null);
  const gruppi = new Map<string, GovBody[]>();
  for (const b of bodies) {
    if (b.archived || b.kind === "other") continue;
    gruppi.set(b.kind, [...(gruppi.get(b.kind) ?? []), b]);
  }
  const doubles = [...gruppi.values()].filter((g) => g.length > 1);
  if (doubles.length === 0 && !done) return null;
  return (
    <div className="flex flex-col gap-2" data-testid="organi-doppi">
      {done && (
        <p role="status" className="m-0 text-[13px] font-semibold text-ok" data-testid="organi-riuniti">
          {done}
        </p>
      )}
      {doubles.map((g) => (
        <Merge key={g[0].kind} group={g} onDone={setDone} />
      ))}
    </div>
  );
}

function Merge({ group, onDone }: { group: GovBody[]; onDone: (message: string) => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [into, setInto] = useState(group[0].id);
  const [other, setOther] = useState(group[1].id);
  const target = group.find((b) => b.id === into)!;
  const source = group.find((b) => b.id === other && b.id !== into) ?? group.find((b) => b.id !== into)!;
  const preview = useQuery({
    queryKey: ["bodies", "merge", source.id, into],
    queryFn: () => portfolioApi.mergeBodies(source.id, into, true),
    enabled: open,
    retry: false,
  });
  const run = useMutation({
    mutationFn: () => portfolioApi.mergeBodies(source.id, into, false),
    onSuccess: (r) => {
      onDone(t("bodies.riunisci.fatto", { from: r.from, into: r.into }));
      setOpen(false);
      for (const k of [["bodies"], ["meetings"], ["agenda"]]) qc.invalidateQueries({ queryKey: k });
    },
  });
  const p = preview.data;
  return (
    <div className="flex flex-col gap-2 border-l-2 border-flag pl-3 text-[13px]">
      <p className="m-0">
        {t("bodies.riunisci.duplicates", {
          names: group.map((b) => `«${b.name}»`).join(", "),
          kind: group[0].kind_name,
        })}{" "}
        <button
          type="button"
          className="text-accent underline"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          data-testid="organi-riunisci"
        >
          {t("bodies.riunisci.open")}
        </button>
      </p>
      {open && (
        <div className="flex flex-col gap-2">
          {group.length > 2 && (
            <label className="flex max-w-sm flex-col gap-1">
              <span className="label">{t("bodies.riunisci.sposta")}</span>
              <Select className="field" value={source.id} onChange={(e) => setOther(e.target.value)}>
                {group
                  .filter((b) => b.id !== into)
                  .map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.name}
                    </option>
                  ))}
              </Select>
            </label>
          )}
          <label className="flex max-w-sm flex-col gap-1">
            <span className="label">{t("bodies.riunisci.keep")}</span>
            <Select
              className="field"
              value={into}
              onChange={(e) => {
                setInto(e.target.value);
                setOther(group.find((b) => b.id !== e.target.value)!.id);
              }}
            >
              {group.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.name}
                </option>
              ))}
            </Select>
          </label>
          <ErrorNote error={preview.error} />
          {p && (
            <div className="flex flex-col gap-1 text-[12.5px]" data-testid="riunisci-anteprima">
              <p className="m-0">
                {t("bodies.riunisci.anteprima", {
                  from: source.name,
                  into: target.name,
                  members: p.members,
                  groups: p.groups,
                  meetings: p.meetings,
                  bookings: p.bookings,
                  proposals: p.proposals,
                  steps: p.open_steps,
                  rules: p.rules,
                })}
              </p>
              {p.secretary && <p className="m-0 text-muted">{t("bodies.riunisci.secretary", { into: target.name })}</p>}
              {p.chair_instead && (
                <p className="m-0 text-muted">{t("bodies.riunisci.presidente", { name: p.chair_instead })}</p>
              )}
              <p className="m-0 text-muted">{t("bodies.riunisci.archive", { from: source.name })}</p>
            </div>
          )}
          <div className="flex gap-2">
            <button
              className="btn btn-primary touch-44"
              disabled={!p || run.isPending}
              onClick={() => run.mutate()}
              data-testid="riunisci-conferma"
            >
              {t("bodies.riunisci.conferma")}
            </button>
            <button className="btn touch-44" onClick={() => setOpen(false)}>
              {t("work.governance.cancel")}
            </button>
          </div>
          <ErrorNote error={run.error} />
        </div>
      )}
    </div>
  );
}

/** «Archivia» e «Ripristina» un organo, con la conferma in pagina che dice cosa cambia. */
export function ArchiveBody({ body }: { body: GovBody }) {
  const t = useT();
  const qc = useQueryClient();
  const [ask, setAsk] = useState(false);
  const usage = useQuery({
    queryKey: ["bodies", "usage", body.id],
    queryFn: () => portfolioApi.bodyUsage(body.id),
    enabled: ask && !body.archived,
  });
  const run = useMutation({
    mutationFn: () => portfolioApi.updateBody(body.id, { archived: !body.archived }),
    onSuccess: () => {
      setAsk(false);
      qc.invalidateQueries({ queryKey: ["bodies"] });
      qc.invalidateQueries({ queryKey: ["meetings"] });
    },
  });
  const rules = usage.data?.policies ?? [];
  return (
    <div className="flex flex-col gap-2" data-testid="organo-archivia">
      {!ask && (
        <button
          type="button"
          className="touch-44 self-start text-[12.5px] text-accent underline"
          onClick={() => setAsk(true)}
          data-testid="organo-archivia-apri"
        >
          {body.archived ? t("bodies.archive.ripristina") : t("bodies.archive.archive")}
        </button>
      )}
      {ask && (
        <div
          role="alertdialog"
          aria-labelledby={`archivia-${body.id}`}
          className="flex max-w-2xl flex-col gap-2 border-l-[3px] border-flag pl-3"
          data-testid="organo-archivia-conferma"
        >
          <p id={`archivia-${body.id}`} className="m-0 font-semibold">
            {t(body.archived ? "bodies.archive.restoreTitle" : "bodies.archive.archiveTitle", {
              name: body.name,
            })}
          </p>
          <p className="m-0 text-[13px]">
            {t(body.archived ? "bodies.archive.restoreEffect" : "bodies.archive.archiveEffect")}
          </p>
          {!body.archived && usage.data && (usage.data.open_steps > 0 || usage.data.upcoming_meetings > 0) && (
            <ul className="m-0 list-disc pl-5 text-[13px]" data-testid="organo-archivia-in-corso">
              {usage.data.open_steps > 0 && <li>{t("bodies.archive.openSteps", { count: usage.data.open_steps })}</li>}
              {usage.data.upcoming_meetings > 0 && (
                <li>
                  {t("bodies.archive.upcoming", {
                    count: usage.data.upcoming_meetings,
                    date: fmtDate(usage.data.next_meeting ?? ""),
                  })}
                </li>
              )}
            </ul>
          )}
          {!body.archived && rules.length > 0 && (
            <div className="text-[13px]" data-testid="organo-archivia-regole">
              <p className="m-0 font-semibold text-danger">{t("bodies.archive.regole", { count: rules.length })}</p>
              <ul className="m-0 pl-5">
                {rules.map((p) => (
                  <li key={p.policy_id}>{p.name}</li>
                ))}
              </ul>
              <Link to="/settings/who-approves" className="text-accent underline">
                {t("bodies.archive.goToRules")}
              </Link>
            </div>
          )}
          <ErrorNote error={run.error ?? usage.error} />
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary touch-44"
              disabled={run.isPending}
              onClick={() => run.mutate()}
              data-testid="organo-archivia-conferma-si"
            >
              {body.archived ? t("bodies.archive.ripristina") : t("bodies.archive.archive")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setAsk(false)}>
              {t("bodies.archive.annulla")}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
