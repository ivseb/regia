// Scheda «Valutazioni»: quali si aprono, per quali elementi, quando ed entro quanti giorni. Una riga per
// valutazione; «Modifica» apre sotto la riga tutto ciò che si può cambiare.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { listed, type Panel } from "./context";
import { mainPath } from "./model";
import { TextButton } from "./parts";
import { ReviewForm } from "./ReviewForm";
import { openedTypes, openingsBefore, openingsOf, perItem, SCOPES, setOpening, type ReviewState } from "./reviews";
import { forWhich, lateWords, whenOpens } from "./reviewWords";
import { writing } from "./reviewWriting";

export function ReviewsTab({ p }: { p: Panel }) {
  const t = useT();
  const shown = [...new Set([...openedTypes(p.base.def), ...openedTypes(p.s.def)])];
  return (
    <div className="flex flex-col gap-7">
      <p className="m-0 max-w-[80ch] text-muted">{t("elementPanel.reviews.intro")}</p>
      {(SCOPES[p.typeKey] ?? []).map((scope) => {
        const rows = shown.flatMap((k) => p.s.reviews.filter((x) => x.key === k && x.scope === scope));
        const more = p.s.reviews.filter((x) => x.scope === scope && !shown.includes(x.key));
        if (!rows.length && !(p.canPath && more.length)) return null;
        return (
          <section key={scope} aria-labelledby={`reviews-${scope}`}>
            <h2 id={`reviews-${scope}`} className="m-0 mb-1 text-[20px] font-bold">
              {t(`elementPanel.reviews.group.${scope}`)}
            </h2>
            {rows.length > 0 && (
              <div
                aria-hidden="true"
                className={`hidden border-t border-hair py-1 text-[13px] text-muted md:grid ${COLUMNS}`}
              >
                <span>{t("elementPanel.reviews.col.name")}</span>
                <span>{t("elementPanel.reviews.col.which")}</span>
                <span>{t("elementPanel.reviews.col.when")}</span>
                <span>{t("elementPanel.reviews.col.days")}</span>
                <span />
              </div>
            )}
            <ul className="m-0 flex list-none flex-col border-b border-hair p-0">
              {rows.map((x) => (
                <ReviewRow key={x.key} p={p} x={x} />
              ))}
            </ul>
            {p.canPath && more.length > 0 && <AddReview p={p} scope={scope} more={more} />}
          </section>
        );
      })}
    </div>
  );
}

const COLUMNS = "gap-x-5 md:grid-cols-[minmax(0,1.5fr)_minmax(0,1.5fr)_minmax(0,1.1fr)_minmax(0,1fr)_84px]";

