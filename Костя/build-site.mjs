import { readdir, readFile, stat, writeFile } from "node:fs/promises";
import { existsSync } from "node:fs";
import path from "node:path";

const root = process.cwd();
const outputFile = path.join(root, "website-data.js");
const ignoredDirectories = new Set([
  ".git",
  ".obsidian",
  "assets",
  "node_modules",
]);

function toPosixPath(filePath) {
  return filePath.split(path.sep).join("/");
}

async function walk(directory) {
  const entries = await readdir(directory, { withFileTypes: true });
  const files = [];

  for (const entry of entries) {
    if (entry.isDirectory()) {
      if (entry.name.toLowerCase().startsWith("mdwiki-")) continue;
      if (ignoredDirectories.has(entry.name)) continue;
      files.push(...(await walk(path.join(directory, entry.name))));
      continue;
    }

    if (entry.isFile() && entry.name.toLowerCase().endsWith(".md")) {
      files.push(path.join(directory, entry.name));
    }
  }

  return files;
}

function normalizeLinkedTarget(target) {
  if (!target) return null;

  const withoutAlias = target.split("|")[0];
  const withoutHeading = withoutAlias.split("#")[0];
  const cleanTarget = withoutHeading
    .trim()
    .replace(/\\/g, "/")
    .replace(/\.md$/i, "");

  if (!cleanTarget) return null;

  return cleanTarget.split("/").filter(Boolean).join("/");
}

function obsidianFileFromUrl(value) {
  try {
    const url = new URL(value);
    return url.searchParams.get("file");
  } catch {
    const match = value.match(/[?&]file=([^&]+)/);
    return match ? decodeURIComponent(match[1]) : null;
  }
}

function extractLinks(markdown) {
  const targets = new Set();
  const wikilinkPattern = /!?\[\[([^\]]+)\]\]/g;
  const markdownLinkPattern = /!?\[[^\]]*\]\(([^)]+)\)/g;
  let match;

  while ((match = wikilinkPattern.exec(markdown)) !== null) {
    const target = normalizeLinkedTarget(match[1]);
    if (target) targets.add(target);
  }

  while ((match = markdownLinkPattern.exec(markdown)) !== null) {
    const rawUrl = match[1].trim();

    if (rawUrl.startsWith("obsidian://")) {
      const target = normalizeLinkedTarget(obsidianFileFromUrl(rawUrl));
      if (target) targets.add(target);
      continue;
    }

    if (/\.md(?:#.*)?$/i.test(rawUrl)) {
      const target = normalizeLinkedTarget(decodeURIComponent(rawUrl));
      if (target) targets.add(target);
    }
  }

  return [...targets].sort((a, b) => a.localeCompare(b, "ru"));
}

function extractVaultTitle(markdownFiles) {
  for (const markdown of markdownFiles) {
    const match = markdown.match(/obsidian:\/\/open\?[^)\s]+/);
    if (!match) continue;

    try {
      const url = new URL(match[0]);
      const vault = url.searchParams.get("vault");
      if (vault) return vault;
    } catch {
      const vaultMatch = match[0].match(/[?&]vault=([^&]+)/);
      if (vaultMatch) return decodeURIComponent(vaultMatch[1]);
    }
  }

  return "BLACK HORIZON 1908";
}

function countWords(markdown) {
  return (markdown.match(/[\p{L}\p{N}]+/gu) ?? []).length;
}

function pageTitleFromPath(filePath) {
  return path.basename(filePath, path.extname(filePath));
}

const markdownFiles = (await walk(root)).sort((a, b) =>
  toPosixPath(path.relative(root, a)).localeCompare(
    toPosixPath(path.relative(root, b)),
    "ru",
  ),
);

const rawPages = await Promise.all(
  markdownFiles.map(async (filePath) => {
    const relativePath = toPosixPath(path.relative(root, filePath));
    const markdown = await readFile(filePath, "utf8");
    const slug = relativePath.replace(/\.md$/i, "");
    const fileStats = await stat(filePath);

    return {
      title: pageTitleFromPath(filePath),
      slug,
      path: relativePath,
      markdown,
      links: extractLinks(markdown),
      wordCount: countWords(markdown),
      updatedAt: fileStats.mtime.toISOString(),
    };
  }),
);

const firstNonEmptyPage = rawPages.find((page) => page.markdown.trim());
const data = {
  title: extractVaultTitle(rawPages.map((page) => page.markdown)),
  generatedAt: new Date().toISOString(),
  coverImage: existsSync(path.join(root, "assets/story-cover.png"))
    ? "assets/story-cover.png"
    : null,
  firstPageSlug: firstNonEmptyPage?.slug ?? rawPages[0]?.slug ?? "",
  pages: rawPages,
};

const javascript = `window.STORY_SITE = ${JSON.stringify(data, null, 2).replace(
  /<\/script/gi,
  "<\\/script",
)};\n`;

await writeFile(outputFile, javascript, "utf8");
console.log(`Wrote ${path.relative(root, outputFile)} with ${rawPages.length} pages.`);
