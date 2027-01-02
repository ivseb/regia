import { useLabels } from "../programs/Fields";
// Portale: «Da firmare» (/portal/signature/$step). La persona di business trova qui, con il solo ruolo «Richiedente»,
// ciò che deve firmare: il riepilogo di un ciclo di accettazione dei test o la versione di un documento controllato.
// Non apre l'elemento (non ha il ruolo per leggerlo): il server dà il riepilogo dal passo (GET /approvals/steps/{id}/signature).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, Loading, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { PageMarkdown } from "../../components/kbMarkdown";
import { todoApi } from "../../api/todoApi";
import { testingApi, type AcceptanceReview, type PageToSign, type StepDecided } from "../../api/testingApi";
import { ExitLines, TraceTable } from "../test/Acceptance";
import { OutcomeTag } from "../test/ui";
import { deliveryOf } from "../test/context";

export function PortalSignature({ step }: { step: string }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["firma", step], queryFn: () => testingApi.stepSign(step), retry: false });
  const [note, setNote] = useState("");
  const [done, setDone] = useState<"approved" | "rejected" | null>(null);
  // firmare e respingere non si annullano: prima una conferma con il riepilogo di cosa succede.
  const [confirm, setConfirm] = useState<"approved" | "rejected" | null>(null);
  const decide = useSingleSubmission({
    mutationFn: (d: "approved" | "rejected") => todoApi.decide(step, d, note.trim()).then(() => d),
    onSuccess: (d) => {
      setDone(d);
      window.scrollTo({ top: 0 });
      void qc.invalidateQueries({ queryKey: ["inbox"] });
      void qc.invalidateQueries({ queryKey: ["portale-da-decidere"] });
    },
  });
  const d = q.data;
  const isAcc = d?.kind === "test_acceptance";
  const conditional = isAcc && !!d.review.conditions?.length;
  return (
    <div className="mx-auto max-w-4xl" data-testid="portale-firma">
      <header className="flex flex-col gap-2 px-4 pt-6 pb-4 md:px-7">
        <span className="font-mono text-[11.5px] text-muted">{t("test.firma.path")}</span>
        <h1 className="m-0 text-[30px] leading-[1.08] font-bold tracking-[-0.02em] md:text-[34px]">
          {isAcc ? t("test.firma.acceptance") : d ? t("test.firma.document") : t("test.firma.title")}
        </h1>
      </header>
      <div className="flex flex-col gap-5 px-4 pb-10 md:px-7">
        <Link to="/portal" className="self-start text-[13px]">
          {t("test.firma.back")}
        </Link>
        {q.isPending && <Loading />}
        {q.error && (
          <p role="alert" className="m-0 border-l-[3px] border-flag pl-3">
            {t("test.firma.gone")}
          </p>
        )}
        {/* se è già deciso, l'esito sta in cima e la frase che chiede di accettare non c'è più. */}
        {!done && d?.decided && <Decided d={d.decided} review={d.kind === "test_acceptance" ? d.review : undefined} />}
        {done && (
          <p role="status" className="m-0 border-l-[3px] border-ok pl-3 text-[14.5px]" data-testid="firma-registrata">
            {done === "approved" ? t("test.firma.signedDone") : t("test.firma.rejectedDone")}
          </p>
        )}
        {!done && d && !d.decided && d.asked && (
          <p className="m-0 max-w-3xl text-[13.5px] text-muted" data-testid="firma-chiesta-da">
            {t("test.firma.asked", { by: d.asked.by, date: date(d.asked.at) })}{" "}
            {d.asked.email && (
              <>
                {t("test.firma.question")}{" "}
                <a href={`mailto:${d.asked.email}`} className="text-accent underline">
                  {t("test.firma.questionTo", { email: d.asked.email })}
                </a>
              </>
            )}
          </p>
        )}
        {d?.kind === "test_acceptance" && <AcceptanceBody r={d.review} decided={!!d.decided} />}
        {d?.kind === "page" && <PageBody p={d.page} decided={!!d.decided} />}
        {done || d?.decided
          ? null
          : d && (
              <section className="flex flex-col gap-3 border-t border-rule pt-4" aria-label={t("test.firma.title")}>
                <label className="flex flex-col gap-1">
                  <span className="label">{t("test.firma.note")}</span>
                  <textarea
                    className="field min-h-[4rem]"
                    maxLength={4000}
                    value={note}
                    onChange={(e) => setNote(e.target.value)}
                  />
                  <span className="text-[12px] text-muted">{t("test.firma.noteHint")}</span>
                </label>
                <ErrorNote error={decide.error} />
                {confirm ? (
                  <div
                    role="alertdialog"
                    aria-label={t("test.firma.confirm.title")}
                    className="flex flex-col gap-2 border-l-[3px] border-flag pl-3"
                    data-testid="firma-conferma"
                  >
                    <p className="m-0">
                      {t(
                        confirm === "approved"
                          ? isAcc
                            ? "test.firma.confirm.signAcc"
                            : "test.firma.confirm.signDoc"
                          : "test.firma.confirm.reject",
                      )}
                    </p>
                    <div className="flex flex-wrap gap-2">
                      <button
                        type="button"
                        className="btn btn-primary touch-44"
                        disabled={decide.isPending}
                        onClick={() => decide.mutate(confirm)}
                      >
                        {confirm === "approved"
                          ? t(conditional ? "programs.signConditional" : "test.firma.confirm.yesSign")
                          : t("test.firma.confirm.yesReject")}
                      </button>
                      <button type="button" className="btn touch-44" onClick={() => setConfirm(null)}>
                        {t("test.firma.confirm.back")}
                      </button>
                    </div>
                  </div>
                ) : (
                  <div className="flex flex-col gap-2">
                    {/* cosa succede per ogni scelta, scritto sotto il pulsante. */}
                    <div className="flex flex-wrap gap-x-6 gap-y-3">
                      <span className="flex max-w-xs flex-col gap-1">
                        <button
                          type="button"
                          className="btn btn-primary touch-44 self-start"
                          disabled={decide.isPending}
                          onClick={() => setConfirm("approved")}
                        >
                          {t(conditional ? "programs.signConditional" : "test.firma.sign")}
                        </button>
                        <span className="text-[12px] text-muted">
                          {t(
                            conditional ? "programs.signHint" : isAcc ? "test.firma.ifSignAcc" : "test.firma.ifSignDoc",
                          )}
                        </span>
                      </span>
                      <span className="flex max-w-xs flex-col gap-1">
                        <button
                          type="button"
                          className="btn touch-44 self-start"
                          disabled={decide.isPending || !note.trim()}
                          onClick={() => setConfirm("rejected")}
                        >
                          {t("test.firma.reject")}
                        </button>
                        <span className="text-[12px] text-muted">{t("test.firma.ifReject")}</span>
                      </span>
                    </div>
                  </div>
                )}
              </section>
            )}
      </div>
    </div>
  );
}

