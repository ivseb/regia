// Portale: «Da firmare» (/portale/firma/$step). La persona di business trova qui, con il solo ruolo «Richiedente»,
// ciò che deve firmare: il riepilogo di un ciclo di accettazione dei test o la versione di un documento controllato.
// Non apre l'elemento (non ha il ruolo per leggerlo): il server dà il riepilogo dal passo (GET /approvals/steps/{id}/firma).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, Loading, SectionTitle, date, useInvioUnico } from "../ui";
import { useT } from "../i18n/react";
import type { Key } from "../i18n/core";
import { Markdown } from "../markdown";
import { dafareApi } from "../dafareApi";
import { testingApi, type AcceptanceReview, type PageToSign } from "../testingApi";
import { ExitLines, TraceTable } from "./test/Accettazione";
import { OutcomeTag } from "./test/ui";

export function PortalFirma({ step }: { step: string }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["firma", step], queryFn: () => testingApi.stepSign(step), retry: false });
  const [note, setNote] = useState("");
  const [done, setDone] = useState<"approved" | "rejected" | null>(null);
  const decide = useInvioUnico({
    mutationFn: (d: "approved" | "rejected") => dafareApi.decide(step, d, note.trim()).then(() => d),
    onSuccess: (d) => {
      setDone(d);
      void qc.invalidateQueries({ queryKey: ["inbox"] });
      void qc.invalidateQueries({ queryKey: ["portale-da-decidere"] });
    },
  });
  const d = q.data;
  const isAcc = d?.kind === "test_acceptance";
  return (
    <div className="mx-auto max-w-4xl" data-testid="portale-firma">
      <header className="flex flex-col gap-2 px-4 pt-6 pb-4 md:px-7">
        <span className="font-mono text-[11.5px] text-muted">{t("test.firma.path")}</span>
        <h1 className="m-0 text-[30px] leading-[1.08] font-bold tracking-[-0.02em] md:text-[34px]">{isAcc ? t("test.firma.acceptance") : d ? t("test.firma.document") : t("test.firma.title")}</h1>
      </header>
      <div className="flex flex-col gap-5 px-4 pb-10 md:px-7">
        <Link to="/portale" className="self-start text-[13px]">
          {t("test.firma.back")}
        </Link>
        {q.isPending && <Loading />}
        {q.error && <p role="alert" className="m-0 border-l-[3px] border-flag pl-3">{t("test.firma.gone")}</p>}
        {d?.kind === "test_acceptance" && <AcceptanceBody r={d.review} />}
        {d?.kind === "page" && <PageBody p={d.page} />}
        {done ? (
          <p role="status" className="m-0 border-l-[3px] border-ok pl-3 text-[14.5px]" data-testid="firma-registrata">
            {done === "approved" ? t("test.firma.signedDone") : t("test.firma.rejectedDone")}
          </p>
        ) : (
          d && (
            <section className="flex flex-col gap-3 border-t border-rule pt-4" aria-label={t("test.firma.title")}>
              <label className="flex flex-col gap-1">
                <span className="label">{t("test.firma.note")}</span>
                <textarea className="field min-h-[4rem]" maxLength={4000} value={note} onChange={(e) => setNote(e.target.value)} />
                <span className="text-[12px] text-muted">{t("test.firma.noteHint")}</span>
              </label>
              <ErrorNote error={decide.error} />
              <div className="flex flex-wrap gap-2">
                <button type="button" className="btn btn-primary touch-44" disabled={decide.isPending} onClick={() => decide.mutate("approved")}>
                  {t("test.firma.sign")}
                </button>
                <button type="button" className="btn touch-44" disabled={decide.isPending || !note.trim()} onClick={() => decide.mutate("rejected")}>
                  {t("test.firma.reject")}
                </button>
              </div>
            </section>
          )
        )}
      </div>
    </div>
  );
}

function AcceptanceBody({ r }: { r: AcceptanceReview }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-5">
      <p className="m-0 max-w-3xl text-[15px]">{t("test.firma.acceptanceIntro", { cycle: r.cycle.name, project: `${r.project.key} ${r.project.title}` })}</p>
      <section className="flex flex-col gap-2" aria-label={t("test.exit.title")}>
        <SectionTitle>{t("test.exit.title")}</SectionTitle>
        <ExitLines exit={r.exit} />
      </section>
      <section className="flex flex-col gap-2" aria-label={t("test.firma.cases")}>
        <SectionTitle>{t("test.firma.cases")}</SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">{t("test.firma.casesHint")}</p>
        {r.cases.length === 0 && <p className="m-0 text-muted">{t("test.firma.noCases")}</p>}
        <ul className="m-0 flex list-none flex-col p-0">
          {r.cases.map((c) => (
            <li key={c.key} className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-hair py-1.5">
              <span className="font-mono text-[12px] text-muted">{c.key}</span>
              <span className="min-w-0 flex-1 break-words">{c.title}</span>
              <OutcomeTag outcome={c.status} />
            </li>
          ))}
        </ul>
      </section>
      <section className="flex flex-col gap-2" aria-label={t("test.firma.defects")}>
        <SectionTitle>{t("test.firma.defects")}</SectionTitle>
        {r.defects.length === 0 && <p className="m-0 text-muted">{t("test.firma.noDefects")}</p>}
        <ul className="m-0 flex list-none flex-col p-0">
          {r.defects.map((x) => (
            <li key={x.key} className="flex flex-wrap items-baseline gap-x-3 border-b border-hair py-1.5">
              <span className="font-mono text-[12px] text-muted">{x.key}</span>
              <span className="min-w-0 flex-1 break-words">{x.summary}</span>
              <span className="text-[12px] text-muted">{t(`test.sev.${x.severity || "unknown"}` as Key)}</span>
            </li>
          ))}
        </ul>
      </section>
      <section className="flex flex-col gap-2" aria-label={t("test.firma.matrix")}>
        <SectionTitle>{t("test.firma.matrix")}</SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">{t("test.firma.matrixHint")}</p>
        <p className="m-0 text-[12.5px] tabular">{t("test.firma.matrixCount", { shown: r.matrix.shown, total: r.matrix.total, uncovered: r.matrix.uncovered })}</p>
        <TraceTable rows={r.matrix.rows} kinds={r.matrix.kinds} links={false} />
      </section>
    </div>
  );
}

function PageBody({ p }: { p: PageToSign }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3">
      <p className="m-0 max-w-3xl text-[15px]">{t("test.firma.documentIntro", { version: p.version, title: p.title })}</p>
      <p className="m-0 text-[12.5px] text-muted">
        {t("test.firma.docMeta", { version: p.version, author: p.author })} {date(p.created_at)}
        {p.note ? ` · ${p.note}` : ""}
      </p>
      <article className="border border-rule p-4" data-testid="documento-da-firmare">
        <Markdown text={p.body} />
      </article>
    </div>
  );
}