function ReviewRow({ p, x }: { p: Panel; x: ReviewState }) {
  const t = useT();
  const each = perItem(x.scope);
  const now = openingsOf(p.s.def, x.key, each);
  const before = openingsBefore(p.s, p.base, x.key, each);
  const old = p.base.reviews.find((y) => y.key === x.key) ?? x;
  const open = p.review === x.key;
  // Di com'era si dice solo ciò che adesso non c'è più.
  const was = (a: string[], b: string[]) => listed(b.filter((y) => !a.includes(y)));
  const which = now.map((o) => forWhich(p, x, o));
  const when = now.map((o) => whenOpens(t, p, o.moment));
  const days = (y: ReviewState) => [
    y.compile_days
      ? t("elementPanel.reviews.toCompile", { count: y.compile_days })
      : t("elementPanel.reviews.toCompileFree"),
    t("elementPanel.reviews.toAnswer", { count: y.sla_days }),
  ];
  const cell = (label: string, lines: string[], changed: string) => (
    <div className="min-w-0 text-[14px] [overflow-wrap:anywhere]">
      <span className="text-[13px] text-muted md:sr-only">{label}: </span>
      {lines.map((l, i) => (
        <span key={i} className="md:block">
          {i > 0 && <span className="md:hidden">, </span>}
          {l}
        </span>
      ))}
      {changed && (
        <span className="block text-[13px] text-flag">{t("elementPanel.reviews.was", { value: changed })}</span>
      )}
    </div>
  );
  return (
    <li className={`border-t border-hair ${open ? "bg-side" : ""}`} data-testid="valutazione">
      <div className={`grid grid-cols-1 items-start gap-y-0.5 py-2 ${COLUMNS} ${open ? "px-3" : ""}`}>
        <div className="min-w-0 [overflow-wrap:anywhere]">
          <h3 className={`m-0 text-[15px] ${now.length ? "font-semibold" : "font-normal text-muted line-through"}`}>
            {x.name}
          </h3>
          <span className="block text-[13px] text-muted">{x.unit || t("elementPanel.reviews.noUnit")}</span>
          <QuestionnaireLink p={p} x={x} />
        </div>
        {cell(
          t("elementPanel.reviews.col.which"),
          which.length ? which : [t("elementPanel.reviews.none")],
          before.length
            ? was(
                which,
                before.map((o) => forWhich(p, x, o)),
              )
            : "",
        )}
        {cell(
          t("elementPanel.reviews.col.when"),
          when,
          before.length && now.length
            ? was(
                when,
                before.map((o) => whenOpens(t, p, o.moment)),
              )
            : "",
        )}
        {cell(t("elementPanel.reviews.col.days"), now.length ? days(x) : [], now.length ? was(days(x), days(old)) : "")}
        <span className="md:-mt-2.5">
          <TextButton
            open={open}
            label={t(
              open
                ? "elementPanel.reviews.closeOf"
                : p.canPath
                  ? "elementPanel.reviews.changeOf"
                  : "elementPanel.reviews.readOf",
              { name: x.name },
            )}
            onClick={() => p.pickReview(open ? "" : x.key)}
          >
            {t(open ? "elementPanel.done" : p.canPath ? "elementPanel.change" : "elementPanel.reviews.read")}
          </TextButton>
        </span>
      </div>
      {!open && now.length > 0 && lateWords(p, x) !== lateWords(p, old) && (
        <p className="m-0 pb-2 text-[13px] text-flag">{lateWords(p, x)}</p>
      )}
      {open && <ReviewForm p={p} x={x} openings={now} />}
    </li>
  );
}

/** Quali domande fa la valutazione. Senza una versione pubblicata la regola non la apre: va detto qui, o nessuno lo nota. */
function QuestionnaireLink({ p, x }: { p: Panel; x: ReviewState }) {
  const t = useT();
  const q = p.questionnaires[x.key];
  if (!q) return null;
  return (
    <span className="block text-[13px] text-muted">
      {!q.name && <span className="block text-flag">{t("elementPanel.reviews.questionsMissing")}</span>}
      {q.name && `${t("elementPanel.reviews.questions")}: `}
      <Link to="/settings/assessments" search={{ tab: "models", model: q.key }} className="text-accent underline">
        {q.name || t("elementPanel.reviews.questionsOpen")}
      </Link>
    </span>
  );
}

/** Le valutazioni che l'organizzazione ha già e che questo percorso non apre ancora. */
function AddReview({ p, scope, more }: { p: Panel; scope: ReviewState["scope"]; more: ReviewState[] }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const each = perItem(scope);
  const add = (key: string) => {
    if (!key) return;
    // Un'applicazione non c'è ancora quando l'elemento nasce: la valutazione si apre entrando nella fase dopo.
    const second = mainPath(p.s.def)[1]?.name;
    const moment = each && second ? `enter:${second}` : "create";
    p.edit((s) => setOpening(s.def, key, each, undefined, { moment, when: "" }, writing(t, p)));
    setOpen(false);
    p.pickReview(key);
  };
  return (
    <div className="flex flex-wrap items-center gap-x-5">
      <TextButton open={open} onClick={() => setOpen(!open)}>
        + {t("elementPanel.reviews.add")}
      </TextButton>
      {open && (
        <Select
          className="field max-w-[360px]"
          aria-label={t("elementPanel.reviews.addWhich")}
          value=""
          onChange={(e) => add(e.target.value)}
        >
          <option value="">{t("elementPanel.reviews.addWhich")}</option>
          {more.map((x) => (
            <option key={x.key} value={x.key}>
              {x.name}
            </option>
          ))}
        </Select>
      )}
    </div>
  );
}
