// Pannello fornitore, terza ondata di correzioni di usabilità.
// G24: «Annulla l'accettazione» di un SAL o di un deliverable accettati per errore, con il motivo.
// G25: «Invita il contatto del fornitore»: una persona nuova entra con il solo ruolo sul work package.
import { useState } from "react";
import { date } from "../../ui";
import { useT } from "../../i18n/react";
import { projectsApi } from "../../projectsApi";

type Run = (fn: () => Promise<unknown>) => Promise<void>;

/** «Annulla l'accettazione»: il pulsante apre il motivo, obbligatorio; poi si conferma. */
export function RevokeAcceptance({
  busy,
  help,
  onRevoke,
}: {
  busy: boolean;
  help: string;
  onRevoke: (note: string) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [note, setNote] = useState("");
  if (!open) {
    return (
      <button
        type="button"
        className="btn btn-quiet touch-44 self-start px-0 underline"
        disabled={busy}
        onClick={() => setOpen(true)}
      >
        {t("progetti.rettifiche.revoke.open")}
      </button>
    );
  }
  return (
    <form
      className="flex w-full flex-col gap-2 border-l-2 border-flag pl-3"
      aria-label={t("progetti.rettifiche.revoke.open")}
      data-testid="annulla-accettazione"
      onSubmit={(e) => {
        e.preventDefault();
        if (note.trim()) {
          onRevoke(note.trim());
          setOpen(false);
          setNote("");
        }
      }}
    >
      <p className="m-0 text-[12.5px]">{help}</p>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("progetti.rettifiche.revoke.reason")}</span>
        <input
          className="field"
          maxLength={500}
          required
          autoFocus
          value={note}
          onChange={(e) => setNote(e.target.value)}
        />
      </label>
      <span className="flex flex-wrap gap-2">
        <button type="submit" className="btn btn-danger touch-44" disabled={busy || !note.trim()}>
          {t("progetti.rettifiche.revoke.confirm")}
        </button>
        <button type="button" className="btn btn-quiet touch-44" onClick={() => setOpen(false)}>
          {t("progetti.rettifiche.revoke.keep")}
        </button>
      </span>
    </form>
  );
}

/** Chi ha annullato l'accettazione, quando e perché. */
export function RevokedLine({ who, when, note }: { who: string | null; when: string; note: string }) {
  const t = useT();
  return (
    <span className="text-[12px] font-semibold text-flag" data-testid="accettazione-annullata">
      {t("progetti.rettifiche.revoke.done", { who: who ?? "—", when: date(when) })}
      {note ? ` · ${note}` : ""}
    </span>
  );
}

/** «Invita il contatto del fornitore»: nome ed email; l'invito parte per email o lo manda l'amministratore. */
export function InviteContact({ itemId, busy, run }: { itemId: string; busy: boolean; run: Run }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [done, setDone] = useState<{ invited: boolean; emailed: boolean } | null>(null);
  const emailOk = /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim());
  if (!open) {
    return (
      <span className="flex flex-col gap-1">
        {done && (
          <span role="status" className="text-[12.5px]" data-testid="invito-esito">
            {!done.invited
              ? t("progetti.rettifiche.contact.existing")
              : done.emailed
                ? t("progetti.rettifiche.contact.emailed")
                : t("progetti.rettifiche.contact.notEmailed")}
          </span>
        )}
        <button
          type="button"
          className="btn btn-quiet touch-44 self-start px-0 underline"
          disabled={busy}
          onClick={() => {
            setOpen(true);
            setDone(null);
          }}
        >
          {t("progetti.rettifiche.contact.invite")}
        </button>
      </span>
    );
  }
  return (
    <form
      className="flex flex-col gap-2 border-l-2 border-rule pl-3"
      aria-label={t("progetti.rettifiche.contact.invite")}
      data-testid="invita-contatto"
      onSubmit={(e) => {
        e.preventDefault();
        if (!emailOk) return;
        void run(async () => {
          const r = await projectsApi.inviteContact(itemId, { email: email.trim(), display_name: name.trim() });
          setDone({ invited: r.invited, emailed: r.emailed });
          setOpen(false);
          setName("");
          setEmail("");
          return r.supplier;
        });
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">{t("progetti.rettifiche.contact.inviteHelp")}</p>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label">{t("progetti.rettifiche.contact.name")}</span>
          <input className="field" maxLength={120} autoFocus value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("progetti.rettifiche.contact.email")}</span>
          <input
            type="email"
            className="field"
            maxLength={254}
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </label>
      </div>
      <span className="flex flex-wrap gap-2">
        <button type="submit" className="btn btn-primary touch-44" disabled={busy || !emailOk}>
          {t("progetti.rettifiche.contact.send")}
        </button>
        <button type="button" className="btn btn-quiet touch-44" onClick={() => setOpen(false)}>
          {t("progetti.fornitori.cancel")}
        </button>
      </span>
    </form>
  );
}
