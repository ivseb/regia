// Nessuna scrittura del server resta senza un comando a schermo: ogni POST, PUT, PATCH e DELETE di internal/api
// deve essere chiamata da una pagina, oppure stare in write-api-exceptions.ts con il motivo. È il modo in cui
// sono nate le cose che «si vedono ma non si gestiscono»: il server lo permetteva e nessuna pagina lo chiedeva.
// Conta solo il client usato: un metodo di un *Api.ts che nessuno richiama vale come se non ci fosse.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, resolve } from "node:path";
import { parseSync } from "vite";
import { ECCEZIONI } from "./write-api-exceptions.ts";

const root = resolve(import.meta.dirname, "..", "..");
const WRITE = /^(POST|PUT|PATCH|DELETE)$/;

function files(dir: string, ok: RegExp): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n);
    return statSync(p).isDirectory() ? files(p, ok) : ok.test(n) ? [p] : [];
  });
}

// ---- Server: le rotte di scrittura registrate in internal/api ----

// «/api/v1/elements/{ref}/links» diventa «/elements/:/links» con un asterisco al posto dei due punti: senza prefisso, un asterisco per parametro.
const clean = (p: string) =>
  p
    .replace(/^\/api\/v1/, "")
    .replace(/\{[^}]*\}/g, "*")
    .replace(/\?.*$/, "")
    .replace(/\/$/, "");

// I percorsi comuni possono essere costanti di un pacchetto HTTP importato.
// Un riferimento ambiguo o non risolto deve interrompere il controllo.
function importedPath(src: string, ref: string, read: (dir: string) => string[]): string {
  const [alias, name] = ref.split(".");
  const imports = [...src.matchAll(/^\s*(?:(\w+)\s+)?"regia\/internal\/api\/([\w/]+)"\s*$/gm)];
  const dirs = imports.filter(([, local, dir]) => (local ?? dir.split("/").at(-1)) === alias);
  assert.equal(dirs.length, 1, `import non univoco per ${ref}`);
  const literal = new RegExp(`^\\s*(?:const\\s+)?${name}\\s*=\\s*"([^"]*)"`, "gm");
  const values = read(dirs[0][2]).flatMap((source) => [...source.matchAll(literal)].map((m) => m[1]));
  assert.equal(values.length, 1, `percorso non univoco per ${ref}`);
  return values[0];
}

function packageSources(dir: string): string[] {
  const base = join(root, "internal", "api", dir);
  return readdirSync(base)
    .filter((name) => name.endsWith(".go") && !name.endsWith("_test.go"))
    .map((name) => readFileSync(join(base, name), "utf8"));
}

test("un percorso importato si risolve nel pacchetto dichiarato anche con alias", () => {
  const source = 'import (\n paths "regia/internal/api/shared"\n)';
  const read = (dir: string) => (dir === "shared" ? ['const (\n CreatePath = "/api/v1/example"\n)'] : []);
  assert.equal(importedPath(source, "paths.CreatePath", read), "/api/v1/example");
  assert.throws(() => importedPath(source, "other.CreatePath", read));
  assert.throws(() => importedPath(source, "paths.Missing", read));
  assert.throws(() => importedPath(source, "paths.CreatePath", (dir) => [...read(dir), ...read(dir)]));
});

