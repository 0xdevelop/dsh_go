import { copyFile, mkdir, rm } from "node:fs/promises";
import { join } from "node:path";

const dgRoot = import.meta.dir;
const dgOutput = join(dgRoot, "dist");

await rm(dgOutput, { recursive: true, force: true });
await mkdir(dgOutput, { recursive: true });

const dgResult = await Bun.build({
  entrypoints: [join(dgRoot, "src", "dg_index.ts")],
  outdir: dgOutput,
  target: "browser",
  minify: true,
  naming: "[name].[ext]",
});

if (!dgResult.success) {
  for (const dgLog of dgResult.logs) console.error(dgLog);
  process.exit(1);
}

await copyFile(join(dgRoot, "src", "dg_index.html"), join(dgOutput, "dg_index.html"));
await copyFile(join(dgRoot, "src", "dg_index.css"), join(dgOutput, "dg_index.css"));