/** l'esito della decisione già presa, in cima alla pagina; con che cosa si è deciso, dalla fotografia dei dati. */
function Decided({ d, review }: { d: StepDecided; review?: AcceptanceReview }) {
  const t = useT();
  const rejected = d.outcome === "rejected";
  const key = rejected
    ? d.mine
      ? "test.firma.decided.rejectedMine"
      : "test.firma.decided.rejected"
    : d.mine
      ? "test.firma.decided.signedMine"
      : "test.firma.decided.signed";
  return (
    <div
      role="status"
      className="m-0 flex flex-col gap-1 border-l-[3px] border-rule pl-3 text-[14.5px]"
      data-testid="firma-gia-decisa"
    >
      <span className="font-semibold">
        {d.outcome === "skipped" ? t("test.firma.decided.skipped") : t(key, { by: d.by || "—", when: date(d.at) })}
      </span>
      {d.note && <span className="text-muted">{t("test.firma.decided.note", { note: d.note })}</span>}
      {review && d.outcome !== "skipped" && <AtSign r={review} />}
    </div>
  );
}

/** «Al momento della firma: 3 criteri su 3 soddisfatti, 3 casi su 3 superati, nessun difetto aperto». */
function AtSign({ r }: { r: AcceptanceReview }) {
  const t = useT();
  if (!r.snapshot_at)
    return (
      <span className="text-[13px] text-muted" data-testid="firma-al-momento">
        {t("test.firma.atSign.none")}
      </span>
    );
  const lines = r.exit?.lines ?? [];
  const passed = r.cases.filter((c) => c.status === "passed").length;
  return (
    <span className="text-[13px]" data-testid="firma-al-momento">
      {t("test.firma.atSign.summary", {
        met: lines.filter((l) => l.ok).length,
        total: lines.length,
        passed,
        cases: r.cases.length,
        defects: r.defects.length,
        when: date(r.snapshot_at),
      })}
    </span>
  );
}

