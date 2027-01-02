// Passaggi di fase della scheda (pulsanti in testata e anteprima nell'elenco delle richieste). I passaggi
// importanti (avvio dell'esecuzione, chiusura senza ritorno, annullamento, respingimento: «confirm» del
// motore, engine/go_back.go) e quelli con controlli che non bloccano ma avvisano (gate «warn», per
// esempio il budget non approvato all'avvio) chiedono conferma con una frase su cosa succede. Un passaggio
// «torna da dove veniva» («Riprendi» da Sospesa) dice dove torna. Se serve la motivazione, si scrive nella
// stessa conferma.
import { useEffect, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { api, type ElementDetail, type GateItem, type GateResult } from "../../api";
import { needsConfirm, primaryFirst, stepWarnings } from "../../lib/transitions";
import { StepEffects } from "../../components/StepEffects";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useStateName } from "../../lib/stateLabels";
import type { Transition } from "../../api/goBackApi";
import { RemedyButton, type Remedy } from "../../components/Remedy";
import { namesPhase, sentence, waitsOnlyProject } from "../../lib/block";
import { useWhoReviews, findReview } from "../work/DeveloperWork";
import { EstimateFirst } from "../demand/EstimateCheck";
import { byRole } from "./override-lines";

// aria-describedby è un elenco di id separati da spazi: «In esecuzione» non può finire nell'id così com'è.
const gateId = (to: string) => `gate-${to.replace(/\s+/g, "-")}`;

type Gate = GateResult & { warning?: boolean; remedy?: Remedy | null };

// Nel rischio ogni passaggio di fase (valutazione, avvio e fine del trattamento, chiusura) chiede prima
// conferma, con una nota facoltativa che resta nella cronologia.

/** Una riga che dice cosa fa un passaggio «all'indietro» (non porta avanti nel percorso); nessuna per quelli in avanti. */
// Tipi il cui nome è maschile: «Lo chiude senza portarlo a termine». Il resto («richiesta») è femminile.
const MASCHILI = [
  "project",
  "program",
  "work_package",
  "impact",
  "change",
  "incident",
  "risk",
  "control",
  "requirement",
  "milestone",
  "epic",
  "bug",
  "task",
  "deliverable",
  "test_case",
  "security_test",
  "resilience_test",
];

export function backLine(
  t: Transition,
  detail: ElementDetail,
  nm: (n: string) => string,
  tr: ReturnType<typeof useT>,
): string | null {
  if (t.forward !== false) return null;
  const m = MASCHILI.includes(detail.element.type) ? "M" : "";
  const target = detail.phases?.find((p) => p.name === t.to);
  const phase = nm(t.to);
  if (t.back) return tr("transitions.back.resume", { phase });
  if (t.confirm === "reject") return tr(`transitions.back.reject${m}` as never);
  if (target?.category === "cancelled") {
    // «Ritira»: la chiude su richiesta di chi l'ha chiesta (non una chiusura senza esito qualunque).
    return /^(ritira|withdraw)$/i.test(t.label.trim())
      ? tr(`transitions.back.withdraw${m}` as never)
      : tr(`transitions.back.close${m}` as never);
  }
  if (target?.category === "done") return null;
  const cur = detail.element.state_category;
  if (cur === "done" || cur === "cancelled") return null;
  if (target?.off_path) return tr("transitions.back.pause", { phase });
  // Il lavoro di un team torna indietro e si riprende: nessuno l'aveva «mandato».
  if (["story", "task", "bug", "epic"].includes(detail.element.type))
    return tr("transitions.back.phaseWork", { phase });
  return tr(`transitions.back.phase${m}` as never, { phase });
}

/**
 * I passaggi che escono o tornano indietro stanno nel menu «Altro». Restano pulsanti «Riprendi» (è il modo di uscire
 * da una sospensione) e quelli fermi per un controllo: sotto il pulsante c'è il rimedio.
 */
export const goesToOther = (x: Transition, gateFirst = false) =>
  (x.forward === false && !x.back && (x.blocked.length === 0 || !!x.can_override)) ||
  (gateFirst && x.forward !== false && !x.override && !x.back && !x.blocked.length && !stepWarnings(x).length);

/** quietForward: il passaggio in avanti non è il pulsante in evidenza (nel progetto «Avvia l'esecuzione» è secondario: prima viene la fase del piano). */
/**
 * quietInMenu: i passaggi in uscita o all'indietro («Sospendi», «Annulla il progetto») non sono pulsanti in testata:
 * stanno nel menu «Altro», che li chiama con menuPick, e qui si apre la stessa conferma dei pulsanti.
 */
