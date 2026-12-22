import { readFileSync, writeFileSync, mkdirSync } from "node:fs";
import Ajv from "ajv/dist/2020.js";
import addFormats from "ajv-formats";
import standaloneCode from "ajv/dist/standalone/index.js";
const doc = JSON.parse(
  readFileSync(
    new URL("../../api/openapi/admin-m2.yaml", import.meta.url),
    "utf8",
  ),
);
const schemas = doc.components.schemas;
function type(s) {
  if (s.$ref) return s.$ref.split("/").at(-1);
  if (s.const !== undefined) return JSON.stringify(s.const);
  if (s.enum) return s.enum.map((v) => JSON.stringify(v)).join(" | ");
  if (s.anyOf || s.oneOf) return (s.anyOf || s.oneOf).map(type).join(" | ");
  if (s.type === "array") return `(${type(s.items)})[]`;
  if (s.type === "integer") return "number | bigint";
  if (s.type === "object")
    return (
      "{\n" +
      Object.entries(s.properties)
        .map(
          ([k, v]) =>
            `  ${JSON.stringify(k)}${s.required?.includes(k) ? "" : "?"}: ${type(v)};`,
        )
        .join("\n") +
      "\n}"
    );
  return s.type;
}
const target = new URL("../src/lib/api/contract.ts", import.meta.url);
mkdirSync(new URL("../src/lib/api/", import.meta.url), { recursive: true });
writeFileSync(
  target,
  "// Generated from current M2 contract. Run npm run generate.\n" +
    Object.entries(schemas)
      .map(([k, v]) => `export type ${k} = ${type(v)};`)
      .join("\n"),
);
// Compile at build time: runtime validators must work under CSP without unsafe-eval.
const rootSchema = {
  $id: "https://gateway.local/m2",
  components: doc.components,
};
const ajv = new Ajv({ strict: false, code: { source: true, esm: true } });
addFormats(ajv);
ajv.addSchema(rootSchema);
const exported = Object.fromEntries(
  Object.keys(schemas).map((name) => [
    name,
    `https://gateway.local/m2#/components/schemas/${name}`,
  ]),
);
let code = standaloneCode(ajv, exported);
code = code.replaceAll(
  'require("ajv-formats/dist/formats").fullFormats',
  "fullFormats",
);
if (code.includes("require(") || code.includes("new Function("))
  throw new Error("Unexpected runtime dependency in standalone validators");
writeFileSync(
  new URL("../src/lib/api/validators.js", import.meta.url),
  '// Generated. Run npm run generate.\nimport { fullFormats } from "ajv-formats/dist/formats.js";\n' +
    code,
);
writeFileSync(
  new URL("../src/lib/api/validators.d.ts", import.meta.url),
  "// Generated.\n" +
    Object.keys(schemas)
      .map((name) => `export const ${name}: (value: unknown) => boolean;`)
      .join("\n"),
);
writeFileSync(
  new URL("../src/lib/api/schema.json", import.meta.url),
  JSON.stringify({
    $id: "https://gateway.local/m2",
    components: doc.components,
  }),
);
