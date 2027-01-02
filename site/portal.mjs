import { moduleLinks } from "./modules.mjs";
import { glossary, simulation, instructions, tasks, screens, revisionLinks } from "./guides.mjs";
import { catalogs, roles, scenarios, adminGroups, devGroups, topics } from "./catalog.mjs";
import { references } from "./references.mjs";

const list = (items, render) => items.map(render).join("");
const keys = Object.keys;
const words = (s) => s.split(" ");
const productGroups = [
  "discovery demand portfolio finance",
  "projects work testing devsecops",
  "architecture risk grc continuity",
  "knowledge change ai platform",
];
const colors = ["#3448ea", "#009570", "#b9440f", "#8050cc"];
const icons = ["demand", "work", "grc", "arch"];
const number = (i) => String(i + 1).padStart(2, "0");

export function navigation({ lang, sw, url, P, logo, esc, menu, repo }) {
  const { t, areas } = catalogs[lang];
  const base = (p) => url(P[lang].home + p + "/");
  const link = (href, label) => `<a href="${href}">${esc(label)}</a>`;
  const dropdown = (title, items) => `<details class="drop"><summary>${title}</summary><div>${items}</div></details>`;
  const docs = [
    [P[lang].docs, t.overview],
    ...[
      ["manual", t.guide],
      ["functional", t.functional],
      ["administration", t.admin],
      ["developers", t.technical],
      ["developers/api", t.api],
    ].map(([k, v]) => [P[lang].home + k + "/", v]),
  ];
  return `<header class="mast"><div class="wrap">
    <a class="brand" href="${url(P[lang].home)}">${logo}<span>Regia</span></a>
    <button class="toggle" aria-controls="primary" aria-expanded="false">${menu} ☰</button>
    <nav id="primary" aria-label="${menu}">
      ${dropdown(t.product, link(base("product"), t.all + " →") + list(keys(areas), (k) => link(base("product/" + k), areas[k].name)))}
      ${link(base("solutions"), t.solutions)}
      ${dropdown(
        t.docs,
        list(docs, ([k, v]) => link(url(k), v)),
      )}
      ${dropdown(t.resources, link(base("resources"), t.overview) + link(base("resources/integrations"), t.connect) + link(base("developers"), t.dev) + link(url(P[lang].install), t.install) + link(base("resources") + "#faq", t.faq) + link(repo, "GitHub ↗"))}
    </nav>
    <button class="find" aria-label="${t.search} · ⌘ K" aria-keyshortcuts="Control+k Meta+k" data-search><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="10.5" cy="10.5" r="7"/><path d="m16 16 6 6"/></svg><kbd>⌘ K</kbd></button>
    <div class="locale">${sw("it")} ${sw("en")}</div>
    <a class="action compact" href="${base("demo")}">${t.try} ↗</a>
    </div></header>
    <dialog class="lookup" data-index="${url("search-" + lang + ".json")}" data-empty="${t.empty}" data-fail="${t.error}" data-wait="${t.loading}">
      <form method="dialog"><input type="search" aria-label="${t.searchText}" placeholder="${t.searchText}" autofocus><button aria-label="${t.close}">×</button></form>
      <div aria-live="polite"></div></dialog>`;
}

