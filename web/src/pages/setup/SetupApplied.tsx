// «Che cosa ha portato» il punto di partenza: modelli, processi, norme, comitati e parti del prodotto accese, con il
// ripristino di un processo di partenza modificato.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, type Definition } from "../../api";
import { setupApi, modelKey, MODEL_KEYS, type Applied as AppliedData, type AppliedProcess } from "../../api/setupApi";
import { diffList, type Change } from "../../configHub/differences";
import { ErrorNote, Loading, SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

export function SetupApplied() {
  const t = useT();
  const qc = useQueryClient();
  const applied = useQuery({ queryKey: ["avvio", "applicato"], queryFn: setupApi.applied });
  const [restoring, setRestoring] = useState<string | null>(null);
  const verify = useMutation({
    mutationFn: (key: string) => setupApi.verify(key),
    onSuccess: (data) => qc.setQueryData(["avvio", "applicato"], data),
  });
  if (applied.isPending) return <Loading />;
  if (!applied.data) return <ErrorNote error={applied.error} />;
  const a = applied.data;
  return (
    <div className="flex flex-col gap-6">
      <p className="m-0 max-w-3xl text-muted">{t("settings.avvio.applicato.intro")}</p>

      {a.models.length > 0 && (
        <section className="flex flex-col" aria-label={t("settings.avvio.applicato.modelli")}>
          <SectionTitle>{t("settings.avvio.applicato.modelli")}</SectionTitle>
          {a.models.map((m) => (
            <div key={m.key} className="border-b border-hair py-2">
              <span className="font-semibold">{t(modelKey(m.key, "nome"))}</span>
              <span className="text-muted">
                {" "}
                —{" "}
                {m.applied_by
                  ? t("settings.avvio.applicato.il", { date: date(m.applied_at), by: m.applied_by })
                  : t("settings.avvio.applicato.theSystem", { date: date(m.applied_at) })}
              </span>
            </div>
          ))}
        </section>
      )}

      {a.processes.length > 0 && (
        <section className="flex flex-col" aria-label={t("settings.avvio.applicato.processes")}>
          <SectionTitle>{t("settings.avvio.applicato.processes")}</SectionTitle>
          {a.processes.map((p) => (
            <div
              key={p.key}
              className="flex flex-col gap-2 border-b border-hair py-2.5"
              data-testid={`processo-${p.key}`}
              data-state={p.state}
            >
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                <span className="min-w-0 flex-1 basis-56">
                  <span className="font-semibold">{p.name}</span>
                  <span className="text-[12.5px] text-muted">
                    {" "}
                    · {p.type_name} · {t("settings.avvio.versione", { n: p.version })}
                  </span>
                  {p.model && (MODEL_KEYS as string[]).includes(p.model) && (
                    <span className="text-[12.5px] text-muted">
                      {" "}
                      · {t("settings.avvio.carriedBy", { name: t(modelKey(p.model, "nome")) })}
                    </span>
                  )}
                </span>
                <span
                  className={`font-mono text-[11.5px] ${p.state === "modified" ? "font-semibold text-danger" : "text-muted"}`}
                >
                  {t(`settings.avvio.processo.${p.state}` as Key)}
                </span>
                {p.restored_at && (
                  <span className="text-[12px] text-muted">
                    {t("settings.avvio.restoredOn", { date: date(p.restored_at) })}
                  </span>
                )}
                {p.state === "modified" && restoring !== p.key && (
                  <button
                    className="btn"
                    onClick={() => setRestoring(p.key)}
                    aria-label={t("settings.avvio.restorePackage", { name: p.name })}
                  >
                    {t("settings.avvio.ripristina")}
                  </button>
                )}
              </div>
              {restoring === p.key && (
                <RestorePanel
                  p={p}
                  onClose={() => setRestoring(null)}
                  onDone={(data) => qc.setQueryData(["avvio", "applicato"], data)}
                />
              )}
            </div>
          ))}
        </section>
      )}

      {a.catalogs.length > 0 && (
        <section className="flex flex-col" aria-label={t("settings.avvio.applicato.catalogs_it")}>
          <SectionTitle>{t("settings.avvio.applicato.catalogs_it")}</SectionTitle>
          {a.catalogs.map((c) => (
            <div
              key={c.key}
              className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-hair py-2.5"
              data-testid={`catalogo-${c.key}`}
              data-unverified={c.unverified ? "true" : "false"}
            >
              <span className="min-w-0 flex-1 basis-56">
                <span className="font-semibold">{c.name}</span>
                {c.model && (MODEL_KEYS as string[]).includes(c.model) && (
                  <span className="text-[12.5px] text-muted">
                    {" "}
                    · {t("settings.avvio.carriedBy", { name: t(modelKey(c.model, "nome")) })}
                  </span>
                )}
              </span>
              {c.unverified ? (
                <>
                  <span className="border border-danger px-1.5 font-mono text-[11.5px] text-danger">
                    {t("settings.avvio.toVerify")}
                  </span>
                  <button
                    className="btn"
                    disabled={verify.isPending}
                    onClick={() => verify.mutate(c.key)}
                    aria-label={t("settings.avvio.markVerified", { name: c.name })}
                  >
                    {t("settings.avvio.markVerifiedShort")}
                  </button>
                </>
              ) : (
                <span className="text-[12.5px] text-ok">
                  {t("settings.avvio.verifiedOn", { date: date(c.verified_at), by: c.verified_by ?? "—" })}
                </span>
              )}
            </div>
          ))}
          {a.catalogs.some((c) => c.unverified) && (
            <p role="note" className="mt-2 mb-0 text-[12.5px] text-muted">
              {t("settings.avvio.regulationNote")}
            </p>
          )}
          <ErrorNote error={verify.error} />
        </section>
      )}

      {a.bodies.length > 0 && (
        <section className="flex flex-col" aria-label={t("settings.avvio.applicato.organi")}>
          <SectionTitle>{t("settings.avvio.applicato.organi")}</SectionTitle>
          {a.bodies.map((b) => (
            <div key={b.key} className="flex flex-wrap items-center gap-x-3 border-b border-hair py-2">
              <span className="min-w-0 flex-1 basis-48">{b.name}</span>
              <span className="text-[12.5px] text-muted">
                {t("settings.avvio.carriedBy", { name: t(modelKey(b.model, "nome")) })}
              </span>
            </div>
          ))}
        </section>
      )}

      <section className="flex flex-col" aria-label={t("settings.avvio.kind.module")}>
        <SectionTitle>{t("settings.avvio.kind.module")}</SectionTitle>
        {a.modules.map((m) => (
          <div key={m.key} className="flex gap-3 border-b border-hair py-2">
            <span className="flex-1">{m.name}</span>
            <span className={`font-mono text-[11.5px] ${m.enabled ? "text-ok" : "text-muted"}`}>
              {m.enabled ? t("settings.modules.on") : t("settings.modules.off")}
            </span>
          </div>
        ))}
        <Link to="/settings/modules" className="touch-44 mt-2 inline-flex items-center text-accent underline">
          {t("settings.avvio.manageModules")}
        </Link>
      </section>
    </div>
  );
}

function RestorePanel({
  p,
  onClose,
  onDone,
}: {
  p: AppliedProcess;
  onClose: () => void;
  onDone: (a: AppliedData) => void;
}) {
  const t = useT();
  const prev = useQuery({ queryKey: ["avvio", "ripristino", p.key], queryFn: () => setupApi.restorePreview(p.key) });
  const run = useMutation({
    mutationFn: (version: number) => setupApi.restore(p.key, version),
    onSuccess: (data) => {
      onDone(data);
      onClose();
    },
  });
  const d = prev.data;
  const changes: Change[] = d && d.current ? diffDefinitions(d.current, d.original, t) : [];
  return (
    <div className="flex flex-col gap-3 border border-rule p-3" data-testid="ripristino-pannello">
      <span className="label">{t("settings.avvio.whatChanges")}</span>
      {prev.isPending && <Loading />}
      <ErrorNote error={prev.error} />
      {d && (
        <>
          <p className="m-0 text-[13px]">
            {t("settings.avvio.restorationExplain", { name: d.name, version: d.version })}
          </p>
          {changes.length === 0 && <p className="m-0 text-muted">{t("settings.avvio.noDifference")}</p>}
          <ul className="m-0 flex list-none flex-col gap-2 p-0">
            {changes.map((c, i) => (
              <li
                key={i}
                className="flex flex-col gap-0.5 border-b border-hair pb-2 text-[13px]"
                data-testid="ripristino-differenza"
              >
                <span className="font-semibold">{c.label}</span>
                <span className="text-muted">
                  {t("settings.avvio.ora")}: {c.before}
                </span>
                <span>
                  {t("settings.avvio.dopo")}: {c.after}
                </span>
              </li>
            ))}
          </ul>
          {d.has_draft && (
            <p role="note" className="m-0 text-[12.5px] text-danger">
              {t("settings.avvio.draftReplaced")}
            </p>
          )}
          {d.elements > 0 && (
            <p className="m-0 text-[12.5px] text-muted">{t("settings.avvio.elementsRemain", { count: d.elements })}</p>
          )}
          <ErrorNote
            error={
              run.error instanceof ApiError && run.error.status === 409
                ? new ApiError(409, "conflict", t("settings.avvio.versionChanged"))
                : run.error
            }
          />
          <div className="flex flex-wrap gap-2">
            <button
              className="btn btn-primary"
              disabled={run.isPending || !d.modified}
              onClick={() => run.mutate(d.version)}
            >
              {run.isPending ? t("settings.avvio.ripristino") : t("settings.avvio.confirmRestore")}
            </button>
            <button className="btn" onClick={onClose}>
              {t("settings.common.annulla")}
            </button>
          </div>
        </>
      )}
    </div>
  );
}

/** Differenze tra la versione in uso e quella di partenza, in parole: fasi, passaggi, gate e regole. */
function diffDefinitions(cur: Definition, orig: Definition, t: ReturnType<typeof useT>): Change[] {
  const phase = (x: Definition["phases"][number]) =>
    `${x.category}${x.description ? ` · ${x.description}` : ""}${x.off_path ? ` · ${t("settings.avvio.offPath")}` : ""}`;
  const step = (x: Definition["transitions"][number]) =>
    [
      x.label,
      (x.roles ?? []).join(", "),
      (x.gates ?? []).length ? `${t("settings.avvio.gate")}: ${(x.gates ?? []).join(", ")}` : "",
      x.when ?? "",
    ]
      .filter(Boolean)
      .join(" · ") || "—";
  return [
    ...diffList(
      t("settings.avvio.fase"),
      cur.phases ?? [],
      orig.phases ?? [],
      (x) => x.name,
      (x) => x.name,
      phase,
    ),
    ...diffList(
      t("settings.avvio.passaggio"),
      cur.transitions ?? [],
      orig.transitions ?? [],
      (x) => `${(x.from ?? []).join("+")}>${x.to}`,
      (x) => `${(x.from ?? []).join(", ")} → ${x.to}`,
      step,
    ),
    ...diffList(
      t("settings.avvio.gate"),
      cur.gates ?? [],
      orig.gates ?? [],
      (x) => x.key,
      (x) => x.name || x.key,
      (x) => x.condition || x.check || x.message || "—",
    ),
    ...diffList(
      t("settings.avvio.regola"),
      cur.rules ?? [],
      orig.rules ?? [],
      (x) => x.key,
      (x) => x.name || x.key,
      (x) => `${x.on}${x.when ? ` · ${x.when}` : ""} · ${(x.actions ?? []).map((a) => a.kind).join(", ")}`,
    ),
  ];
}
