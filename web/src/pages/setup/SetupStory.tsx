// «Ecco come lavorerete»: la scelta di partenza raccontata per ciò che succede a una richiesta, a un progetto, a un
// rilascio, invece che per oggetti della configurazione.
import { useMemo, type ReactNode } from "react";
import type { Conditioned, SetupPreview, StoryChapter } from "../../api/setupApi";
import type { Approver } from "../../api/whoApprovesApi";
import { phrase } from "../../configHub/groups";
import { lookup } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { envLabel } from "../devsecops/gateConfigModel";
import { factValueNames, humanFact } from "../processEditor/model";
import { approverKey, type Fmt } from "../whoApproves/model";
import { approvalCases } from "./storyModel";

const say = (k: string, p?: Record<string, string | number>) => lookup(k, p) ?? k;
/** Oltre questo numero le informazioni si contano, e l'elenco sta nei dettagli. */
const FEW = 6;

export function SetupStory({ data }: { data: SetupPreview }) {
  const t = useT();
  const story = data.story;
  if (!story) return null;
  const catalogs = data.items.filter((i) => i.kind === "catalog");
  const highlighted = story.chapters.some((c) => c.path.some((p) => p.approval));
  return (
    <div className="flex flex-col" data-testid="avvio-racconto">
      {highlighted && (
        <p className="m-0 pb-4 text-[13px] text-muted">
          <PhaseName name={t("settings.story.legend")} approval /> {t("settings.story.legendText")}
        </p>
      )}
      {story.chapters.map((c) => (
        <Chapter key={c.key} c={c} />
      ))}
      {catalogs.length > 0 && (
        <Section id="rules" title={t("settings.story.rules.title")} text={t("settings.story.rules.text")}>
          <ul className="m-0 flex list-disc flex-col gap-1 pl-5">
            {catalogs.map((c) => (
              <li key={c.key}>
                {c.detail ? t("settings.story.rules.item", { name: c.name, count: c.detail }) : c.name}
              </li>
            ))}
          </ul>
        </Section>
      )}
      <Todo data={data} />
    </div>
  );
}

function Section({ id, title, text, children }: { id: string; title: string; text: string; children?: ReactNode }) {
  return (
    <section
      className="flex flex-col gap-3 border-t border-hair py-5"
      aria-labelledby={`racconto-${id}`}
      data-testid={`racconto-${id}`}
    >
      <div>
        <h3 id={`racconto-${id}`} className="m-0 text-[17px] font-bold">
          {title}
        </h3>
        <p className="m-0 max-w-3xl text-muted">{text}</p>
      </div>
      {children}
    </section>
  );
}

function Todo({ data }: { data: SetupPreview }) {
  const t = useT();
  const { bodies, offices, chapters } = data.story!;
  const list = (names: string[]) => names.join(", ");
  const alone = chapters.every((c) => c.key === "work");
  const proposed = bodies.length + offices.length > 0;
  return (
    <Section
      id="todo"
      title={t("settings.story.todo.title")}
      text={t(proposed ? "settings.story.todo.text" : "settings.story.todo.simple")}
    >
      <ul className="m-0 flex list-disc flex-col gap-1 pl-5">
        {bodies.length > 0 && <li>{t("settings.story.todo.bodies", { count: bodies.length, names: list(bodies) })}</li>}
        {offices.length > 0 && (
          <li>{t("settings.story.todo.offices", { count: offices.length, names: list(offices) })}</li>
        )}
        {!proposed && !alone && <li>{t("settings.story.todo.noBodies")}</li>}
        <li>{t(alone ? "settings.story.todo.alone" : "settings.story.todo.people")}</li>
      </ul>
    </Section>
  );
}

function PhaseName({ name, approval }: { name: string; approval?: boolean }) {
  return (
    <span
      className={`inline-block rounded border px-2 py-0.5 text-[13px] ${
        approval ? "border-accent bg-sel font-semibold text-accent" : "border-rule text-fg"
      }`}
    >
      {name}
    </span>
  );
}

function Path({ path, label }: { path: { name: string; approval?: boolean }[]; label: string }) {
  const t = useT();
  return (
    <ol className="m-0 flex list-none flex-wrap items-center gap-x-1.5 gap-y-2 p-0" aria-label={label}>
      {path.map((p, i) => (
        <li key={p.name} className="flex items-center gap-1.5">
          <PhaseName {...p} />
          {p.approval && <span className="sr-only">({t("settings.story.needsApproval")})</span>}
          {i < path.length - 1 && (
            <span aria-hidden className="text-muted">
              →
            </span>
          )}
        </li>
      ))}
    </ol>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid gap-x-4 gap-y-0.5 md:grid-cols-[150px_minmax(0,1fr)]">
      <dt className="text-muted">{label}</dt>
      <dd className="m-0 flex flex-col gap-0.5">{children}</dd>
    </div>
  );
}