export function Transitions({
  detail,
  onDone,
  quietForward = false,
  quietInMenu = false,
  gateFirst = false,
  exits = false,
  menuPick = null,
}: {
  detail: ElementDetail;
  onDone: () => void;
  quietForward?: boolean;
  quietInMenu?: boolean;
  gateFirst?: boolean;
  /** I passaggi sono il modo di uscire da una fase fuori percorso: pulsanti pieni, senza la riga dei passaggi all'indietro. */ exits?: boolean;
  menuPick?: { to: string; n: number } | null;
}) {
  const tr = useT();
  const stateName = useStateName();
  const nm = (name: string) => stateName(name, detail.phases?.find((p) => p.name === name)?.labels);
  const key = detail.element.key || detail.element.id;
  // Passaggi riservati a un ruolo che chi guarda non ha (engine/reserved.go): chi amministra li forza,
  // con la motivazione; gli altri leggono a chi spettano.
  const reserved = (detail.reserved_transitions ?? []) as Transition[];
  const others = reserved.filter((t) => !t.override);
  const list = [...(detail.transitions as Transition[]), ...reserved.filter((t) => t.override)];
  // Il passaggio in attesa: con la conferma o solo con la motivazione da scrivere. force: chi amministra
  // scavalca d'ufficio i controlli non superati (engine/by_admin.go), sempre con la motivazione.
  const [pending, setPending] = useState<(Transition & { force?: boolean }) | null>(null);
  const [comment, setComment] = useState("");
  // Conferma con nota facoltativa (rischio): la nota non è obbligatoria.
  const [note, setNote] = useState(false);
  // Dopo un passaggio all'indietro resta scritto che è fatto e dove è andato: la pagina poi dice
  // «Nessuna azione per te» e senza questa riga non si capisce se ha funzionato.
  const [done, setDone] = useState<string | null>(null);
  const request = detail.element.type === "business_request";
  // Lavoro finito: nella story, nel task e nel bug un solo pulsante principale «Ho finito: manda in
  // revisione»; «Chiudi» passa tra le azioni secondarie. Si dice chi rivede, prima e dopo l'invio.
  const rev = quietForward ? undefined : findReview(detail, list);
  const reviewer = useWhoReviews(detail, !!rev);
  const run = useMutation({
    mutationFn: (t: Transition & { force?: boolean }) => api.transition(detail.element.id, t.to, comment, t.force),
    onSuccess: (_r, t) => {
      setDone(
        rev && t.to === rev.review.to
          ? tr(reviewer ? "work.vista.inviata" : "work.vista.sentNone", {
              phase: nm(t.to),
              who: reviewer ?? "",
            })
          : t.forward === false && !t.force && !t.override
            ? tr("transitions.back.done", { label: t.label, phase: nm(t.to) }) +
              (request && comment.trim() ? " " + tr("transitions.back.doneRequester") : "")
            : null,
      );
      setPending(null);
      setNote(false);
      setComment("");
      onDone();
    },
  });
  const start = (t: Transition) => {
    setNote(false);
    setDone(null);
    if (t.blocked.length > 0 && t.can_override) return setPending({ ...t, force: true, comment_required: true });
    if (needsConfirm(t) || t.comment_required) return setPending(t);
    if (detail.element.type === "risk") return (setNote(true), setPending(t));
    run.mutate(t);
  };
  useEffect(() => {
    if (!menuPick) return;
    const tv = (detail.transitions as Transition[]).find((x) => x.to === menuPick.to);
    if (tv) start(tv);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [menuPick?.n]);
  // «Riprendi» (back) resta un pulsante: è il modo di uscire da «Sospeso».
  const inMenu = (x: Transition) => quietInMenu && goesToOther(x, gateFirst) && !x.override;
  const doneNote = done && (
    <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[13px]" data-testid="passaggio-fatto">
      {done}
    </p>
  );
  if (list.length === 0 && others.length === 0) return doneNote || null;
  const ready = pending && (!pending.comment_required || comment.trim().length > 0);
  const shown = list.filter((x) => !inMenu(x));
  // La riga sotto ogni pulsante; quella uguale per due o più pulsanti (di solito «Lo forzi da amministratore: spetta a…»)
  // si scrive una volta sola sotto la fila, non ripetuta sotto ciascuno.
  // Quelle dei passaggi che spettano a ruoli diversi stanno in una riga sola.
  const isForced = (t: Transition) => t.blocked.length > 0 && !!t.can_override;
  const owners = byRole(shown.filter((t) => t.override && !isForced(t)));
  const ownersLine = owners
    .map((g) => tr("transitions.override.each", { labels: g.labels.map((l) => `«${l}»`).join(", "), roles: g.roles }))
    .join("; ");
  const lineOf = (t: Transition): { text: string; flag: boolean; testId: string } | null => {
    const blocked = t.blocked.length > 0 && !t.can_override;
    const forced = isForced(t);
    const isReview = !!rev && t === rev.review && !blocked && !forced;
    const text = isReview
      ? reviewer
        ? tr("work.vista.whoReviews", { who: reviewer })
        : tr("work.vista.whoReviewsWhoCan")
      : forced
        ? tr("byAdmin.passaggio.line")
        : t.override
          ? owners.length > 1
            ? tr("transitions.override.many", { who: ownersLine })
            : tr("transitions.override.line", { roles: t.roles ?? "" })
          : exits
            ? null
            : backLine(t, detail, nm, tr);
    return text
      ? {
          text,
          flag: !!t.override || forced,
          testId: forced ? "passaggio-scavalca" : t.override ? "passaggio-forzato" : "passaggio-spiega",
        }
      : null;
  };
  const lineCount = new Map<string, number>();
  for (const x of shown) {
    const l = lineOf(x);
    if (l) lineCount.set(l.text, (lineCount.get(l.text) ?? 0) + 1);
  }
  const shared = [...lineCount].filter(([, n]) => n > 1).map(([text]) => text);
  // Nelle richieste che avanzano col progetto, separiamo l'intervento d'ufficio dal lavoro ordinario.
  // Restano visibili il motivo del blocco e il collegamento al progetto che lo risolve.
  const overrideOnly =
    request &&
    detail.project_led &&
    shown.length > 0 &&
    shown.every((x) => x.can_override && x.blocked.length > 0 && !waitsOnlyProject(x));
  const buttons = shown.length > 0 && (
    <div className="flex flex-wrap items-start gap-2">
      {/* Un passaggio che aspetta solo il progetto della richiesta non ha pulsante: lo fa il progetto; sotto resta il motivo. */}
      {(primaryFirst(shown) as Transition[])
        .filter((t) => t !== rev?.close && !waitsOnlyProject(t))
        .map((t, i) => {
          const blocked = t.blocked.length > 0 && !t.can_override;
          const forced = t.blocked.length > 0 && !!t.can_override;
          // Il principale è il passaggio in avanti nel percorso (non «Rimanda» o «Respingi»); se è bloccato
          // non si promuove un'alternativa.
          const primary = i === 0 && !blocked && !forced && t.forward !== false && !t.override && !quietForward;
          // I passaggi indietro o di uscita («Rimanda», «Respingi», «Sospendi») restano raggiungibili ma discreti.
          const quiet = (t.forward === false && !exits) || forced || !!t.override;
          const isReview = !!rev && t === rev.review && !blocked && !forced;
          const own = lineOf(t);
          const line = own && !shared.includes(own.text) ? own.text : null;
          return (
            <span key={t.to} className={line ? "flex max-w-[17rem] flex-col gap-1" : "contents"}>
              <button
                className={`btn touch-44 ${primary ? "btn-primary" : quiet ? "btn-quiet" : ""}`}
                disabled={run.isPending || blocked}
                aria-describedby={blocked ? gateId(t.to) : undefined}
                title={blocked ? t.blocked.join("; ") : undefined}
                aria-haspopup={needsConfirm(t) ? "dialog" : undefined}
                onClick={() => start(t)}
              >
                {isReview
                  ? tr("work.vista.finished", { label: t.label.charAt(0).toLowerCase() + t.label.slice(1) })
                  : t.label}
                {t.back && <span className="font-normal text-muted"> · {nm(t.to)}</span>}
              </button>
              {line && (
                <span
                  className={`text-[12px] ${t.override || forced ? "font-semibold text-flag" : "text-muted"}`}
                  data-testid={own?.testId}
                >
                  {line}
                </span>
              )}
            </span>
          );
        })}
      {shared.map((text) => {
        const first = shown.map(lineOf).find((l) => l?.text === text)!;
        return (
          <span
            key={text}
            className={`basis-full text-[12px] ${first.flag ? "font-semibold text-flag" : "text-muted"}`}
            data-testid={first.testId}
          >
            {text}
          </span>
        );
      })}
      {rev && (
        <details className="relative">
          <summary
            className="btn btn-quiet touch-44 cursor-pointer list-none [&::-webkit-details-marker]:hidden"
            aria-label={tr("work.vista.otherLabel")}
          >
            {tr("work.vista.altro")}
          </summary>
          <div
            className="absolute left-0 z-30 mt-1 flex w-[220px] flex-col border border-rule bg-bg py-1 text-[13px]"
            role="menu"
          >
            <button
              type="button"
              role="menuitem"
              className="block px-3 py-2 text-left text-fg hover:bg-sel/60 disabled:opacity-60"
              disabled={run.isPending || (rev.close.blocked.length > 0 && !rev.close.can_override)}
              aria-describedby={
                rev.close.blocked.length > 0 && !rev.close.can_override ? gateId(rev.close.to) : undefined
              }
              onClick={(e) => {
                e.currentTarget.closest("details")?.removeAttribute("open");
                start(rev.close);
              }}
            >
              {rev.close.label}
            </button>
          </div>
        </details>
      )}
    </div>
  );
  return (
    <div className="flex flex-col gap-2">
      {doneNote}
      {overrideOnly ? (
        <details className="text-[13px]">
          <summary className="min-h-9 w-fit cursor-pointer py-2 font-semibold text-flag">{tr("ux.override")}</summary>
          {buttons}
        </details>
      ) : (
        buttons
      )}
      {shown.some((t) => t.blocked.length > 0) && (
        <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[12.5px]">
          {request && shown.some((t) => (t.gates as Gate[]).some((g) => !g.passed && g.remedy?.kind === "budget")) && (
            <EstimateFirst detail={detail} />
          )}
          {shown
            .filter((t) => t.blocked.length > 0)
            .map((t) => {
              // Ogni controllo non superato con il suo rimedio; senza i dettagli, il solo testo.
              const failed = (t.gates as Gate[]).filter((g) => !g.passed && g.message);
              // Un motivo che nomina già la fase d'arrivo si legge da solo: il nome del pulsante davanti lo
              // ripeterebbe («Prendi in carico: per passare a «Triage»…»).
              const self = failed.length > 0 && namesPhase(failed[0].message ?? "", t.to);
              return (
                <li key={t.to} id={gateId(t.to)} className="text-muted">
                  {!self && (
                    <>
                      <span className="font-semibold text-fg">{t.label}</span>:{" "}
                    </>
                  )}
                  {failed.length === 0
                    ? t.blocked.join("; ")
                    : failed.map((g, i) => (
                        <span key={g.key + i} className="inline">
                          {i > 0 && "; "}
                          {i === 0 && self ? (
                            <span className="text-fg">{sentence(g.message ?? "")}</span>
                          ) : (
                            g.message
                          )}{" "}
                          <RemedyButton remedy={g.remedy} gateKey={g.key} elementKey={key} />
                          <GateItems items={g.items} />
                        </span>
                      ))}
                </li>
              );
            })}
        </ul>
      )}
      {others.length > 0 && <ReservedSteps steps={others} all={list.length > 0} />}
      {pending && (
        <form
          role={needsConfirm(pending) ? "alertdialog" : undefined}
          aria-labelledby={needsConfirm(pending) ? "conferma-passaggio" : undefined}
          className={`flex max-w-2xl flex-col gap-2 ${needsConfirm(pending) ? "border-l-[3px] border-flag pl-3" : ""}`}
          data-testid={needsConfirm(pending) ? "conferma-passaggio" : "motivazione-passaggio"}
          onSubmit={(e) => {
            e.preventDefault();
            if (ready) run.mutate(pending);
          }}
        >
          {needsConfirm(pending) && (
            <>
              <p id="conferma-passaggio" className="m-0 font-semibold">
                {tr("budgetCheck.confirmTitle", { step: pending.label })}
              </p>
              <StepEffects
                step={{ ...pending, gates: pending.gates as Gate[] }}
                itemKey={key}
                phase={nm(pending.to)}
                remedy={(g) => <RemedyButton remedy={g.remedy} gateKey={g.key} elementKey={key} />}
              />
            </>
          )}
          {note && (
            <>
              <p className="m-0 font-semibold" data-testid="conferma-rischio">
                {tr(
                  pending.to === "Valutato"
                    ? "risks.norme.conferma.titolo.assessed"
                    : "risks.norme.conferma.titolo.treatment",
                )}
              </p>
              <label className="flex flex-col gap-1">
                <span className="label">{tr("risks.norme.conferma.nota")}</span>
                <textarea className="field min-h-20" value={comment} onChange={(e) => setComment(e.target.value)} />
              </label>
              <p className="m-0 text-[12.5px] text-muted">{tr("risks.norme.conferma.aiuto")}</p>
            </>
          )}
          {pending.force && (
            <p className="m-0 border-l-[3px] border-flag pl-3 text-[13px]" data-testid="ufficio-scavalca">
              {tr("byAdmin.passaggio.warning", { label: pending.label })}
            </p>
          )}
          {pending.comment_required && (
            <label className="flex flex-col gap-1">
              <span className="label">
                {pending.force
                  ? tr("byAdmin.passaggio.reason", { label: pending.label })
                  : pending.override
                    ? tr("transitions.override.reason", { label: pending.label })
                    : request && pending.forward === false
                      ? tr("transitions.back.reasonRequester", { label: pending.label })
                      : tr("work.elementsections.reasonFor", { label: pending.label })}
              </span>
              <textarea
                className="field min-h-20"
                required
                value={comment}
                onChange={(e) => setComment(e.target.value)}
              />
            </label>
          )}
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary touch-44" disabled={run.isPending || !ready}>
              {note
                ? tr("risks.norme.conferma.ok")
                : pending.force
                  ? tr("byAdmin.passaggio.go", { label: pending.label })
                  : pending.confirm
                    ? tr("transitions.go", { label: pending.label })
                    : needsConfirm(pending)
                      ? tr("budgetCheck.confirmGo")
                      : tr("work.elementsections.confirm")}
            </button>
            <button
              type="button"
              className="btn touch-44"
              onClick={() => (setPending(null), setNote(false), setComment(""))}
            >
              {note
                ? tr("risks.norme.conferma.annulla")
                : pending.confirm
                  ? tr("common.leaveAsIs")
                  : tr("work.elementsections.cancel")}
            </button>
          </div>
        </form>
      )}
      <ErrorNote error={run.error} />
    </div>
  );
}

/**
 * I passaggi che spettano ad altri. Chi non può farne nessuno legge solo quello in avanti e chi lo fa: gli altri stanno in
 * una riga da aprire. `all`: chi guarda ha già dei passaggi suoi, e li legge tutti.
 */
function ReservedSteps({ steps, all }: { steps: Transition[]; all: boolean }) {
  const t = useT();
  const forward = steps.find((x) => x.forward);
  const shown = all ? steps : forward ? [forward] : [];
  const rest = steps.filter((x) => !shown.includes(x));
  const rows = (list: Transition[]) => (
    <ul className="m-0 flex list-none flex-col gap-1 p-0">
      {list.map((x) => (
        <li key={x.to}>
          <span className="font-semibold text-fg">{x.label}</span>:{" "}
          {t("transitions.reserved.line", { roles: x.roles ?? "" })}
        </li>
      ))}
    </ul>
  );
  return (
    <div className="flex flex-col gap-1 text-[12.5px] text-muted" data-testid="passaggi-riservati">
      {shown.length > 0 && rows(shown)}
      {rest.length > 0 && (
        <details>
          <summary className="min-h-6 w-fit cursor-pointer">
            {t(forward ? "transitions.reserved.others" : "transitions.reserved.only", { count: rest.length })}
          </summary>
          {rows(rest)}
        </details>
      )}
    </div>
  );
}

/** Le voci che bloccano un cancello, con chi deve agire (engine/gate_approvers.go): «VAL-8 Security review: la
 * compila il team Sicurezza: Giulia Sala». */
export function GateItems({ items }: { items?: GateItem[] }) {
  if (!items?.length) return null;
  return (
    <ul className="m-0 mt-1 flex list-none flex-col gap-0.5 p-0 text-[12.5px]" data-testid="cancello-voci">
      {items.map((it, i) => (
        <li key={(it.key ?? "") + i} className="text-muted">
          {it.key && (
            <Link to={(it.link ?? `/e/${it.key}`) as never} className="font-mono text-[12px]">
              {it.key}
            </Link>
          )}{" "}
          <span className="text-fg">{it.title}</span>
          {it.who && <>: {it.who}</>}
        </li>
      ))}
    </ul>
  );
}