export function portal(ctx) {
  const { L, P, emit, layout, url, docUrl, docs, HANDS, esc, renderDoc, icon, landing, REPO, archDiagram } = ctx;
  const lang = L.lang;
  const { t, areas: A, journeys: J } = catalogs[lang];
  const here = P[lang];
  const path = (k, l = lang) => P[l].home + (k ? k + "/" : "");
  const href = (k) => url(path(k));
  const lead = (label, title, desc) =>
    `<div class="intro"><span class="over">${label}</span><h1>${esc(title)}</h1><p>${esc(desc)}</p></div>`;
  const page = (k, title, description, html, cls = "") => {
    const p = path(k);
    emit(
      p + "index.html",
      layout({
        L,
        path: p,
        kind: k ? "portal" : "home",
        title,
        description,
        bodyClass: "portal " + cls,
        body: html,
        ogImage: "img/og.png",
        alt: { it: path(k, "it"), en: path(k, "en") },
      }),
    );
  };
  const button = (to, label, primary = false) =>
    `<a class="action${primary ? " primary" : ""}" href="${to}">${esc(label)} <span aria-hidden="true">→</span></a>`;
  const links = (...items) => `<div class="actions">${items.join("")}</div>`;
  const wrap = (html) => `<div class="wrap block">${html}</div>`;
  const card = (to, title, desc = "", eyebrow = "") =>
    `<a class="panel" href="${to}">${eyebrow ? `<small>${eyebrow}</small>` : ""}<strong>${esc(title)}</strong>${desc ? `<p>${esc(desc)}</p>` : ""}</a>`;
  const grid = (items, cb, cls = "") => `<div class="tiles ${cls}">${list(items, cb)}</div>`;
  const chapter = (n) => HANDS[lang].find((d) => d.num === n);
  const related = (s) =>
    `<div class="rows">${list(words(s), (key) => {
      const d = docs.get(key);
      if (!d) throw new Error(key);
      return `<a href="${docUrl(key)}" lang="it">${esc(d.title)} <span>↗</span></a>`;
    })}</div>`;
  const groups = (labels, sets) => list(sets, (s, i) => `<h2>${labels[i]}</h2>${related(s)}`);
  const shot = (id, alt, eager = false) => {
    const src = id.startsWith("@")
      ? url("documentazione/guide/img/" + chapter(+id.slice(1)).slug + "." + lang + ".jpg")
      : id.startsWith("#")
        ? url("documentazione/img/" + id.slice(1) + ".webp")
        : url("img/" + id + ".webp");
    return `<a class="shot" href="${src}" aria-label="${t.zoom} · ${esc(alt)}"><img src="${src}" alt="${esc(alt)}" ${eager ? 'fetchpriority="high"' : 'loading="lazy"'}></a>`;
  };
  const areaGrid = (items, kind = "product") =>
    grid(
      items,
      (k) => {
        const i = productGroups.findIndex((s) => words(s).includes(k));
        return card(
          href(kind + "/" + k),
          A[k].name,
          A[k].goal,
          `<span style="color:${colors[i]}">${icon(icons[i])}</span>`,
        );
      },
      "four",
    );
  const browse = (obj, kind) => grid(keys(obj), (k) => card(href("solutions/" + k), J[k][0], J[k][1], kind));

  const docsTiles = grid(
    [
      ["manual", t.guide, t.help],
      ["functional", t.functional, t.rules],
      ["administration", t.admin, t.adminLead],
      ["developers", t.technical, t.devLead],
    ],
    ([k, n, d]) => card(href(k), n, d),
    "four",
  );
  const faq = `<section id="faq"><h2>${t.faq}</h2>${list(t.questions, (q, i) => `<details class="row"><summary>${q}</summary><p>${t.answers[i]}</p></details>`)}</section>`;
  const local = `<section class="night"><div class="wrap split"><div><span class="over">AGPL-3.0</span><h2>${t.local}</h2><p>${t.localLead}</p>${links(button(url(here.install), t.install, true), button(REPO, "GitHub"))}</div><div class="diagram">${archDiagram(landing[lang].arch)}</div></div></section>`;
  const tryNow = links(button(href("demo"), t.extra.play, true), button(href("product"), t.explore));
  const hero = `<section class="launch">${ribbons()}<div class="wrap">
    <p class="badge"><i></i>${t.open}</p>
    <h1>${t.title}<br><span>${t.subtitle}</span></h1>
    <p class="pitch">${t.lead}</p>${tryNow}
    <div class="showcase" data-switch>
    <div class="rail">${list(t.show, (name, i) => `<button data-choose="${i}" aria-pressed="${!i}">${icon(["projects", "demand", "work", "devsecops", "grc"][i])}${name}</button>`)}</div>
    ${list(["roadmap", "requests", "board", "release", "risks"], (id, i) => `<div data-view="${i}" ${i ? "hidden" : ""}>${shot(id, t.show[i], !i)}</div>`)}
    </div>
    </div></section>`;
  const story = `<section class="feature wrap split" id="percorso"><div><span class="over">Voltaria · ${t.tour}</span><h2>${t.story}</h2><p>${t.storyLead}</p>${button(href("demo"), t.start, true)}</div><div class="picture">${shot("ranking", A.portfolio.name)}</div></section>`;
  const flow = `<div class="rail process">${list(["discovery", "demand", "portfolio", "projects", "work", "testing", "devsecops"], (k) => `<a href="${href("product/" + k)}">${A[k].name}</a>`)}</div>`;
  page(
    "",
    L.name,
    t.lead,
    hero +
      story +
      `<section class="tint" id="funzionalita"><div class="wrap block"><span class="over">${t.product}</span><h2>${t.choose}</h2><p>${t.chooseLead}</p>${areaGrid(keys(A))}</div></section>` +
      wrap(
        `<h2>${t.view}</h2>${browse({ cio: 1, engineering: 1, audit: 1 }, t.role)}${button(href("solutions"), t.solutions)}`,
      ) +
      local +
      wrap(faq),
    "front",
  );

  page(
    "product",
    t.product,
    t.chooseLead,
    wrap(lead(t.product, t.choose, t.chooseLead) + flow + areaGrid(keys(A)) + tryNow),
  );
  page(
    "solutions",
    t.solutions,
    t.view,
    wrap(
      lead(t.solutions, t.view, t.choose) +
        browse(roles, t.role) +
        `<h2>${t.scenario}</h2>` +
        browse(scenarios, t.scenario),
    ),
  );
  for (const [k, s] of Object.entries({ ...roles, ...scenarios })) {
    const [title, desc] = J[k];
    const pathSteps = list(
      words(s),
      (id, i) =>
        `<section class="walk"><span class="over">${number(i)} / ${A[id].name}</span><h2>${A[id].goal}</h2><p>${A[id].lead}</p><p>${A[id].example}</p>${links(button(href("product/" + id), t.product), button(href("manual/" + id), t.guide))}</section>`,
    );
    page(
      "solutions/" + k,
      title,
      desc,
      wrap(
        lead(t.solutions + " / " + title, desc, t.path) +
          `<div class="split align"><div>${pathSteps}</div><div class="fixed">${shot(topics[words(s)[0]][1], title, true)}${tryNow}</div></div>`,
      ),
    );
  }
  page(
    "resources",
    t.resources,
    t.localLead,
    wrap(
      lead(t.resources, t.resources, t.sections) +
        docsTiles +
        grid(
          [
            ["license", "license"],
            ["security", "corporate-identity"],
            ["migrate", "import"],
            ["architecture", "architecture"],
            ["news", "whats-new"],
            ["connect", null],
          ],
          ([label, key]) =>
            key
              ? card(docUrl(key), t[label], docs.get(key).title, lang === "en" ? "IT" : "Regia")
              : card(href("resources/integrations"), t.connect, t.connections.title, "Regia"),
        ) +
        faq,
    ) + local,
  );
  const integrations = [
    [
      ["identity", "corporate-identity"],
      ["accounts", "api-access"],
      ["import", "import"],
    ],
    [
      ["github", "devsecops-github"],
      ["gitlab", "devsecops-gitlab"],
      ["gitea", "devsecops-gitea"],
      ["renovate", "renovate-integration"],
      ["junit", "api-test"],
      ["gate", null],
    ],
    [
      ["snow", "devsecops-servicenow"],
      ["events", "api-webhook"],
      ["custom", null],
    ],
  ];
  const c = t.connections;
  page(
    "resources/integrations",
    t.connect,
    c.lead,
    wrap(
      lead(t.connect, c.title, c.lead) +
        list(
          integrations,
          (group, i) =>
            `<section><h2>${c.groups[i]}</h2>${grid(group, ([id, key]) => {
              const [title, desc] = c[id];
              if (key && !docs.has(key)) throw Error(key);
              return card(
                key
                  ? docUrl(key)
                  : id === "gate"
                    ? href("developers/api/devsecops") + "#devsecops_gateDecide"
                    : href("developers/api"),
                title,
                desc,
                key ? (lang === "en" ? "IT ↗" : "") : "OpenAPI",
              );
            })}</section>`,
        ),
    ),
  );
  const helpers = {
    ...ctx,
    t,
    A,
    lang,
    here,
    href,
    page,
    lead,
    grid,
    card,
    related,
    groups,
    button,
    links,
    wrap,
    chapter,
    shot,
    areaGrid,
    flow,
    tryNow,
    docsTiles,
  };
  demo(helpers);
  manuals(helpers);
  references(helpers);
  return docsTiles;
}

