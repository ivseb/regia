// Sostituti per assenza (docs/development/substitutes.md): «Quando sei assente» nel Profilo e, per chi
// amministra le persone, nella scheda della persona. Si nomina un sostituto per un periodo, si
// vedono le proprie assenze e chi si sostituisce, e si revoca. Le regole (sovrapposizioni, catene,
// cicli) le controlla il server: qui si mostrano i suoi messaggi e i suoi avvisi.
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect } from "../select";
import { ErrorNote, SectionTitle } from "../ui";
import { ConfirmButton, Tag } from "./adminUi";
import { useT } from "../i18n/react";
import { lookup } from "../i18n/core";
import {
  dayText,
  substitutesApi,
  type Delegation,
  type DelegationScope,
  type DelegationWarning,
} from "../substitutesApi";

/** Oggi come AAAA-MM-GG nell'ora locale. */
function today(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

const STATUS_TONE = { future: "accent", active: "ok", past: "muted" } as const;

/**
 * Sezione «Quando sei assente». Senza memberId vale per chi la apre (/me/delegations); con memberId e
 * memberName è la stessa sezione per un'altra persona (scheda della persona, per chi amministra).
 */
export function SubstitutesSection({ memberId, memberName }: { memberId?: string; memberName?: string }) {
  const t = useT();
  const qc = useQueryClient();
  const other = !!memberId && !!memberName;
  const qk = ["delegations", memberId ?? "me"];
  const data = useQuery({ queryKey: qk, queryFn: () => substitutesApi.list(memberId) });
  const [to, setTo] = useState("");
  const [from, setFrom] = useState(today());
  const [until, setUntil] = useState("");
  const scope: DelegationScope = "approvals";
  const [note, setNote] = useState("");
  const [missing, setMissing] = useState(false);
  const [done, setDone] = useState<{ d: Delegation; warnings: DelegationWarning[] } | null>(null);
  // Appena scelto il sostituto: decide già passi delle stesse approvazioni di chi si assenta?
  const check = useQuery({
    queryKey: ["delegations", "check", memberId ?? "me", to],
    queryFn: () => substitutesApi.check(memberId, to),
    enabled: !!to,
    retry: false,
  });
  const iterWarnings = to ? (check.data?.warnings ?? []) : [];
  const create = useMutation({
    mutationFn: () =>
      substitutesApi.create(memberId, { to_member_id: to, scope, from, to: until, note: note.trim() || undefined }),
    onSuccess: (r) => {
      setDone({ d: r.delegation, warnings: r.warnings });
      setTo("");
      setUntil("");
      setNote("");
      qc.invalidateQueries({ queryKey: ["delegations"] });
    },
  });
  const revoke = useMutation({
    mutationFn: (id: string) => substitutesApi.revoke(memberId, id),
    onSuccess: () => {
      setDone(null);
      qc.invalidateQueries({ queryKey: ["delegations"] });
    },
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    setDone(null);
    if (!to || !from || !until) {
      setMissing(true);
      return;
    }
    setMissing(false);
    create.mutate();
  }

  const name = memberName ?? "";
  const absences = data.data?.absences ?? [];
  const substituting = data.data?.substituting ?? [];
  return (
    <section id="sostituti" className="flex scroll-mt-4 flex-col gap-4" data-testid="sostituti">
      <SectionTitle>{other ? t("substitutes.titleOther", { name }) : t("substitutes.title")}</SectionTitle>
      <p className="m-0 max-w-[640px] text-muted">
        {other ? t("substitutes.introOther", { name }) : t("substitutes.intro")}
      </p>

      <form className="flex max-w-[640px] flex-col gap-3" onSubmit={submit} aria-label={t("substitutes.form.title")}>
        <label className="flex flex-col gap-1">
          <span className="label">{other ? t("substitutes.form.whoOther", { name }) : t("substitutes.form.who")}</span>
          <EntitySelect
            kind="member"
            memory="sostituto"
            value={to}
            onChange={setTo}
            filter={(o) => o.value !== memberId && !o.requester}
          />
        </label>
        {iterWarnings.length > 0 && (
          <p
            role="status"
            className="m-0 border-l-2 border-flag pl-3 text-[13px] text-flag"
            data-testid="sostituti-stesso-iter"
          >
            {iterWarnings.map((w) => lookup(`substitutes.warning.${w.code}`, w.params) ?? w.text).join(" ")}
          </p>
        )}
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">{t("substitutes.form.from")}</span>
            <input className="field" type="date" min={today()} value={from} onChange={(e) => setFrom(e.target.value)} />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("substitutes.form.to")}</span>
            <input
              className="field"
              type="date"
              min={from || today()}
              value={until}
              onChange={(e) => setUntil(e.target.value)}
            />
          </label>
        </div>
        <p className="m-0 max-w-[640px] text-[12.5px] text-muted" data-testid="sostituti-scadenza">
          {until ? (
            <strong className="font-semibold text-fg">
              {t("work.minori.sostituti.fineData", { date: dayText(until) })}{" "}
            </strong>
          ) : null}
          {other ? t("work.minori.sostituti.deadlineOther", { name }) : t("work.minori.sostituti.scadenza")}
        </p>
        {/* Oggi al sostituto passano solo le approvazioni: «Tutto» valeva lo stesso e non si offre più. */}
        <p className="m-0 flex flex-col gap-1" data-testid="sostituti-ambito">
          <span className="label">{t("substitutes.form.scope")}</span>
          <span>
            <span className="font-semibold">{t("substitutes.scope.approvals.label")}</span>{" "}
            {/* Nella scheda di un'altra persona la frase parla di lei, non di chi guarda. */}
            <span className="text-muted">
              {other ? t("substitutes.scope.scopeOther", { name }) : t("substitutes.scope.approvals.hint")}
            </span>
          </span>
        </p>
        <label className="flex flex-col gap-1">
          <span className="label">{t("substitutes.form.note")}</span>
          <input
            className="field"
            maxLength={500}
            value={note}
            placeholder={t("substitutes.form.notePlaceholder")}
            onChange={(e) => setNote(e.target.value)}
          />
        </label>
        <div>
          <button className="btn btn-primary touch-44" disabled={create.isPending}>
            {create.isPending ? t("substitutes.form.saving") : t("substitutes.form.submit")}
          </button>
        </div>
        {missing && (
          <p role="alert" className="m-0 text-danger">
            {t("substitutes.form.missing")}
          </p>
        )}
        <ErrorNote error={create.error} />
      </form>

      {done && (
        <div role="status" className="flex max-w-[640px] flex-col gap-1.5 border-l-2 border-ok pl-3">
          <span>
            {t("substitutes.saved", {
              name: done.d.to_name,
              from: dayText(done.d.from_date),
              to: dayText(done.d.to_date),
            })}
          </span>
          {done.warnings.map((w, i) => (
            <span key={i} className="text-flag">
              {lookup(`substitutes.warning.${w.code}`, w.params) ?? w.text}
            </span>
          ))}
        </div>
      )}

      <ErrorNote error={data.error ?? revoke.error} />
      <div className="flex flex-col gap-1">
        <h4 className="label m-0">
          {other ? t("substitutes.absences.titleOther", { name }) : t("substitutes.absences.title")}
        </h4>
        {absences.length === 0 ? (
          <p className="m-0 text-muted">{t("substitutes.absences.empty")}</p>
        ) : (
          <ul className="m-0 list-none p-0" data-testid="sostituti-assenze">
            {absences.map((d) => (
              <Row
                key={d.id}
                d={d}
                who={t("substitutes.row.substitute", { name: d.to_name })}
                onRevoke={() => revoke.mutate(d.id)}
                pending={revoke.isPending}
              />
            ))}
          </ul>
        )}
      </div>
      <div className="flex flex-col gap-1">
        <h4 className="label m-0">
          {other ? t("substitutes.substituting.titleOther", { name }) : t("substitutes.substituting.title")}
        </h4>
        {substituting.length === 0 ? (
          <p className="m-0 text-muted">
            {other ? t("substitutes.substituting.emptyOther", { name }) : t("substitutes.substituting.empty")}
          </p>
        ) : (
          <ul className="m-0 list-none p-0" data-testid="sostituti-sostituisco">
            {substituting.map((d) => (
              <Row
                key={d.id}
                d={d}
                who={
                  other
                    ? t("substitutes.row.absentOther", { name: d.from_name })
                    : t("substitutes.row.absent", { name: d.from_name })
                }
              />
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

function Row({ d, who, onRevoke, pending }: { d: Delegation; who: string; onRevoke?: () => void; pending?: boolean }) {
  const t = useT();
  const period = t("substitutes.row.period", { from: dayText(d.from_date), to: dayText(d.to_date) });
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1.5 border-b border-hair py-2.5">
      <span className="flex min-w-0 flex-col gap-0.5">
        <span className="flex flex-wrap items-center gap-2">
          <span className="font-semibold">{who}</span>
          <Tag tone={STATUS_TONE[d.status]}>{t(`substitutes.status.${d.status}`)}</Tag>
        </span>
        <span className="text-[12.5px] text-muted">
          {period} · {t(`substitutes.scope.short.${d.scope}`)}
          {d.created_by && <> · {t("substitutes.row.by", { name: d.created_by })}</>}
        </span>
        {d.status !== "past" && (
          <span className="text-[12.5px] font-semibold">
            {t(d.status === "active" ? "work.minori.sostituti.endOfRowInProgress" : "work.minori.sostituti.endOfRow", {
              date: dayText(d.to_date),
            })}
          </span>
        )}
        {d.note && <span className="min-w-0 text-[12.5px] break-words text-muted">«{d.note}»</span>}
      </span>
      {onRevoke && d.status !== "past" && (
        <span
          aria-label={t("substitutes.revoke.label", {
            name: d.to_name,
            from: dayText(d.from_date),
            to: dayText(d.to_date),
          })}
          role="group"
        >
          <ConfirmButton
            label={t("substitutes.revoke")}
            confirm={t(d.status === "active" ? "substitutes.revoke.active" : "substitutes.revoke.future")}
            danger
            pending={pending}
            onConfirm={onRevoke}
          />
        </span>
      )}
    </li>
  );
}
