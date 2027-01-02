import fs from "node:fs";
import path from "node:path";

// I componenti omonimi di aree diverse possono avere tipi differenti.
function qualify(value, area) {
  return JSON.parse(
    JSON.stringify(value, (key, v) =>
      key === "$ref" && typeof v === "string"
        ? v.replace("#/components/schemas/", "#/components/schemas/" + area + "_")
        : v,
    ),
  );
}

const headers = {
  github: "X-Hub-Signature-256",
  gitlab: "X-Gitlab-Token",
  gitea: "X-Gitea-Signature",
  servicenow: "X-Regia-Signature",
};

function scheme({ guide, route }) {
  if (guide === "api") return;
  if (guide === "api-webhook") return route.split("/")[4];
  return route.startsWith("/scim/") ? "scim" : "bearer";
}

export function integrationSpec({ catalog, schemas, payload, gate, DIST }) {
  const paths = {};
  const models = {};
  const securitySchemes = {
    bearer: { type: "http", scheme: "bearer" },
    scim: { type: "http", scheme: "bearer", bearerFormat: "SCIM" },
  };
  for (const [provider, name] of Object.entries(headers))
    securitySchemes[provider] = { type: "apiKey", in: "header", name };
  for (const { area, ops, spec } of catalog) {
    for (const entry of ops.filter((o) => o.guide)) {
      const { method, route, op, access } = entry;
      const item = qualify(op, area);
      const auth = scheme(entry);
      if (auth && !securitySchemes[auth]) throw Error(route);
      item.security = auth ? [{ [auth]: [] }] : [];
      item["x-regia-access"] = access;
      if (route === gate) {
        item.requestBody.content["application/json"].example = payload;
        item["x-regia-permission"] = "devsecops.gate";
      }
      if (route === "/api/v1/testing/junit") {
        for (const p of item.parameters ?? []) if (p.name === "application") p.required = true;
      }
      (paths[route] ??= {})[method.toLowerCase()] = item;
      for (const key of schemas(spec, op)) {
        models[area + "_" + key] = qualify(spec.components.schemas[key], area);
      }
    }
  }
  const doc = {
    openapi: "3.1.0",
    info: { title: "Regia Integration API", version: "v1" },
    paths,
    components: { schemas: models, securitySchemes },
  };
  fs.writeFileSync(path.join(DIST, "openapi/integration.json"), JSON.stringify(doc, null, 2) + "\n");
}
