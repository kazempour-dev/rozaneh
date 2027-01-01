// Checks the texts of the panel: both languages complete, nothing unused, nothing hard-coded.
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";

const root = join(import.meta.dirname, "../src");
const json = (path) => JSON.parse(readFileSync(join(root, path), "utf8"));
const fa = json("i18n/fa.json");
const en = json("i18n/en.json");
const problems = [];

const holes = (text) => (text.match(/\{\w+\}|\[\[\w+\]\]/g) ?? []).sort().join();
for (const key of new Set([...Object.keys(fa), ...Object.keys(en)])) {
  if (!(key in fa) || !(key in en)) problems.push(`${key} is missing in ${key in fa ? "en" : "fa"}.json`);
  else if (!fa[key].trim() || !en[key].trim()) problems.push(`${key} is empty`);
  else if (new Set(holes(fa[key]).split(",")).symmetricDifference(new Set(holes(en[key]).split(","))).size > 0) problems.push(`${key} has other values or terms in the two languages`);
}
for (const text of [...Object.values(fa), ...Object.values(en)]) {
  for (const [, term] of text.matchAll(/\[\[(\w+)\]\]/g)) {
    if (!(`term.${term}` in fa) || !(`term.${term}.is` in fa)) problems.push(`the term ${term} has no explanation`);
  }
}
for (const code of json("api/codes.json")) {
  if (!(`error.${code}` in fa)) problems.push(`error.${code} is missing: the server can answer with it`);
}

const used = new Set();
const prefixes = ["term.", "error.", "audit."];
const spoken = new Set(["alt", "aria-label", "title", "placeholder", "label"]);
const letters = /\p{L}/u;
// Names, commands and examples that are the same in every language.
const sameEverywhere = /^(rozaneh reset-password|dash\.cloudflare\.com|(https:\/\/)?[\w.-]*example\.(com|net)|192\.0\.2\.0\/24\n2001:db8::\/32)$/;

function visit(node, file) {
  const at = () => `${file.fileName}:${file.getLineAndCharacterOfPosition(node.getStart()).line + 1}`;
  if (ts.isStringLiteralLike(node)) used.add(node.text);
  if (ts.isTemplateExpression(node)) prefixes.push(node.head.text);
  if (ts.isJsxText(node) && letters.test(node.text) && !sameEverywhere.test(node.text.trim())) problems.push(`${at()} has a fixed text: ${node.text.trim()}`);
  if (ts.isJsxAttribute(node) && spoken.has(node.name.getText())) {
    const value = node.initializer && ts.isJsxExpression(node.initializer) ? node.initializer.expression : node.initializer;
    if (value && ts.isStringLiteral(value) && letters.test(value.text) && !(value.text in fa) && !sameEverywhere.test(value.text)) problems.push(`${at()} has a fixed text: ${value.text}`);
  }
  ts.forEachChild(node, (child) => visit(child, file));
}
for (const name of readdirSync(root, { recursive: true }).filter((n) => /\.tsx?$/.test(n) && !n.endsWith("schema.ts"))) {
  const file = ts.createSourceFile(join("src", name), readFileSync(join(root, name), "utf8"), ts.ScriptTarget.Latest, true, name.endsWith("x") ? ts.ScriptKind.TSX : ts.ScriptKind.TS);
  visit(file, file);
}
const roots = prefixes.filter((p) => /^[\w-]+\./.test(p));
for (const key of Object.keys(fa)) {
  if (!used.has(key) && !roots.some((p) => key.startsWith(p))) problems.push(`${key} is not used`);
}

if (problems.length > 0) {
  console.error(problems.join("\n"));
  process.exit(1);
}
console.log(`${Object.keys(fa).length} texts in two languages are complete.`);