function Chapter({ c }: { c: StoryChapter }) {
  const t = useT();
  const words = useMemo(() => {
    const names = Object.fromEntries(c.facts.map((f) => [f.key, f.name || humanFact(f.key)]));
    const values = factValueNames(c.facts);
    return (src: string) => phrase(src, names, values);
  }, [c.facts]);
  const always = c.opinions.some((o) => o.reviews.some((r) => !r.when));
  const offices = c.opinions.map((o) => o.unit).join(", ");
  return (
    <Section id={c.key} title={t(`settings.story.${c.key}.title`)} text={t(`settings.story.${c.key}.text`)}>
      <Path path={c.path} label={t("settings.story.path")} />
      <dl className="m-0 flex flex-col gap-2 empty:hidden">
        <Approval c={c} words={words} />
        {offices && (
          <Row label={t("settings.story.opinions")}>
            {always ? offices : t("settings.story.opinionsWhenNeeded", { offices })}
          </Row>
        )}
        <Written c={c} />
      </dl>
      <More c={c} words={words} />
    </Section>
  );
}

function Approval({ c, words }: { c: StoryChapter; words: (src: string) => string }) {
  const t = useT();
  const p = c.approval;
  if (!p) return null;
  const fmt: Fmt = {
    say,
    money: (cents) => moneyExact(cents),
    kind: p.thresholds,
    context: p.rules.rules,
    ifText: (src) => t("whoApproves.approva.condizione.se", { condition: words(src) }),
  };
  const nameOf = (a: Approver) => p.names[approverKey(a)] ?? t("whoApproves.approva.notFound");
  return (
    <Row label={t(c.key === "risk" ? "settings.story.whoAccepts" : "settings.story.who")}>
      {approvalCases(p.rules.rules, fmt, nameOf).map((x) => {
        const who = x.steps.length ? x.steps.join(t("settings.story.then")) : t("settings.story.nobody");
        return <span key={x.when}>{x.when ? t("settings.story.caseWho", { when: x.when, who }) : who}</span>;
      })}
    </Row>
  );
}

function Written({ c }: { c: StoryChapter }) {
  const t = useT();
  if (c.fields.length === 0 && c.documents.length === 0) return null;
  const fields = c.fields.length > FEW ? t("settings.story.fields", { count: c.fields.length }) : c.fields.join(", ");
  const documents = c.documents.length ? t("settings.story.documents", { count: c.documents.length }) : "";
  return (
    <Row label={t("settings.story.write")}>
      {c.fields.length > FEW && documents
        ? t("settings.story.writeBoth", { fields, documents })
        : [fields, documents].filter(Boolean).join(", ")}
    </Row>
  );
}

function More({ c, words }: { c: StoryChapter; words: (src: string) => string }) {
  const t = useT();
  const conditioned = (x: Conditioned) =>
    x.when ? `${x.name}, ${t("settings.story.when", { condition: words(x.when) })}` : x.name;
  const lists: [string, string[]][] = [
    [t("settings.story.fieldList"), c.fields.length > FEW ? c.fields : []],
    [t("settings.story.documentList"), c.documents.map(conditioned)],
    [t("settings.story.opinionList"), c.opinions.map((o) => `${o.unit}: ${o.reviews.map(conditioned).join("; ")}`)],
    [
      t("settings.story.gates"),
      c.gates.map((g) => t(`settings.story.gate.${g.mode}`, { environment: envLabel(g.environment), count: g.rules })),
    ],
  ];
  return (
    <details>
      <summary className="touch-44 cursor-pointer text-[13px] text-accent">{t(`settings.story.more.${c.key}`)}</summary>
      <div className="mt-2 flex flex-col gap-3 border-l border-rule pl-4 text-[13.5px]">
        {c.stages.length > 0 && (
          <p className="m-0">
            {t("settings.story.stages")}: {c.stages.join(" → ")}
          </p>
        )}
        {c.side.length > 0 && (
          <p className="m-0">
            {t("settings.story.side")}: {c.side.join(", ")}
          </p>
        )}
        {c.variants.map((v) => (
          <p key={v.name} className="m-0">
            {t("settings.story.variant", {
              name: v.name,
              when: t("settings.story.when", { condition: words(v.when) }),
            })}
            : {v.path.join(" → ")}
          </p>
        ))}
        {lists.map(
          ([title, rows]) =>
            rows.length > 0 && (
              <div key={title}>
                <p className="m-0 font-semibold">{title}</p>
                <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5">
                  {rows.map((r) => (
                    <li key={r}>{r}</li>
                  ))}
                </ul>
              </div>
            ),
        )}
      </div>
    </details>
  );
}
