const all = (selector, root = document) => [...root.querySelectorAll(selector)];
const one = (selector, root = document) => root.querySelector(selector);
const fold = (s) => s.toLowerCase().normalize("NFD").replace(/\p{M}/gu, "");
const words = (s) => fold(s).trim().split(/\s+/);
const menu = one(".toggle");
function collapse(except) {
  for (const item of all(".drop")) if (item !== except) item.open = false;
}
menu.addEventListener("click", () => menu.setAttribute("aria-expanded", menu.getAttribute("aria-expanded") !== "true"));
document.addEventListener("click", (e) => {
  collapse(e.target.closest(".drop"));
  if (!e.target.closest(".mast")) menu.setAttribute("aria-expanded", "false");
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    collapse();
    menu.setAttribute("aria-expanded", "false");
  }
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
    e.preventDefault();
    one("[data-search]").click();
  }
});
all("[data-switch]").forEach((box) => {
  const choices = all("[data-choose]", box),
    views = all("[data-view]", box);
  for (const button of choices)
    button.onclick = () => {
      const chosen = button.dataset.choose;
      for (const node of choices)
        if (node.closest(".rail")) node.setAttribute("aria-pressed", node.dataset.choose === chosen);
      for (const node of views) node.hidden = node.dataset.view !== chosen;
      const current = one('.rail button[aria-pressed="true"]', box);
      const rail = one(".rail", box);
      if (rail.scrollWidth > rail.clientWidth)
        rail.scrollLeft +=
          current.getBoundingClientRect().left -
          rail.getBoundingClientRect().left -
          (rail.clientWidth - current.offsetWidth) / 2;
      if (box.id === "voltaria") {
        one("section:not([hidden]) h2", box).focus({ preventScroll: true });
        box.scrollIntoView({ block: "start" });
      }
    };
});
all("[data-filter]").forEach((box) => {
  const input = one("input", box);
  const items = all("[data-filter-item]", box).map((node) => [
    node,
    fold(node.matches(".op") ? node.id + " " + one("summary", node).textContent : node.textContent),
  ]);
  const groups = all("section", box);
  input.oninput = () => {
    const terms = words(input.value);
    let count = 0;
    for (const [node, text] of items) {
      node.hidden = !terms.every((s) => text.includes(s));
      if (!node.hidden) count++;
    }
    for (const group of groups) group.hidden = !one("[data-filter-item]:not([hidden])", group);
    one("[data-empty]", box).hidden = !!count;
  };
});
function reveal() {
  let id;
  try {
    id = decodeURIComponent(location.hash.slice(1));
  } catch {
    return;
  }
  const target = document.getElementById(id);
  if (!target?.matches("details")) return;
  if (target.hidden || target.closest("section[hidden]")) {
    const input = one("input", target.closest("[data-filter]"));
    input.value = "";
    input.oninput();
  }
  target.open = true;
  target.scrollIntoView();
}
window.addEventListener("hashchange", reveal);
reveal();

const dialog = one(".lookup");
const query = one("input", dialog);
const results = one("div", dialog);
let index;
function search() {
  if (!index) return;
  const terms = words(query.value);
  const hits = [];
  for (const [href, title, desc, name, body] of index) {
    if (!terms.every((term) => body.includes(term))) continue;
    hits.push({ href, title, desc, rank: terms.filter((term) => name.includes(term)).length });
  }
  hits.sort((a, b) => b.rank - a.rank);
  results.replaceChildren();
  if (!hits.length) results.textContent = dialog.dataset.empty;
  for (const { href, title, desc } of hits.slice(0, 30)) {
    const a = document.createElement("a");
    a.href = href;
    a.textContent = title;
    a.onclick = () => dialog.close();
    const small = document.createElement("small");
    const at = Math.max(0, fold(desc).indexOf(terms[0]) - 40);
    small.textContent = (at ? "…" : "") + desc.slice(at, at + 160);
    a.append(small);
    results.append(a);
  }
  results.scrollTop = 0;
}
one("[data-search]").onclick = async () => {
  menu.setAttribute("aria-expanded", "false");
  dialog.showModal();
  query.select();
  if (!index) {
    results.textContent = dialog.dataset.wait;
    try {
      const response = await fetch(dialog.dataset.index);
      if (!response.ok) throw Error(response.status);
      const data = await response.json();
      const go = await fetch(new URL("go-symbols.json", response.url));
      if (go.ok)
        for (const [href, pkg, symbols] of await go.json()) {
          for (const name of symbols) data.push([href + "#" + name, name, "Go · " + pkg]);
        }
      index = data.map(([href, name, desc]) => [href, name, desc, fold(name), fold(name + " " + desc)]);
    } catch {
      results.textContent = dialog.dataset.fail;
      return;
    }
  }
  search();
};
query.oninput = search;
query.onkeydown = (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    one("a", results)?.click();
  }
};
dialog.onclick = (e) => {
  if (e.target === dialog) dialog.close();
};
for (const node of all(".shot,.slide-img img,.docs-layout .article img:not(a img)")) {
  if (node.nodeName === "IMG") {
    const anchor = document.createElement("a");
    anchor.href = node.src;
    node.replaceWith(anchor);
    anchor.append(node);
  }
  const link = node.closest("a");
  link.onclick = (e) => {
    if (e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    const zoom = document.createElement("dialog");
    zoom.className = "zoom";
    const close = one("button", dialog).cloneNode(true);
    zoom.append(close, one("img", link).cloneNode());
    zoom.onclick = () => zoom.close();
    zoom.onclose = () => zoom.remove();
    document.body.append(zoom);
    zoom.showModal();
  };
}
for (const button of all("[data-print]")) button.onclick = () => print();

for (const box of all(".simulator")) {
  const money = new Intl.NumberFormat(document.documentElement.lang, {
    style: "currency",
    currency: "EUR",
    maximumFractionDigits: 0,
  });
  const result = one("output", box);
  function calculate() {
    const left = all("input:checked", box).reduce(
      (rest, input) => rest - Number(input.value),
      Number(box.dataset.budget),
    );
    result.classList.toggle("overrun", left < 0);
    result.textContent = (left < 0 ? box.dataset.over : box.dataset.left) + " · " + money.format(Math.abs(left));
  }
  box.onchange = calculate;
  calculate();
}
