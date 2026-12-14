import { cp, mkdir, rm } from "node:fs/promises";
import { join } from "node:path";

const frontendDir = join(import.meta.dir, "..");
const frontendDist = join(frontendDir, "dist");
const harnessDist = join(frontendDir, "..", "tmp", "deepseek-harness", "apps", "web", "dist");

await rm(frontendDist, { recursive: true, force: true });
await cp(harnessDist, frontendDist, {
  recursive: true,
  filter(source) {
    return !source.includes(`${join("dist", "preview")}`);
  },
}).catch((err: unknown) => {
  console.error("frontend: missing DeepSeek Harness web dist at", harnessDist);
  console.error(err);
  process.exit(1);
});
await mkdir(frontendDist, { recursive: true });