// Le linee richiamano i percorsi tra moduli e restano decorative anche con il movimento ridotto.
function ribbons() {
  const side = list(["#8292fe", "#7978ff", "#4258fa", "#658fff", "#4bc5c3"], (c, i) => {
    const y = 95 + i * 54;
    const d = `M-8 ${y} H${42 + i * 19} Q${64 + i * 19} ${y} ${80 + i * 19} ${y + 16} L${242 + i * 19} ${y + 178} Q${258 + i * 19} ${y + 194} ${280 + i * 19} ${y + 194} H460`;
    return `<path d="${d}" stroke="${c}"/><circle cx="${120 + i * 19}" cy="${y + 56}" r="5" stroke="${c}" fill="white"/>`;
  });
  return `<svg class="ribbons" viewBox="0 0 1440 600" preserveAspectRatio="none" aria-hidden="true"><g fill="none" stroke-width="2"><g>${side}</g><g transform="translate(1440,-36) scale(-1 1)">${side}</g></g></svg>`;
}

function demo(ctx) {
  const { t, A, lang, chapter, renderDoc, href, page, lead, wrap, button, links, esc, docUrl, url, REPO, here } = ctx;
  const story = chapter(12);
  const parts = story.md.split(/^## /m).filter((s) => /^\d+\. /.test(s));
  const ids = words("architecture demand portfolio finance demand projects work testing risk risk knowledge");
  const frames = list(parts, (part, i) => {
    const [title, ...body] = part.trim().split("\n");
    const md = body.join("\n").split(/^(?:Approfondimento|Further reading|Read more)/m)[0];
    const main = renderDoc({ ...story, md }).replace(/<p>(<img [^>]+>)<\/p>/g, '<div class="slide-img">$1</div>');
    return `<section class="frame" data-view="${i}" ${i ? "hidden" : ""}>
      <div class="over">Voltaria / ${number(i)} — ${parts.length}</div><h2 tabindex="-1">${esc(title)}</h2>
      <div class="article">${main}</div>
      <div class="actions">${i ? `<button class="action" data-choose="${i - 1}">← ${t.back}</button>` : ""}
      <button class="action primary" data-choose="${(i + 1) % parts.length}">${i === parts.length - 1 ? t.restart : t.next} →</button>
      ${button(href("manual/" + ids[i]), A[ids[i]].name)}</div></section>`;
  });
  page(
    "demo",
    t.tour,
    t.tryLead,
    wrap(
      lead(t.tour, t.story, t.tryLead) +
        links(button("#voltaria", t.start, true), button("#docker", t.docker)) +
        `<section id="voltaria" class="slides" data-switch><div class="rail">${list(parts, (_, i) => `<button data-choose="${i}" aria-label="${t.step} ${number(i)}" aria-pressed="${!i}">${number(i)}</button>`)}</div>${frames}</section><p class="note">${t.archive}</p>
    ${button(docUrl(story.key), t.full)}${simulation(ctx)}
    <h2 id="docker">${t.docker}</h2><p>${t.tryLead}</p><pre><code>docker run -d --name regia-demo -p 127.0.0.1:8080:8080 ghcr.io/ivseb/regia:demo</code></pre>
    ${links(button(REPO + "/blob/main/README" + (lang === "it" ? ".it" : "") + ".md", t.login), button("http://localhost:8080", t.openDemo), button(url(here.install), t.install))}`,
    ),
  );
}

function manuals(ctx) {
  const {
    t,
    A,
    lang,
    here,
    href,
    page,
    lead,
    grid,
    card,
    related,
    groups,
    button,
    links,
    wrap,
    chapter,
    shot,
    areaGrid,
    flow,
    docUrl,
    esc,
    url,
    HANDS,
    renderDoc,
    landing,
  } = ctx;
  const tabs = (
    k,
    active,
  ) => `<div class="rail process">${list(["product", "functional", "manual"], (kind, i) => `<a href="${href(kind + "/" + k)}" ${kind === active ? 'aria-current="page"' : ""}>${[t.product, t.functional, t.guide][i]}</a>`)}
    <a href="${href("developers/api/" + topics[k][2])}">OpenAPI</a></div>`;
  for (const [k, [num, id, area, more, neighbors]] of Object.entries(topics)) {
    const a = A[k],
      d = chapter(num);
    const picture = shot(id, a.name, true);
    const intro = lead(t.product + " / " + a.name, a.goal, a.lead);
    const ref = `<h2>${t.related}</h2>${lang === "en" ? `<p class="note">${t.itNote}</p>` : ""}${related(more)}`;
    const resources = links(button(docUrl(d.key), t.full, true), button(href("developers/api/" + area), t.api));
    const sample = `<aside class="sample"><span class="over">${t.example}</span><p>${a.example}</p></aside>`;
    const preview = `<div class="fixed">${picture}<p class="note">${esc(d.title)}</p>${resources}</div>`;
    const rule = `<h2>${t.actors}</h2><p>${a.actors}</p><h2>${t.decision}</h2><p>${a.rule}</p>`;
    const status = `<h2>${t.check}</h2><p>${a.result}</p><h2>${t.issue}</h2><p>${a.issue}</p>`;
    const decisions = t.decisions[k];
    const matrix = `<h2>${t.decisions.title}</h2><table><thead><tr>${list(t.decisions.headers, (s) => `<th scope="col">${s}</th>`)}</tr></thead><tbody>${list([0, 2, 4], (i) => `<tr><td>${esc(decisions[i])}</td><td>${esc(decisions[i + 1])}</td></tr>`)}</tbody></table>`;
    const steps = `<ol class="steps-list">${list(a.steps, (s) => `<li>${s}</li>`)}</ol>`;
    const feature = landing[lang].tour.items.find((item) => item.img === id);
    const extra = feature
      ? `<section class="split feature"><div><h2>${esc(feature.title)}</h2><p>${esc(feature.text)}</p></div><ul class="ticks">${list(feature.points, (p) => `<li>${esc(p)}</li>`)}</ul></section>`
      : "";
    const movie = [...renderDoc(d).matchAll(/<figure class="guide-video">.*?<\/figure>/gs)].map((m) => m[0]).join("");
    const featureIndex = {
      demand: 0,
      portfolio: 0,
      projects: 1,
      work: 2,
      finance: 3,
      knowledge: 4,
      testing: 5,
      devsecops: 5,
      risk: 6,
      grc: 6,
      architecture: 7,
      platform: 8,
    };
    const module = ctx.L.modules.items[featureIndex[k]];
    const details = module
      ? `<details class="row"><summary>${t.all} · ${esc(module.name)}</summary><ul>${list(module.points, (p) => `<li>${esc(p)}</li>`)}</ul></details>`
      : "";
    const context = `<h2>${t.model}</h2>${areaGrid(words(neighbors))}`;
    page(
      "product/" + k,
      a.name,
      a.lead,
      wrap(
        `<div class="split"><div>${intro}${links(button(href("demo"), t.extra.play, true), button(href("manual/" + k), t.guide))}</div>${picture}</div>` +
          tabs(k, "product") +
          extra +
          details +
          sample +
          (k === "portfolio" ? simulation(ctx) : "") +
          context +
          resources,
      ),
    );
    page(
      "functional/" + k,
      t.functional + " · " + a.name,
      a.rule,
      wrap(
        lead(t.functional, a.name, a.lead) +
          tabs(k, "functional") +
          `<div class="split align"><div>${rule}${matrix}${sample}${status}</div><div>${ref}${resources}${moduleLinks(ctx, k)}</div></div>` +
          context,
      ),
    );
    page(
      "manual/" + k,
      t.guide + " · " + a.name,
      a.goal,
      wrap(
        lead(t.guide, a.name, a.goal) +
          tabs(k, "manual") +
          `<div class="split align"><div><h2>${t.actors}</h2><p>${a.actors}</p><h2>${t.use}</h2>${steps}${status}${instructions(ctx, k)}</div>${preview}</div>
      <div class="split align"><div><h2>${esc(d.title)}</h2>${movie}</div><div>${ref}</div></div>`,
      ),
    );
  }
  const taskList = tasks(ctx);
  const print = `<button class="action" data-print>${t.print}</button>`;
  const offline = href("manual/print") + "manual.html";
  const guideButtons = links(
    button("#tasks", t.task, true),
    button(href("solutions"), t.role),
    button(url(here.docs) + (lang === "it" ? "#guide-pratiche" : "#hands-on"), t.chapters),
    ctx.pdf ? button(href("manual/print") + "manual.pdf", "PDF") : button(href("manual/print"), t.print),
    `<a class="action" href="${offline}" download="Regia-${lang}.html">${t.offline} ↓</a>`,
  );
  page(
    "manual",
    t.guide,
    t.help,
    wrap(
      lead(t.docs, t.guide, t.help) +
        guideButtons +
        `<h2>${t.screen}</h2>` +
        areaGrid(keys(A), "manual") +
        `<h2 id="tasks">${t.task}</h2><div data-filter><input type="search" aria-label="${t.filter}" placeholder="${t.filter}"><details class="row"><summary>${t.screen}</summary>${screens(ctx)}</details><div class="task-grid">${taskList}</div><p hidden data-empty>${t.empty}</p></div>`,
    ),
  );
  const chapterHtml = HANDS[lang]
    .map((d) => {
      const html = renderDoc(d)
        .replace(/<figure class="guide-video">.*?<\/figure>/gs, "")
        .replace(/ id="/g, ` id="${d.slug}-`)
        .replace(/href="#/g, `href="#${d.slug}-`);
      return `<article id="${d.slug}" class="article">${html}</article>`;
    })
    .join("");
  const contents = `<ol>${list(HANDS[lang], (d) => `<li><a href="#${d.slug}">${esc(d.title)}</a></li>`)}</ol>`;
  const body = `<div class="wrap book">${lead("Regia", t.guide, t.help)}${print}${contents}${list(keys(A), (k) => `<section><h2>${A[k].name}</h2><p>${A[k].actors}</p>${list(A[k].steps, (s) => `<p>• ${s}</p>`)}<b>${A[k].result}</b><p>${A[k].issue}</p></section>`)}${chapterHtml}</div>`;
  page("manual/print", t.print, t.guide, body, "printable");
  ctx.offline(body, lang, here.home + "manual/print/", t.guide);
  page(
    "functional",
    t.functional,
    t.rules,
    wrap(
      lead(t.docs, t.functional, t.rules) +
        flow +
        links(
          button("#glossary", t.glossary),
          button(docUrl("who-does-what"), t.actors),
          button(href("manual"), t.guide),
        ) +
        areaGrid(keys(A), "functional") +
        `<h2>${t.related}</h2>` +
        related("elements fields assessments approvals automations confidentiality config-owners indicators") +
        glossary(ctx),
    ),
  );
  const runbook = list(["setup", "roles", "process", "recovery"], (key, i) => {
    const [title, ...steps] = t.adminBook[key];
    return `<section class="walk split align"><div><span class="over">${number(i)} / ${t.adminGroups[i]}</span><h2>${title}</h2><ol class="steps-list">${list(steps, (step) => `<li>${step}</li>`)}</ol></div><div>${related(adminGroups[i])}</div></section>`;
  });
  page(
    "administration",
    t.admin,
    t.adminLead,
    wrap(
      lead(t.docs, t.admin, t.adminLead) +
        links(button(url(here.install), t.install, true), button(docUrl(chapter(11).key), t.guide)) +
        (lang === "en" ? `<p>${t.itNote}</p>` : "") +
        runbook,
    ),
  );
  const trace = [
    [href("developers/api/devsecops") + "#devsecops_gateDecide", "POST /api/v1/devsecops/gate"],
    [ctx.sourceUrl("internal/api/devsecops/devsecops_gate.go"), "gateDecide"],
    [ctx.sourceUrl("internal/modules/devsecops/gate/gate_decide.go"), "Service.Decide"],
    [docUrl("releases"), A.devsecops.name],
  ];
  const diagram = `<h2>${t.extra.gateTitle}</h2>${grid(trace, ([to, title], i) => card(to, title, t.extra.gateSteps[i], number(i) + " →"), "four")}`;
  page(
    "developers",
    t.dev,
    t.devLead,
    wrap(
      lead(t.technical, t.dev, t.devLead) +
        grid(
          [
            ["developers/api", t.api],
            ["developers/database", t.db],
            ["developers/typescript", t.ts],
            ["developers/map", t.coverage],
          ],
          ([k, s]) => card(href(k), s),
          "four",
        ) +
        links(
          button(href("developers/modules"), t.extra.modules, true),
          button(url("reference/go/"), t.go),
          button(docUrl("architecture"), t.architecture),
          button(docUrl("onboarding"), t.code),
        ) +
        (lang === "en" ? `<p>${t.itNote}</p>` : "") +
        diagram +
        groups(t.devGroups, devGroups) +
        revisionLinks(ctx),
    ),
  );
}