function serverRoutes(): string[] {
  const out = new Set<string>();
  for (const f of files(join(root, "internal", "api"), /\.go$/)) {
    if (f.endsWith("_test.go")) continue;
    const src = readFileSync(f, "utf8");
    for (const m of src.matchAll(/HandleFunc\(("(?:POST|PUT|PATCH|DELETE) [^,]*),/g)) {
      // «"POST "+b+"/engagements"»: le parti fra virgolette così come sono, gli identificatori cercati nel file.
      let texts = [""];
      for (const x of m[1].split("+").map((y) => y.trim())) {
        let vs = [x.slice(1, -1)];
        if (/^\w+\.\w+$/.test(x)) {
          vs = [importedPath(src, x, packageSources)];
        } else if (!x.startsWith('"')) {
          const before = src.slice(0, m.index);
          // «b, it := "/api/v1/a", "/api/v1/b"»: il valore sta nella stessa posizione del nome.
          const multi = [...before.matchAll(/((?:\w+, )+\w+) :?= ((?:"[^"]*", )+"[^"]*")/g)]
            .map((y) => [y[1].split(", "), y[2].split(", ")])
            .filter((y) => y[0].includes(x))
            .pop();
          const d = multi
            ? ["", multi[1][multi[0].indexOf(x)].slice(1, -1)]
            : [
                ...before.matchAll(new RegExp(`\\b${x}\\s*:?=\\s*(?:"([^"]*)"|range \\[\\]string\\{([^}]*)\\})`, "g")),
              ].pop();
          assert.ok(d, `${f}: non so quanto vale ${x} in ${m[0]}`);
          vs = d[2] ? [...d[2].matchAll(/"([^"]*)"/g)].map((y) => y[1]) : [d[1]];
        }
        texts = texts.flatMap((t) => vs.map((v) => t + v));
      }
      for (const text of texts) {
        const [method, path] = text.split(/\s+/);
        if (path.startsWith("/api/v1/")) out.add(`${method} ${clean(path)}`);
      }
    }
  }
  return [...out].sort();
}

// ---- Client: le scritture chiamate da codice che una pagina raggiunge ----

type Call = { method: string; path: string; owner?: string };
// Un nodo dell'albero ESTree: si guardano pochi tipi, gli altri si attraversano.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
type Node = any;

// Nome dichiarato nel file: il valore, e per le piccole funzioni ciò che restituiscono.
type Decl = { name: string; init?: Node; result?: Node };

function declarations(n: Node, out: Decl[] = []): Decl[] {
  if (Array.isArray(n)) n.forEach((x) => declarations(x, out));
  else if (n && typeof n === "object") {
    if (n.type === "VariableDeclarator" && n.id?.name && n.init) {
      const fn = n.init.type === "ArrowFunctionExpression";
      out.push({
        name: n.id.name,
        init: n.init,
        result: fn && n.init.body.type !== "BlockStatement" ? n.init.body : undefined,
      });
    }
    if (n.type === "FunctionDeclaration" && n.id)
      out.push({ name: n.id.name, result: n.body?.body.find((x: Node) => x.type === "ReturnStatement")?.argument });
    for (const k of Object.keys(n)) if (k !== "type" && n[k] && typeof n[k] === "object") declarations(n[k], out);
  }
  return out;
}

const bare = (e: Node): Node =>
  e &&
  /^(ParenthesizedExpression|TSAsExpression|TSNonNullExpression|TSSatisfiesExpression|ChainExpression)$/.test(e.type)
    ? bare(e.expression)
    : e;

/** I valori possibili di un'espressione: testi, modelli, condizioni, costanti e piccole funzioni dello stesso file. */
function values(node: Node, decls: Decl[], depth = 0): string[] {
  const e = bare(node);
  if (!e || depth > 6) return ["*"];
  if (e.type === "Literal") return [String(e.value)];
  if (e.type === "ConditionalExpression")
    return [...values(e.consequent, decls, depth + 1), ...values(e.alternate, decls, depth + 1)];
  if (e.type === "TemplateLiteral") {
    let acc: string[] = [e.quasis[0].value.cooked];
    e.expressions.forEach((x: Node, i: number) => {
      const vs = values(x, decls, depth + 1);
      acc = acc.flatMap((t) => vs.map((v) => t + v + e.quasis[i + 1].value.cooked));
    });
    return acc;
  }
  if (e.type === "BinaryExpression" && e.operator === "+") {
    const r = values(e.right, decls, depth + 1);
    return values(e.left, decls, depth + 1).flatMap((x) => r.map((y) => x + y));
  }
  const isCall = e.type === "CallExpression";
  const name = e.type === "Identifier" ? e.name : isCall && e.callee.type === "Identifier" ? e.callee.name : "";
  if (!name || name === "q" || name === "encodeURIComponent") return ["*"];
  const found: string[] = [];
  for (const d of decls) {
    if (d.name !== name) continue;
    if (isCall && d.result) found.push(...values(d.result, decls, depth + 1));
    if (!isCall && d.init && !d.result) found.push(...values(d.init, decls, depth + 1));
  }
  if (found.length) return found;
  return ["*"];
}

/** Il pezzo di client che contiene la chiamata («collegamentiApi.add»): solo per gli oggetti esportati in cima al file. */
function ownerOf(up: Node[]): string | undefined {
  if (up[1]?.type !== "ExportNamedDeclaration" || up[2]?.type !== "VariableDeclaration") return undefined;
  const d = up[3];
  if (d?.type !== "VariableDeclarator" || bare(d.init)?.type !== "ObjectExpression") return undefined;
  const props = up.filter((n) => n.type === "Property" && !n.computed).map((n) => n.key.name ?? n.key.value);
  // Le proprietà dentro gli argomenti della chiamata non fanno parte del nome: vale la prima.
  return props.length ? `${d.id.name}.${props[0]}` : undefined;
}

function clientCalls(): Call[] {
  const list: Call[] = [];
  const texts: string[] = [];
  for (const f of files(join(root, "web", "src"), /\.tsx?$/)) {
    if (f.includes("/i18n/")) continue;
    const src = readFileSync(f, "utf8");
    texts.push(src);
    const program: Node = parseSync(f, src).program;
    // Usa lo stesso albero delle chiamate per intercettare anche un import con alias.
    if (!f.startsWith(join(root, "web", "src", "api") + "/")) {
      for (const statement of program.body) {
        if (statement.type !== "ImportDeclaration") continue;
        for (const specifier of statement.specifiers) {
          assert.notEqual(specifier.imported?.name, "call", "Sposta la chiamata HTTP da " + f + " in src/api");
        }
      }
    }
    const decls = declarations(program.body);
    const walk = (n: Node, up: Node[]) => {
      if (Array.isArray(n)) return n.forEach((x) => walk(x, up));
      if (!n || typeof n.type !== "string") return;
      const here = [...up, n];
      const callee =
        n.type === "CallExpression" ? (n.callee.name ?? (n.callee.property?.name === "open" ? "open" : "")) : "";
      if (callee) {
        let methods: string[] = [];
        let path: Node;
        if (callee === "fetch" && n.arguments[1]?.type === "ObjectExpression") {
          for (const p of n.arguments[1].properties) if (p.key?.name === "method") methods = values(p.value, decls);
          path = n.arguments[0];
        } else if (callee === "download") {
          methods = ["POST"]; // scarica un file inviando i dati del modulo (policyApi.ts)
          path = n.arguments[0];
        } else if (n.arguments.length >= 2) {
          methods = values(n.arguments[0], decls);
          path = n.arguments[1];
        }
        methods = methods.filter((m) => WRITE.test(m));
        if (methods.length && path) {
          const owner = ownerOf(here);
          for (const m of methods) for (const v of values(path, decls)) list.push({ method: m, path: clean(v), owner });
        }
      }
      for (const k of Object.keys(n)) if (k !== "type" && n[k] && typeof n[k] === "object") walk(n[k], here);
    };
    walk(program, []);
  }
  const all = texts.join("\n");
  return list.filter((c) => !c.owner || new RegExp(`\\b${c.owner.replace(".", "\\s*\\??\\.\\s*")}\\b`).test(all));
}

/** Il percorso chiamato corrisponde alla rotta? Un asterisco vale un pezzo qualunque, da una parte e dall'altra. */
function same(route: string, path: string): boolean {
  const a = route.split("/");
  const b = path.split("/");
  if (a.length !== b.length) return false;
  return a.every((x, i) => {
    if (x === "*" || b[i] === "*") return true;
    return new RegExp(
      `^${b[i]
        .split("*")
        .map((y) => y.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"))
        .join(".*")}$`,
    ).test(x);
  });
}

test("ogni scrittura del server ha una pagina che la chiama, o un motivo per non averla", () => {
  const routes = serverRoutes();
  const calls = clientCalls();
  assert.ok(routes.length > 400, `trovate solo ${routes.length} rotte: la ricerca nel codice Go non funziona più`);
  assert.ok(calls.length > 400, `trovate solo ${calls.length} chiamate: la ricerca nel client non funziona più`);
  const orphan = routes.filter((r) => {
    const [m, p] = r.split(" ");
    return !calls.some((c) => c.method === m && same(p, c.path));
  });
  const known = new Set(Object.keys(ECCEZIONI));
  const missing = orphan.filter((r) => !known.has(r));
  assert.deepEqual(
    missing,
    [],
    "API di scrittura che nessuna pagina chiama: aggiungi il comando, oppure scrivi il motivo in web/test/write-api-exceptions.ts",
  );
  const stale = [...known].filter((r) => !orphan.includes(r));
  assert.deepEqual(
    stale,
    [],
    "Eccezioni non più vere (la pagina c'è, o la rotta non esiste più): toglile da web/test/write-api-exceptions.ts",
  );
});
