import { execFile } from "node:child_process";
import { cp, mkdir, rm } from "node:fs/promises";
import { existsSync } from "node:fs";
import path from "node:path";
import { promisify } from "node:util";

const execFileAsync = promisify(execFile);
const root = process.cwd();
const outputDirectory = path.join(root, "public-site");

const files = [
  "index.html",
  "site.css",
  "site.js",
  "website-data.js",
  ".nojekyll",
];

await execFileAsync(process.execPath, ["build-site.mjs"], { cwd: root });

if (path.basename(outputDirectory) !== "public-site") {
  throw new Error("Refusing to write outside public-site.");
}

await rm(outputDirectory, { recursive: true, force: true });
await mkdir(path.join(outputDirectory, "assets"), { recursive: true });

for (const file of files) {
  await cp(path.join(root, file), path.join(outputDirectory, file));
}

if (existsSync(path.join(root, "assets/story-cover.png"))) {
  await cp(
    path.join(root, "assets/story-cover.png"),
    path.join(outputDirectory, "assets/story-cover.png"),
  );
}

console.log(`Prepared ${path.relative(root, outputDirectory)} for deployment.`);
