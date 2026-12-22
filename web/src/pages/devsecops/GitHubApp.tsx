// GitHub App con un clic (manifest flow): Regia prepara la App con i permessi giusti, la persona
// conferma su GitHub e la installa sui repository; Regia legge da sola App ID, chiave e
// installation ID. Due App: quella di lettura (la credenziale dell'integrazione) e quella
// facoltativa «azioni» (avvia le operazioni, apre le pull request). Il backend è in
// internal/modules/devsecops/connectors/github/manifest.go.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { githubApi, type Integration, type ManifestInput } from "../../api/githubApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { ConfirmButton, Tag } from "../../components/adminUi";
import { useT } from "../../i18n/react";

/** Prepara il manifest e manda il browser alla pagina di Regia che lo spedisce a GitHub. */
function useStartManifest() {
  return useMutation({
    mutationFn: (i: ManifestInput) => githubApi.startManifest(i),
    onSuccess: (r) => window.location.assign(r.start_url),
  });
}

/** Nuova integrazione: la strada consigliata, con tre passi spiegati. */
export function AppWizard() {
  const t = useT();
  const start = useStartManifest();
  const [owner, setOwner] = useState("");
  const [ownerType, setOwnerType] = useState<"" | "organization" | "user">("");
  const [baseURL, setBaseURL] = useState("https://api.github.com");
  const [name, setName] = useState("GitHub");
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        start.mutate({
          kind: "read",
          owner: owner.trim(),
          owner_type: ownerType || undefined,
          base_url: baseURL,
          name,
        });
      }}
    >
      <SectionTitle>{t("github.app.wizard.title")}</SectionTitle>
      <p className="m-0">{t("github.app.wizard.intro")}</p>
      <ol className="m-0 flex flex-col gap-1.5 pl-5 text-[13.5px]">
        <li>{t("github.app.wizard.step1")}</li>
        <li>{t("github.app.wizard.step2")}</li>
        <li>{t("github.app.wizard.step3")}</li>
      </ol>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("github.app.wizard.owner")}</span>
        <input
          className="field font-mono"
          required
          value={owner}
          placeholder={t("github.app.wizard.ownerPh")}
          onChange={(e) => setOwner(e.target.value)}
        />
        <span className="text-[12px] text-muted">{t("github.app.wizard.ownerHelp")}</span>
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("github.app.wizard.ownerType")}</span>
        <Select className="field" value={ownerType} onChange={(e) => setOwnerType(e.target.value as typeof ownerType)}>
          <option value="">{t("github.app.wizard.ownerAuto")}</option>
          <option value="organization">{t("github.app.wizard.ownerOrg")}</option>
          <option value="user">{t("github.app.wizard.ownerUser")}</option>
        </Select>
      </label>
      <details>
        <summary className="cursor-pointer text-muted">{t("github.app.wizard.more")}</summary>
        <div className="mt-3 flex flex-col gap-3">
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("github.app.wizard.name")}</span>
            <input className="field" maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("github.app.wizard.baseUrl")}</span>
            <input className="field font-mono" value={baseURL} onChange={(e) => setBaseURL(e.target.value)} />
            <span className="text-[12px] text-muted">{t("github.app.wizard.baseUrlHelp")}</span>
          </label>
          <PermissionList kind="read" />
        </div>
      </details>
      <ErrorNote error={start.error} />
      <div>
        <button className="btn btn-primary" disabled={start.isPending || !owner.trim()}>
          {t("github.app.wizard.go")}
        </button>
      </div>
    </form>
  );
}

function PermissionList({ kind }: { kind: "read" | "actions" }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-1 text-[12.5px]">
      <span className="label">{t("github.app.perms.title")}</span>
      <span className="text-muted">{kind === "read" ? t("github.app.perms.read") : t("github.app.perms.actions")}</span>
    </div>
  );
}

