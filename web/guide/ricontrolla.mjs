// Ultimo prodotto provato con i dati demo. Aggiornare dopo il collaudo IT ed EN.
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const verified = "c7a8e7bc2032b5b4f939317afbbe72f4048d9d10";
const args = process.argv.slice(2);
const root = fileURLToPath(new URL("../../", import.meta.url));
const git = (...params) => execFileSync("git", params, { cwd: root, encoding: "utf8" }).split("\0").filter(Boolean);
const common = /^(web\/src\/(shell\.|router\.|main\.|nav\.|i18n\/(it|en)\/casa-menu\.)|scripts\/dev-seed\.sh)/;
// I nomi delle pagine, i moduli e i dizionari corrispondenti spesso condividono la radice.
// Il capitolo 12 usa schermate d'archivio e va controllato a mano.
const paths = [
  [
    "01",
    "Da fare e ricerca",
    /dafare|priorita|palette|globalsearch|search|appearance|profile|strumentipersonali|inbox/,
  ],
  [
    "02",
    "Richieste e portale Business",
    /analysis|areeordine|portal|richiest|request|demand|impatt|query_rel|datiDomanda|chiarimento|approv|decisionpath/,
  ],
  [
    "03",
    "Budget, scenari e benefici",
    /portfolio|portafoglio|cabina|budget|finance|benefici|outcome|simulazione|ranking|scenario/,
  ],
  [
    "04",
    "Piano, impatti e firme",
    /analysis|areeordine|progett|project|plan|impatt|work.?package|approv|governance|gates?|firme|responsibilit|sostitut/,
  ],
  ["05", "Backlog, sprint e ore", /backlog|board|sprint|timesheet|time.?report|work|epic|consegne|rilasciopiani/],
  ["06", "DevSecOps e decisioni", /devsecops|vulnerabilit|sicurezza|gate.?rilascio|pipeline|ambienti|exception/],
  [
    "06b",
    "Piano di rilascio, certificazione e UAT",
    /ea\/Proposal|rilasc|release|certific|devsecops|change|scope|perimetro|pipeline|testing|\/test\//,
  ],
  ["07", "Casi, revisioni e cicli", /\/test\/|testmgmt|testing|ciclo|uat|accettazione|rilasci|certific/],
  ["08", "Rischi, incidenti e controlli", /risk|risch|inciden|grc|compliance|control|access|continuit|dora/],
  [
    "09",
    "Architettura e impatti",
    /analysis|eaApi|diagram|architect|architett|\/ea\/|c4|capabilit|asset|dipenden|applicaz|application/,
  ],
  ["10", "Documenti e ricerca", /knowledge|diagram|ea\/Proposal|document|wiki|search|palette|pianodoc|portalDocumenti/],
  [
    "11",
    "Ruoli, regole e simulazione",
    /admin|access|rbac|responsibilit|chifacosa|chi-fa-cosa|approv|process|simulautente|audit|moduliconfig|modulesconfig|configHome|sostitut/,
  ],
  [
    "12",
    "Voltaria, schermate e rimandi",
    /analysis|portal|richiest|demand|portfolio|cabina|budget|progett|project|approv|backlog|board|rilasc|testmgmt|testing|risk|incident|architect|knowledge/,
  ],
  ["13", "Discovery e Vision", /discovery|project_brief|guided_context|modulesconfig/],
];

if (args.length && !((args[0] === "--base" && args.length === 2) || (args[0] === "--files" && args.length > 1))) {
  console.error("Uso: node web/guide/ricontrolla.mjs [--base revisione | --files percorso ...]");
  process.exit(2);
}
const base = () => git("rev-parse", "--verify", "--end-of-options", (args[1] ?? verified) + "^{commit}")[0].trim();
const files =
  args[0] === "--files"
    ? args.slice(1)
    : [
        ...git("diff", "--name-only", "--no-renames", "-z", base(), "--", "web/src", "internal", "scripts/dev-seed.sh"),
        ...git("ls-files", "-zo", "--exclude-standard", "--", "web/src", "internal"),
      ];
const sources = files.filter(
  (p) =>
    common.test(p) ||
    (/^(web\/src|internal\/(api|modules|engine|platform))\//.test(p) && !/(_test\.go|\.test\.tsx?|\.gen\.ts)$/.test(p)),
);
const films = [];
let count = 0;
for (const [id, name, test] of paths) {
  const pattern = new RegExp(test, "i");
  const matches = sources.filter((p) => common.test(p) || pattern.test(p));
  if (!matches.length) continue;
  count++;
  if (id !== "12") films.push(id + "-");
  console.log(
    id,
    name,
    "·",
    matches.slice(0, 3).join(", "),
    matches.length > 3 ? "(+" + (matches.length - 3) + ")" : "",
  );
}
console.log(
  count ? "Controllare testi e schermate in entrambe le lingue." : "Nessuna corrispondenza nei percorsi censiti.",
);
if (films.length) {
  console.log("Dalla radice del progetto");
  for (const lang of ["it", "en"]) {
    console.log("(cd web && GUIDE_CHECK=1 pnpm guide --project=" + lang + " -g '" + films.join("|") + "')");
  }
}
