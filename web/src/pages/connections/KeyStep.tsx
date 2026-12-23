// La chiave della pipeline: si crea per una sola applicazione, si vede una volta e si toglie quando non serve più.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { connectionsApi, type Connection, type NewKey, type PipelineKey } from "../../api/connectionsApi";
import { ConfirmButton, CopyBox } from "../../components/adminUi";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { plainName, type System } from "../../lib/pipelinePieces";
import { useT } from "../../i18n/react";
import { giorno } from "../devsecops/parts";

const DAYS = [365, 180, 90];

function KeyRow({ k, onRevoke, busy }: { k: PipelineKey; onRevoke: () => void; busy: boolean }) {
  const t = useT();
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 border-b border-hair py-2">
      <span className="min-w-0">
        <code className="font-mono">{k.hint}…</code>{" "}
        <span className="text-muted">
          {t("connections.key.by", { who: k.created_by, date: giorno(k.expires_at) })}{" "}
          {k.last_used_at ? t("connections.key.used", { date: giorno(k.last_used_at) }) : t("connections.key.unused")}
        </span>
      </span>
      <ConfirmButton
        label={t("connections.key.revoke")}
        confirm={t("connections.key.revokeSure")}
        danger
        pending={busy}
        onConfirm={onRevoke}
      />
    </li>
  );
}

export function KeyStep({
  c,
  system,
  service,
  onService,
}: {
  c: Connection;
  system: System;
  service: string;
  onService: (s: string) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const app = c.application.id;
  const reload = () => qc.invalidateQueries({ queryKey: ["connections"] });
  const [days, setDays] = useState(DAYS[0]);
  const [fresh, setFresh] = useState<NewKey | null>(null);
  const create = useMutation({
    mutationFn: () => connectionsApi.createKey(app, days, service),
    onSuccess: async (k) => {
      setFresh(k);
      await reload();
    },
  });
  const revoke = useMutation({ mutationFn: connectionsApi.revokeKey, onSuccess: reload });
  const has = c.keys.length > 0;
  const known = c.application.services.some((s) => s.name === service);
  return (
    <>
      <form
        className="flex flex-wrap items-start gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          create.mutate();
        }}
      >
        <label className="flex max-w-xl min-w-0 flex-1 basis-64 flex-col gap-1">
          <span>{t("connections.s3.service")}</span>
          <input
            className="field"
            value={service}
            maxLength={120}
            autoComplete="off"
            list="connection-services"
            onChange={(e) => onService(e.target.value)}
            onBlur={() => known || onService(plainName(service))}
          />
          <datalist id="connection-services">
            {c.application.services.map((s) => (
              <option key={s.id} value={s.name} />
            ))}
          </datalist>
          <span className="text-[13px] text-muted">{t("connections.s3.serviceHint")}</span>
        </label>
        <label className="flex flex-col gap-1">
          <span>{t("connections.s3.days")}</span>
          <Select className="field" value={String(days)} onChange={(e) => setDays(Number(e.target.value))}>
            {DAYS.map((d) => (
              <option key={d} value={d}>
                {t(`connections.s3.d${d as 365 | 180 | 90}`)}
              </option>
            ))}
          </Select>
        </label>
        <button
          type="submit"
          className={`btn sm:mt-7 ${has ? "" : "btn-primary"}`}
          disabled={!plainName(service) || create.isPending}
        >
          {t(has ? "connections.key.another" : "connections.key.create")}
        </button>
      </form>
      <ErrorNote error={create.error ?? revoke.error} />
      {fresh && c.keys.some((k) => k.id === fresh.id) && (
        <CopyBox
          title={t("connections.key.copy")}
          value={fresh.secret}
          note={`${t("connections.key.once")} ${t(`connections.secret.${system}`)}`}
        />
      )}
      {has && !fresh && <p className="m-0 text-muted">{t("connections.key.have")}</p>}
      {has && (
        <details>
          <summary className="cursor-pointer text-accent">
            {t("connections.key.list", { count: c.keys.length })}
          </summary>
          <ul className="m-0 list-none p-0">
            {c.keys.map((k) => (
              <KeyRow key={k.id} k={k} busy={revoke.isPending} onRevoke={() => revoke.mutate(k.id)} />
            ))}
          </ul>
        </details>
      )}
    </>
  );
}