/** Stato della App di lettura: da installare, oppure un token da sostituire con la App. */
export function ReadAppStatus({ it }: { it: Integration }) {
  const t = useT();
  const start = useStartManifest();
  if (it.app_pending) {
    return (
      <div role="status" className="flex flex-col gap-2 border-l-2 border-flag pl-3">
        <span className="font-semibold">{t("github.app.read.pendingTitle")}</span>
        <span className="text-[13px]">{t("github.app.read.pendingText")}</span>
        {it.app_install_url && (
          <a className="btn btn-primary self-start py-1.5 no-underline" href={it.app_install_url}>
            {t("github.app.read.install")}
          </a>
        )}
      </div>
    );
  }
  if (it.config.auth_mode !== "token") return null;
  return (
    <div className="flex flex-col gap-2 border-l-2 border-accent pl-3">
      <span className="font-semibold">{t("github.app.read.tokenTitle")}</span>
      <span className="text-[13px]">{t("github.app.read.tokenText")}</span>
      <ErrorNote error={start.error} />
      <button
        className="btn self-start py-1.5"
        disabled={start.isPending}
        onClick={() => start.mutate({ kind: "read", integration_id: it.id })}
      >
        {t("github.app.read.switch")}
      </button>
    </div>
  );
}

/** La App facoltativa «Regia (azioni)». */
export function ActionsAppSection({ it }: { it: Integration }) {
  const t = useT();
  const qc = useQueryClient();
  const start = useStartManifest();
  const remove = useMutation({
    mutationFn: () => githubApi.removeActionsApp(it.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["gh-integrations"] }),
  });
  return (
    <section className="flex flex-col gap-2" aria-label={t("github.app.actions.title")}>
      <SectionTitle>{t("github.app.actions.title")}</SectionTitle>
      <p className="m-0 text-[13px]">{t("github.app.actions.why")}</p>
      {it.actions_app === "none" && (
        <button
          className="btn self-start py-1.5"
          disabled={start.isPending || it.app_pending}
          onClick={() => start.mutate({ kind: "actions", integration_id: it.id })}
        >
          {t("github.app.actions.create")}
        </button>
      )}
      {it.actions_app === "pending" && (
        <div role="status" className="flex flex-col gap-2 border-l-2 border-flag pl-3">
          <span className="text-[13px]">{t("github.app.actions.pendingText")}</span>
          {it.actions_install_url && (
            <a className="btn btn-primary self-start py-1.5 no-underline" href={it.actions_install_url}>
              {t("github.app.actions.install")}
            </a>
          )}
        </div>
      )}
      {it.actions_app === "ready" && (
        <div className="flex flex-wrap items-center gap-2">
          <Tag tone="ok">{t("github.app.actions.ready")}</Tag>
          {it.actions_install_url && (
            <a className="btn py-1.5 no-underline" href={it.actions_install_url}>
              {t("github.app.actions.repos")}
            </a>
          )}
          <ConfirmButton
            label={t("github.app.actions.remove")}
            confirm={t("github.app.actions.removeConfirm")}
            danger
            pending={remove.isPending}
            onConfirm={() => remove.mutate()}
          />
        </div>
      )}
      <ErrorNote error={start.error ?? remove.error} />
      <details>
        <summary className="cursor-pointer text-[12.5px] text-muted">{t("github.app.actions.details")}</summary>
        <div className="mt-2 flex flex-col gap-2 text-[12.5px]">
          <PermissionList kind="actions" />
          <span className="text-muted">{t("github.app.actions.detailsText")}</span>
        </div>
      </details>
    </section>
  );
}

/** L'esito del ritorno da GitHub (?app=installed|error). */
export function AppReturnNotice({
  app,
  reason,
  kind,
  onClose,
}: {
  app?: string;
  reason?: string;
  kind?: string;
  onClose: () => void;
}) {
  const t = useT();
  if (app !== "installed" && app !== "error") return null;
  const ok = app === "installed";
  return (
    <div
      role="status"
      className={`mx-4 mt-4 flex max-w-[760px] flex-col gap-1 border-l-2 pl-3 md:mx-7 ${ok ? "border-ok" : "border-danger"}`}
    >
      <span className={`font-semibold ${ok ? "text-ok" : "text-danger"}`}>
        {ok
          ? kind === "actions"
            ? t("github.app.return.actionsOk")
            : t("github.app.return.readOk")
          : t("github.app.return.error")}
      </span>
      {ok && kind !== "actions" && <span className="text-[13px]">{t("github.app.return.readNext")}</span>}
      {ok && kind === "actions" && <span className="text-[13px]">{t("github.app.return.actionsNext")}</span>}
      {!ok && reason && <span className="text-[13px]">{reason}</span>}
      <button className="btn self-start py-1" onClick={onClose}>
        {t("github.app.return.close")}
      </button>
    </div>
  );
}
