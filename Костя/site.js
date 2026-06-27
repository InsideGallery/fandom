(function () {
  const site = window.STORY_SITE ?? {
    title: "BLACK HORIZON 1908",
    pages: [],
    firstPageSlug: "",
  };

  const pageList = document.getElementById("page-list");
  const note = document.getElementById("note");
  const searchInput = document.getElementById("search-input");
  const pageCount = document.getElementById("page-count");
  const wordCount = document.getElementById("word-count");
  const coverTitle = document.getElementById("cover-title");
  const coverKicker = document.getElementById("cover-kicker");
  const coverImage = document.getElementById("cover-image");
  const graph = document.getElementById("graph");
  const backlinks = document.getElementById("backlinks");
  const linkCount = document.getElementById("link-count");

  const pages = [...site.pages].sort((a, b) => a.title.localeCompare(b.title, "ru"));
  const pagesBySlug = new Map(pages.map((page) => [page.slug.toLowerCase(), page]));
  const pagesByTitle = new Map(pages.map((page) => [page.title.toLowerCase(), page]));

  coverTitle.textContent = site.title;
  coverKicker.textContent = pages.length === 1 ? "1 страница" : `${pages.length} страниц`;

  if (site.coverImage) {
    coverImage.src = site.coverImage;
  }

  function encodeSlug(slug) {
    return encodeURIComponent(slug);
  }

  function decodeSlug(value) {
    try {
      return decodeURIComponent(value);
    } catch {
      return value;
    }
  }

  function routeSlug() {
    const raw = window.location.hash.replace(/^#\/?/, "");
    const slug = decodeSlug(raw);
    if (slug && pagesBySlug.has(slug.toLowerCase())) return slug;
    return site.firstPageSlug || pages[0]?.slug || "";
  }

  function escapeHtml(value) {
    return String(value)
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#39;");
  }

  function escapeAttribute(value) {
    return escapeHtml(value).replaceAll("`", "&#96;");
  }

  function displayTarget(target) {
    const clean = target
      .split("|")[0]
      .split("#")[0]
      .trim()
      .replace(/\\/g, "/")
      .replace(/\.md$/i, "");
    const parts = clean.split("/").filter(Boolean);
    return parts[parts.length - 1] || clean;
  }

  function normalizeTarget(target) {
    const clean = target
      .split("|")[0]
      .split("#")[0]
      .trim()
      .replace(/\\/g, "/")
      .replace(/\.md$/i, "");
    return clean.split("/").filter(Boolean).join("/");
  }

  function resolveTarget(target) {
    const normalized = normalizeTarget(target);
    if (!normalized) return null;
    return (
      pagesBySlug.get(normalized.toLowerCase()) ||
      pagesByTitle.get(displayTarget(normalized).toLowerCase()) ||
      null
    );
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

  function safeUrl(value) {
    const url = value.trim();
    if (/^(https?:|mailto:|tel:)/i.test(url)) return url;
    if (/^[./#?&=%\w\u0400-\u04ff -]+$/i.test(url) && !/^javascript:/i.test(url)) {
      return url;
    }
    return "";
  }

  function makeWikiLink(rawTarget, alias) {
    const target = normalizeTarget(rawTarget);
    const resolved = resolveTarget(target);
    const label = alias || displayTarget(rawTarget);

    if (!resolved) {
      return `<span class="missing-link" title="Нет страницы: ${escapeAttribute(label)}">${escapeHtml(label)}</span>`;
    }

    return `<a class="wiki-link" href="#/${encodeSlug(resolved.slug)}">${escapeHtml(label)}</a>`;
  }

  function makeMarkdownLink(label, url) {
    const cleanUrl = url.trim();

    if (cleanUrl.startsWith("obsidian://")) {
      const target = obsidianFileFromUrl(cleanUrl);
      return target
        ? makeWikiLink(target, label)
        : `<span class="missing-link">${escapeHtml(label)}</span>`;
    }

    if (/\.md(?:#.*)?$/i.test(cleanUrl)) {
      return makeWikiLink(decodeURIComponent(cleanUrl), label);
    }

    const href = safeUrl(cleanUrl);
    if (!href) return escapeHtml(label);

    const isExternal = /^(https?:|mailto:|tel:)/i.test(href);
    const attrs = isExternal ? ' target="_blank" rel="noreferrer"' : "";
    return `<a href="${escapeAttribute(href)}"${attrs}>${escapeHtml(label)}</a>`;
  }

  function renderInline(markdown) {
    const placeholders = [];
    const store = (html) => {
      const token = `\u0000${placeholders.length}\u0000`;
      placeholders.push(html);
      return token;
    };

    let text = markdown;

    text = text.replace(/`([^`]+)`/g, (_, code) => store(`<code>${escapeHtml(code)}</code>`));

    text = text.replace(/!\[\[([^\]]+)\]\]/g, (_, rawTarget) => {
      const target = normalizeTarget(rawTarget);
      const alt = displayTarget(rawTarget);
      return store(`<img src="${escapeAttribute(target)}" alt="${escapeAttribute(alt)}" loading="lazy" />`);
    });

    text = text.replace(/\[\[([^\]|]+)(?:\|([^\]]+))?\]\]/g, (_, rawTarget, alias) => {
      return store(makeWikiLink(rawTarget, alias));
    });

    text = text.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, (_, alt, url) => {
      const src = safeUrl(url);
      if (!src) return escapeHtml(alt);
      return store(`<img src="${escapeAttribute(src)}" alt="${escapeAttribute(alt)}" loading="lazy" />`);
    });

    text = text.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_, label, url) => {
      return store(makeMarkdownLink(label, url));
    });

    text = escapeHtml(text);
    text = text.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
    text = text.replace(/\*([^*]+)\*/g, "<em>$1</em>");

    return text.replace(/\u0000(\d+)\u0000/g, (_, index) => placeholders[Number(index)] ?? "");
  }

  function isFactLine(line) {
    return line.match(/^#{1,6}\s+-\s*([^:]+):\s*(.*)$/);
  }

  function renderMarkdown(markdown) {
    const lines = markdown.replace(/\r\n/g, "\n").split("\n");
    const output = [];
    let index = 0;

    while (index < lines.length) {
      const line = lines[index];

      if (!line.trim()) {
        index += 1;
        continue;
      }

      const fact = isFactLine(line);
      if (fact) {
        output.push('<dl class="fact-grid">');
        while (index < lines.length) {
          const currentFact = isFactLine(lines[index]);
          if (!currentFact) break;
          output.push(`<dt>${renderInline(currentFact[1].trim())}</dt>`);
          output.push(`<dd>${renderInline(currentFact[2].trim())}</dd>`);
          index += 1;
        }
        output.push("</dl>");
        continue;
      }

      const heading = line.match(/^(#{1,6})\s+(.+)$/);
      if (heading) {
        const level = Math.min(6, heading[1].length + 1);
        output.push(`<h${level}>${renderInline(heading[2].trim())}</h${level}>`);
        index += 1;
        continue;
      }

      if (/^[-*+]\s+/.test(line)) {
        output.push("<ul>");
        while (index < lines.length && /^[-*+]\s+/.test(lines[index])) {
          output.push(`<li>${renderInline(lines[index].replace(/^[-*+]\s+/, ""))}</li>`);
          index += 1;
        }
        output.push("</ul>");
        continue;
      }

      if (/^\d+\.\s+/.test(line)) {
        output.push("<ol>");
        while (index < lines.length && /^\d+\.\s+/.test(lines[index])) {
          output.push(`<li>${renderInline(lines[index].replace(/^\d+\.\s+/, ""))}</li>`);
          index += 1;
        }
        output.push("</ol>");
        continue;
      }

      if (/^>\s?/.test(line)) {
        const quote = [];
        while (index < lines.length && /^>\s?/.test(lines[index])) {
          quote.push(lines[index].replace(/^>\s?/, ""));
          index += 1;
        }
        output.push(`<blockquote>${renderMarkdown(quote.join("\n"))}</blockquote>`);
        continue;
      }

      if (/^---+$/.test(line.trim())) {
        output.push("<hr />");
        index += 1;
        continue;
      }

      const paragraph = [];
      while (
        index < lines.length &&
        lines[index].trim() &&
        !isFactLine(lines[index]) &&
        !/^(#{1,6})\s+/.test(lines[index]) &&
        !/^[-*+]\s+/.test(lines[index]) &&
        !/^\d+\.\s+/.test(lines[index]) &&
        !/^>\s?/.test(lines[index])
      ) {
        paragraph.push(lines[index].trim());
        index += 1;
      }
      output.push(`<p>${renderInline(paragraph.join(" "))}</p>`);
    }

    return output.join("\n");
  }

  function pageHref(slug) {
    return `#/${encodeSlug(slug)}`;
  }

  function renderPageList(activeSlug, query = "") {
    const normalizedQuery = query.trim().toLowerCase();
    const filteredPages = pages.filter((page) => {
      if (!normalizedQuery) return true;
      return (
        page.title.toLowerCase().includes(normalizedQuery) ||
        page.markdown.toLowerCase().includes(normalizedQuery)
      );
    });

    pageList.innerHTML = filteredPages
      .map((page) => {
        const active = page.slug === activeSlug ? " is-active" : "";
        const words = page.wordCount ? `${page.wordCount}` : "0";
        return `<a class="page-link${active}" href="${pageHref(page.slug)}">
          <strong>${escapeHtml(page.title)}</strong>
          <span>${words}</span>
        </a>`;
      })
      .join("");
  }

  function renderCurrentPage() {
    const activeSlug = routeSlug();
    const page = pagesBySlug.get(activeSlug.toLowerCase()) || pages[0];
    if (!page) {
      note.innerHTML = '<div class="empty-note">Нет markdown-страниц.</div>';
      return;
    }

    if (window.location.hash !== pageHref(page.slug)) {
      history.replaceState(null, "", pageHref(page.slug));
    }

    document.title = `${page.title} - ${site.title}`;
    pageCount.textContent = pages.length === 1 ? "1 страница" : `${pages.length} страниц`;
    wordCount.textContent = `${pages.reduce((sum, item) => sum + item.wordCount, 0)} слов`;

    const body = page.markdown.trim()
      ? renderMarkdown(page.markdown)
      : '<div class="empty-note">Эта страница пока пуста.</div>';

    note.innerHTML = `
      <header class="note-header">
        <div class="note-kicker">
          <span>${escapeHtml(page.path)}</span>
          <span>${page.wordCount} слов</span>
        </div>
        <h1>${escapeHtml(page.title)}</h1>
      </header>
      <div class="note-body">${body}</div>
    `;

    renderPageList(page.slug, searchInput.value);
    renderNetwork(page);
  }

  function knownTargetPage(target) {
    return resolveTarget(target);
  }

  function collectGraph(activePage) {
    const nodes = new Map();
    const edges = [];

    pages.forEach((page) => {
      nodes.set(page.title, {
        id: page.title,
        title: page.title,
        page,
        missing: false,
      });
    });

    pages.forEach((page) => {
      page.links.forEach((target) => {
        const resolved = knownTargetPage(target);
        const id = resolved?.title || displayTarget(target);
        if (!nodes.has(id)) {
          nodes.set(id, {
            id,
            title: id,
            page: null,
            missing: true,
          });
        }
        edges.push({
          from: page.title,
          to: id,
          active: page.title === activePage.title || id === activePage.title,
        });
      });
    });

    return { nodes: [...nodes.values()], edges };
  }

  function polarPoint(center, radius, index, total) {
    const angle = -Math.PI / 2 + (Math.PI * 2 * index) / Math.max(1, total);
    return {
      x: center + Math.cos(angle) * radius,
      y: center + Math.sin(angle) * radius,
    };
  }

  function renderNetwork(activePage) {
    const { nodes, edges } = collectGraph(activePage);
    const size = 300;
    const center = size / 2;
    const knownNodes = nodes.filter((node) => !node.missing);
    const missingNodes = nodes.filter((node) => node.missing);
    const positions = new Map();

    knownNodes.forEach((node, index) => {
      positions.set(node.id, polarPoint(center, 90, index, knownNodes.length));
    });

    missingNodes.forEach((node, index) => {
      positions.set(node.id, polarPoint(center, 126, index, missingNodes.length || 1));
    });

    const edgeMarkup = edges
      .map((edge) => {
        const from = positions.get(edge.from);
        const to = positions.get(edge.to);
        if (!from || !to) return "";
        const active = edge.active ? ' style="stroke: var(--crimson); stroke-width: 2.2"' : "";
        return `<line class="graph-edge" x1="${from.x}" y1="${from.y}" x2="${to.x}" y2="${to.y}"${active}></line>`;
      })
      .join("");

    const nodeMarkup = nodes
      .map((node) => {
        const point = positions.get(node.id) || { x: center, y: center };
        const label = node.title.length > 18 ? `${node.title.slice(0, 17)}...` : node.title;
        const classes = [
          "graph-node",
          node.title === activePage.title ? "is-active" : "",
          node.missing ? "is-missing" : "",
        ]
          .filter(Boolean)
          .join(" ");
        const href = node.page ? pageHref(node.page.slug) : "";
        const clickable = node.page ? "true" : "false";
        return `<g class="${classes}" data-href="${escapeAttribute(href)}" data-clickable="${clickable}" transform="translate(${point.x} ${point.y})">
          <circle r="${node.title === activePage.title ? 8 : 6}"></circle>
          <text x="10" y="4">${escapeHtml(label)}</text>
        </g>`;
      })
      .join("");

    graph.setAttribute("viewBox", `0 0 ${size} ${size}`);
    graph.innerHTML = edgeMarkup + nodeMarkup;

    graph.querySelectorAll(".graph-node[data-clickable='true']").forEach((node) => {
      node.addEventListener("click", () => {
        const href = node.getAttribute("data-href");
        if (href) window.location.hash = href;
      });
    });

    const outbound = activePage.links.length;
    const inbound = pages.filter((page) =>
      page.links.some((target) => knownTargetPage(target)?.slug === activePage.slug),
    );
    linkCount.textContent = `${outbound} / ${inbound.length}`;

    backlinks.innerHTML = `
      <h3>Обратные ссылки</h3>
      ${
        inbound.length
          ? `<ul class="backlink-list">${inbound
              .map(
                (page) =>
                  `<li><a href="${pageHref(page.slug)}">${escapeHtml(page.title)}</a></li>`,
              )
              .join("")}</ul>`
          : '<div class="empty-note">Пока нет.</div>'
      }
    `;
  }

  searchInput.addEventListener("input", () => {
    renderPageList(routeSlug(), searchInput.value);
  });

  window.addEventListener("hashchange", renderCurrentPage);
  renderCurrentPage();
})();
