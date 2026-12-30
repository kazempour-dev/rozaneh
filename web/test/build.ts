import { execFileSync } from "node:child_process";
import { join } from "node:path";

export const root = join(import.meta.dirname, "../..");
export const demo = join(root, ".bench/demo");

/** The tests use the built panel inside the real program. */
export default function build() {
  execFileSync("npm", ["run", "build"], { cwd: join(root, "web"), stdio: "inherit" });
  execFileSync("go", ["build", "-o", demo, "./tools/demo"], { cwd: root, stdio: "inherit" });
}
