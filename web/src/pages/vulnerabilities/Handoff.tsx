import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { call } from "../../api";
import { useT } from "../../i18n/react";
import { EntitySelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import type { Handoff, Item } from "../../api/vulnApi";
import { Dialog } from "../../components/work-ui";

function Edit({ item, prior, close }: { item: Item; prior?: Handoff; close: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  // La revisione resta quella aperta, anche se la tabella si aggiorna mentre si compila.
  const [draft, setDraft] = useState({
    revision: prior?.revision ?? 0,
    previous: item.assignee_id ?? "",
    owner: item.assignee_id ?? "",
    backup: prior?.backup ?? "",
    ticket: prior?.ticket ?? "",
    change: prior?.change ?? "",
    next: prior?.next ?? "",
  });
  const save = useMutation({
    mutationFn: () => call<void>("PUT", "/devsecops/vuln/items/" + item.id + "/handoff", draft),
    onSuccess: async () => {
      await Promise.all(["vuln", "pannelli"].map((key) => qc.invalidateQueries({ queryKey: [key] })));
      close();
    },
  });
  const same = !!draft.owner && draft.owner === draft.backup;
  return (
    <Dialog title={t("proof.handoff")} onClose={close}>
      <form
        className="flex flex-col gap-3 text-left text-[13.5px] whitespace-normal"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <span>{t("proof.ownerHint")}</span>
        {(["owner", "backup"] as const).map((key) => (
          <label key={key} className="flex flex-col gap-1">
            {t(`proof.${key}`)}
            <EntitySelect
              kind="member"
              aria-label={t(`proof.${key}`)}
              className="field"
              value={draft[key]}
              onChange={(v) => setDraft({ ...draft, [key]: v })}
              noneLabel={t("proof.unknown")}
            />
          </label>
        ))}
        {same && <span className="text-flag">{t("proof.exclude")}</span>}
        <label className="flex flex-col gap-1">
          {t("proof.next")}
          <textarea
            required
            minLength={5}
            maxLength={500}
            className="field"
            value={draft.next}
            onChange={(e) => setDraft({ ...draft, next: e.target.value })}
          />
        </label>
        {(["ticket", "change"] as const).map((key) => (
          <label key={key} className="flex flex-col gap-1">
            {t(`proof.${key}`)}
            <input
              className="field"
              maxLength={500}
              value={draft[key]}
              onChange={(e) => setDraft({ ...draft, [key]: e.target.value })}
            />
          </label>
        ))}
        <span className="text-muted">{t("proof.refHint")}</span>
        <ErrorNote error={save.error} />
        <button
          className="btn btn-primary self-start"
          disabled={save.isPending || !draft.owner || !draft.backup || same || draft.next.trim().length < 5}
        >
          {t("proof.confirm")}
        </button>
      </form>
    </Dialog>
  );
}

export function HandoffPanel({ item, prior, can }: { item: Item; prior?: Handoff; can: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const stale = prior && (prior.owner !== item.assignee_id || !prior.owner_active || !prior.backup_active);
  const active = ["open", "taken", "in_progress"].includes(item.stage);
  if (!prior && !active) return null;
  return (
    <div
      className="mt-1 flex min-w-0 flex-col items-start gap-1 whitespace-normal [overflow-wrap:anywhere]"
      data-testid="handoff"
    >
      {!item.assignee_id && active && <span className="text-flag">{t("proof.unknown")}</span>}
      {prior && (
        <>
          {stale && <strong className="text-flag">{t("proof.old")}</strong>}
          {!stale && active && (
            <>
              <span>
                {t("proof.backup")} · {prior.backup_name}
              </span>
              <strong>{prior.next}</strong>
            </>
          )}
          <details className="w-full">
            <summary className="cursor-pointer">
              {t("proof.revision", { n: prior.revision, who: prior.by, at: new Date(prior.at).toLocaleDateString() })}
            </summary>
            {(stale || !active) && (
              <span className="block">
                {prior.owner_name} · {prior.backup_name} · {prior.next}
              </span>
            )}
            {(["ticket", "change"] as const).map(
              (key) =>
                prior[key] && (
                  <span key={key} className="block">
                    {t(`proof.${key}`)} ·{" "}
                    {prior[key].startsWith("https://") ? (
                      <a href={prior[key]} target="_blank" rel="noreferrer">
                        {prior[key]}
                      </a>
                    ) : (
                      prior[key]
                    )}
                  </span>
                ),
            )}
          </details>
        </>
      )}
      {can && active && (
        <button type="button" className="btn max-w-full py-1 whitespace-normal" onClick={() => setOpen(true)}>
          {prior ? t("proof.edit") : t("proof.handoff")}
        </button>
      )}
      {open && <Edit item={item} prior={prior} close={() => setOpen(false)} />}
    </div>
  );
}
