// Every guide exists in both languages with the same commands, and every link and picture leads somewhere.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";

const root = join(import.meta.dirname, "../..");
const faults = [];
const names = readdirSync(join(root, "docs/en"));
const other = readdirSync(join(root, "docs/fa"));
if (names.join() !== other.join()) faults.push("docs/en and docs/fa do not hold the same guides");

const read = (file) => readFileSync(join(root, file), "utf8");
const commands = (text) => [...text.matchAll(/^ *```(?:bash|powershell)\n([\s\S]*?)^ *```/gm)].map((m) => m[1].replace(/^ +/gm, "")).join();
for (const name of names) {
  if (commands(read(`docs/en/${name}`)) !== commands(read(`docs/fa/${name}`))) faults.push(`${name}: the commands differ between the languages`);
}
if (commands(read("README.md")).split("\n")[0] !== commands(read("README.fa.md")).split("\n")[0]) faults.push("the READMEs install differently");

const files = ["README.md", "README.fa.md", "SECURITY.md", ...names.map((n) => `docs/en/${n}`), ...other.map((n) => `docs/fa/${n}`)];
for (const file of files) {
  for (const [, target] of read(file).matchAll(/(?:\]\(|src=")([^)"\s]+)/g)) {
    const path = target.replace(/#.*$/, "");
    if (/^https?:/.test(target) || path === "") continue;
    if (!existsSync(join(root, dirname(file), path))) faults.push(`${file}: ${target} does not exist`);
  }
}
if (faults.length > 0) {
  console.error(faults.join("\n"));
  process.exit(1);
}
console.log(`${names.length} guides in two languages are complete.`);