function AcceptanceBody({ r, decided }: { r: AcceptanceReview; decided: boolean }) {
  const t = useT();
  const l = useLabels();
  // Senza progetto si dice che cosa si consegna: applicazione e versione, change.
  const what = r.project.key
    ? t("test.firma.ofProject", { project: `${r.project.key} ${r.project.title}` })
    : t("test.firma.ofDelivery", { delivery: deliveryOf(r.cycle) });
  const intro = decided
    ? "test.firma.acceptanceIntroDecided"
    : r.cycle.status === "closed"
      ? "test.firma.acceptanceIntroClosed"
      : "test.firma.acceptanceIntroOpen";
  return (
    <div className="flex flex-col gap-5">
      {/* il ciclo può essere ancora aperto: la frase dice lo stato vero. */}
      <p className="m-0 max-w-3xl text-[15px]">{t(intro, { cycle: r.cycle.name, what })}</p>
      <Riepilogo r={r} decided={decided} />
      {!!r.obligations?.length && (
        <section className="grid gap-2">
          <h2 className="m-0 text-lg font-bold">{l("plan")}</h2>
          {r.obligations.map((x) => (
            <span key={x.name}>
              {x.name} · {x.signer} · {l(x.mandatory ? "mandatory" : "advisory")} · {l("status." + x.status)}
            </span>
          ))}
        </section>
      )}
      {!!r.conditions?.length && (
        <section className="grid gap-3 rounded-lg border border-rule p-4">
          <h2 className="m-0 text-lg font-bold">{t("programs.conditional")}</h2>
          {r.conditions.map((x) => (
            <div className="grid gap-1" key={x.ref}>
              <strong>
                {x.ref} · {x.rationale}
              </strong>
              <span>
                {t("programs.workaround")} · {x.workaround}
              </span>
              <span>
                {x.owner} · {x.target_version} · {date(x.due_on)}
              </span>
              <span>
                {t("programs.verifier")} · {x.verifier}
              </span>
            </div>
          ))}
        </section>
      )}
      <section className="flex flex-col gap-2" aria-label={t("test.exit.title")}>
        <SectionTitle>{t("test.exit.title")}</SectionTitle>
        <ExitLines exit={r.exit} />
      </section>
      <section className="flex flex-col gap-2" aria-label={t("test.firma.cases")}>
        <SectionTitle>{t("test.firma.cases")}</SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">{t("test.firma.casesHint")}</p>
        {r.cases.length === 0 && <p className="m-0 text-muted">{t("test.firma.noCases")}</p>}
        <ul className="m-0 flex list-none flex-col p-0">
          {r.cases.map((c, i) => (
            <li
              key={c.key + ":" + i}
              className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-hair py-1.5"
            >
              <span className="font-mono text-[12px] text-muted">{c.key}</span>
              <span className="min-w-0 flex-1 break-words">
                {c.title}
                {c.case_state && <small className="text-muted"> · {c.case_state}</small>}
                {c.revision ? (
                  <small className="text-muted"> · {t("testing.qa.tested", { n: c.revision })}</small>
                ) : null}
                {c.revision && c.library_revision && c.revision !== c.library_revision ? (
                  <strong className="block text-flag">{t("testing.qa.changed", { n: c.library_revision })}</strong>
                ) : null}
              </span>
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
      {r.matrix.total > 0 && (
        <details className="flex flex-col gap-2" data-testid="firma-tracciabilita">
          <summary className="cursor-pointer text-[13px] text-accent underline">{t("test.firma.matrixOpen")}</summary>
          <div className="mt-2 flex flex-col gap-2">
            <p className="m-0 text-[12.5px] text-muted">{t("test.firma.matrixHint")}</p>
            <p className="m-0 text-[12.5px] tabular">
              {t("test.firma.matrixCount", {
                shown: r.matrix.shown,
                total: r.matrix.total,
                uncovered: r.matrix.uncovered,
              })}
            </p>
            <TraceTable rows={r.matrix.rows} kinds={r.matrix.kinds} links={false} />
          </div>
        </details>
      )}
    </div>
  );
}

/** in cima, in parole semplici, quello che non va: prove fallite, non fatte, difetti gravi aperti. */
function Riepilogo({ r, decided }: { r: AcceptanceReview; decided: boolean }) {
  const t = useT();
  const failed = r.cases.filter((c) => c.status === "failed" || c.status === "blocked").length;
  const notRun = r.cases.filter((c) => c.status === "no_run" || c.status === "not_completed").length;
  const grave = r.defects.filter((x) => x.severity === "critical" || x.severity === "high").length;
  const items = [
    failed > 0 && t("test.firma.sum.failed", { count: failed }),
    notRun > 0 && t("test.firma.sum.notRun", { count: notRun }),
    grave > 0 && t("test.firma.sum.grave", { count: grave }),
    r.defects.length - grave > 0 && t("test.firma.sum.other", { count: r.defects.length - grave }),
  ].filter(Boolean) as string[];
  const ok = items.length === 0;
  return (
    <div
      className={`flex flex-col gap-1 border-l-[3px] pl-3 ${ok ? "border-ok" : "border-flag"}`}
      data-testid="firma-riepilogo"
    >
      <span className="font-semibold">
        {ok ? t("test.firma.sum.allGood", { count: r.cases.length }) : t("test.firma.sum.title")}
      </span>
      {!ok && (
        <ul className="m-0 list-disc pl-5">
          {items.map((x) => (
            <li key={x}>{x}</li>
          ))}
        </ul>
      )}
      {!r.exit.met && <span className="text-[13px]">{t("test.firma.sum.exitNotMet")}</span>}
      {!decided && r.snapshot_at && (
        <span className="text-[12.5px] text-muted" data-testid="firma-fotografia">
          {t("test.firma.snapshot", { date: date(r.snapshot_at) })}
        </span>
      )}
      {!decided && r.changed && (
        <span className="text-[13px] font-semibold text-flag" data-testid="firma-dati-cambiati">
          {t("test.firma.changed")}
        </span>
      )}
    </div>
  );
}

function PageBody({ p, decided }: { p: PageToSign; decided: boolean }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3">
      <p className="m-0 max-w-3xl text-[15px]">
        {t(decided ? "test.firma.documentIntroDecided" : "test.firma.documentIntro", {
          version: p.version,
          title: p.title,
        })}
      </p>
      <p className="m-0 text-[12.5px] text-muted">
        {t("test.firma.docMeta", { version: p.version, author: p.author })} {date(p.created_at)}
        {p.note ? ` · ${p.note}` : ""}
      </p>
      <article className="border border-rule p-4" data-testid="documento-da-firmare">
        <PageMarkdown text={p.body} compact />
      </article>
    </div>
  );
}
