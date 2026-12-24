// Scadenze degli accessi nella scheda del membro (Persone e accessi): dell'accesso
// all'organizzazione, di un ruolo dato direttamente e di un'appartenenza manuale a un gruppo.
// La scadenza è a fine giornata (ora italiana); il giro periodico toglie ciò che è scaduto.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { accessApi } from "../../api/accessApi";

function refresh(qc: ReturnType<typeof useQueryClient>) {
  for (const k of ["admin-members", "admin-member", "admin-member-access", "access"])
    void qc.invalidateQueries({ queryKey: [k] });
}

function isPast(iso: string): boolean {
  return new Date(iso).getTime() <= Date.now();
}

/** Giorno di domani in AAAA-MM-GG, il minimo per una scadenza. */
function tomorrow(): string {
  const d = new Date(Date.now() + 86_400_000);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

/** Scadenza dell'accesso del membro all'organizzazione. */
export function MemberExpiry({ id, until, self }: { id: string; until: string | null; self: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [day, setDay] = useState("");
  const save = useMutation({
    mutationFn: (v: string | null) => accessApi.setMemberExpiry(id, v),
    onSuccess: () => {
      setDay("");
      refresh(qc);
    },
  });
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("access.expiry.member")}</SectionTitle>
      <p className="m-0">
        {until ? (
          <span className={isPast(until) ? "font-semibold text-danger" : ""}>
            {isPast(until)
              ? t("access.expiry.expiredOn", { date: fmtDate(until) })
              : t("access.expiry.until", { date: fmtDate(until) })}
          </span>
        ) : (
          <span className="text-muted">{t("access.expiry.none")}</span>
        )}
      </p>
      {self ? (
        <span className="text-[12.5px] text-muted">{t("access.expiry.notSelf")}</span>
      ) : (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (day) save.mutate(day);
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("access.expiry.date")}</span>
            <input
              type="date"
              className="field"
              min={tomorrow()}
              value={day}
              onChange={(e) => setDay(e.target.value)}
            />
          </label>
          <button className="btn py-1.5" disabled={!day || save.isPending}>
            {t("access.expiry.set")}
          </button>
          {until && (
            <button type="button" className="btn py-1.5" disabled={save.isPending} onClick={() => save.mutate(null)}>
              {t("access.expiry.remove")}
            </button>
          )}
        </form>
      )}
      <span className="text-[12px] text-muted">{t("access.expiry.memberHelp")}</span>
      <ErrorNote error={save.error} />
    </section>
  );
}

/** Scadenza in linea di un ruolo (assignment) o di un'appartenenza a un gruppo (group + member). */
export function InlineExpiry({
  at,
  assignment,
  group,
  member,
  disabled,
}: {
  at?: string | null;
  assignment?: string;
  group?: string;
  member?: string;
  disabled?: boolean;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [day, setDay] = useState("");
  const save = useMutation({
    mutationFn: (v: string | null) =>
      assignment
        ? accessApi.setAssignmentExpiry(assignment, v)
        : accessApi.setGroupMemberExpiry(group as string, member as string, v),
    onSuccess: () => {
      setOpen(false);
      setDay("");
      refresh(qc);
    },
  });
  return (
    <span className="flex flex-col items-end gap-1">
      {at && (
        <span className={`text-[11.5px] ${isPast(at) ? "text-danger" : "text-muted"}`}>
          {t("access.expiry.short", { date: fmtDate(at) })}
        </span>
      )}
      {!disabled && !open && (
        <button type="button" className="text-[12px] text-muted underline hover:text-fg" onClick={() => setOpen(true)}>
          {at ? t("access.expiry.change") : t("access.expiry.add")}
        </button>
      )}
      {open && (
        <form
          className="flex flex-wrap items-center justify-end gap-1.5"
          onSubmit={(e) => {
            e.preventDefault();
            if (day) save.mutate(day);
          }}
        >
          <input
            type="date"
            className="field py-1 text-[12.5px]"
            aria-label={t("access.expiry.date")}
            min={tomorrow()}
            value={day}
            onChange={(e) => setDay(e.target.value)}
          />
          <button className="btn py-1 text-[12.5px]" disabled={!day || save.isPending}>
            {t("access.expiry.set")}
          </button>
          {at && (
            <button type="button" className="btn py-1 text-[12.5px]" onClick={() => save.mutate(null)}>
              {t("access.expiry.remove")}
            </button>
          )}
          <button type="button" className="text-[12px] text-muted underline" onClick={() => setOpen(false)}>
            {t("settings.common.annulla")}
          </button>
        </form>
      )}
      <ErrorNote error={save.error} />
    </span>
  );
}
