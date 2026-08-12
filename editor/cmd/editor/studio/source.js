(() => {
  "use strict";
  let port,
    photosReady,
    editor,
    base,
    latest,
    revision = 0,
    requested = false;
  const languages = ["ko", "en"];

  // A draft contains inert fragments and a baseline of the visible CV, never the data bundle.
  function fragment(html) {
    const t = document.createElement("template");
    t.innerHTML = html;
    for (const el of $$("*", t.content)) {
      if (
        !el.matches(
          "header,section,article,div,span,h1,h2,h3,h4,ol,ul,li,p,br,time,a,img,figure,figcaption,em,i,b,u,strong,s,strike,sub,sup,del,code,font,small,mark",
        )
      ) {
        el.remove();
        continue;
      }
      for (const attr of [...el.attributes]) {
        if (
          !/^(class|style|href|src|target|rel|alt|title|lang|hidden|dir|contenteditable|draggable|face|color|size|data-[\w-]+|aria-[\w-]+)$/.test(
            attr.name,
          )
        )
          el.removeAttribute(attr.name);
      }
      if (
        el.hasAttribute("href") &&
        !/^(https?:\/\/|mailto:|tel:)/i.test(el.getAttribute("href"))
      )
        el.removeAttribute("href");
      if (
        el.hasAttribute("src") &&
        !/^data:image\/(jpeg|png|webp|gif|avif|bmp);base64,/i.test(
          el.getAttribute("src"),
        )
      )
        el.removeAttribute("src");
    }
    return t;
  }

  async function render(source) {
    const data = await SiteData.loadAll(source.bundle);
    const settings = data.settings;
    const theme =
      settings.cv_color_mode === "monotone"
        ? "mono"
        : settings.color_theme === "institution"
          ? settings.institution_theme?.id
          : settings.color_theme;
    const doc = {
      lang: "ko",
      theme: theme || "sage",
      scale: "100",
      style: "",
      colors: { custom_themes: settings.custom_themes },
    };
    for (const lang of languages) {
      const t = fragment(renderStudioCV(data, lang, source));
      for (const node of t.content.children) {
        const key =
          node.classList[1] && node.matches(".cv-section")
            ? node.classList[1]
            : "header";
        node.dataset.origin = key;
        $$("article", node).forEach(
          (a, i) => (a.dataset.origin = key + "-" + i),
        );
      }
      doc[lang] = t.innerHTML;
    }
    return doc;
  }

  function unique(list, key) {
    const map = new Map();
    for (const el of list) {
      const value = key(el);
      if (value) map.set(value, map.has(value) ? null : el);
    }
    return map;
  }

  // Match original markup, never edited titles or list positions. Ambiguous matches use the new original.
  function mergeEntries(oldSection, editedSection, newSection) {
    const original = $$("article", oldSection);
    const incoming = $$("article", newSection);
    const origin = (node) => node.dataset.origin;
    const edits = unique($$("article", editedSection), origin);
    const markup = (node) => node.innerHTML;
    const identity = (node) => {
      const name = $("h3", node)?.textContent.trim();
      return (
        name && JSON.stringify([name, $("time", node)?.textContent.trim()])
      );
    };
    const before = unique(original, markup),
      after = unique(incoming, markup);
    const oldTitles = unique(original, identity),
      newTitles = unique(incoming, identity);
    for (const node of incoming) {
      const match = before.get(markup(node));
      if (match && after.get(markup(node))) {
        const edited = edits.get(origin(match));
        if (edited) node.innerHTML = edited.innerHTML;
        else if (!edits.has(origin(match))) node.remove();
        continue;
      }
      // If only the description changed, keep a photo group only on a unique title/date match.
      const title = identity(node),
        old = oldTitles.get(title);
      if (!old || !newTitles.get(title)) continue;
      const board = edits.get(origin(old))?.querySelector(".board");
      if (board)
        ($(".cv-entry-body", node) || node).append(board.cloneNode(true));
    }
  }

  function merge(lang, snapshot) {
    const old = fragment(base[lang]),
      edited = fragment(snapshot[lang]),
      next = fragment(latest[lang]);
    const remaining = new Map(
      [...next.content.children].map((node) => [node.dataset.origin, node]),
    );
    const originals = new Map(
      [...old.content.children].map((node) => [node.dataset.origin, node]),
    );
    const output = document.createElement("template");
    // Follow source section order when the user hasn't rearranged the draft.
    const untouchedOrder =
      JSON.stringify(
        [...edited.content.children].map((n) => n.dataset.origin),
      ) === JSON.stringify([...originals.keys()]);
    const incomingOrder = [...remaining.keys()];
    for (const node of [...edited.content.children]) {
      const key = node.dataset.origin;
      if (!key) {
        output.content.append(node);
        continue;
      }
      const prev = originals.get(key),
        fresh = remaining.get(key);
      if (!prev || !fresh) continue;
      remaining.delete(key);
      if (prev.innerHTML === fresh.innerHTML) output.content.append(node);
      else {
        mergeEntries(prev, node, fresh);
        output.content.append(fresh);
      }
    }
    for (const [key, node] of remaining)
      if (!originals.has(key)) output.content.append(node);
    if (untouchedOrder) {
      const byKey = new Map(
        [...output.content.children].map((n) => [n.dataset.origin, n]),
      );
      for (const key of incomingOrder)
        if (byKey.has(key)) output.content.append(byKey.get(key));
    }
    return output.innerHTML;
  }

  function colors() {
    id("studio-colors").textContent = JSON.stringify(base.colors).replaceAll(
      "<",
      "\\u003c",
    );
  }
  function changed() {
    return (
      languages.some((lang) => latest[lang] !== base[lang]) ||
      latest.theme !== base.theme ||
      JSON.stringify(latest.colors) !== JSON.stringify(base.colors)
    );
  }
  function offer() {
    id("update").hidden = !changed();
    if (!id("update").hidden) id("tools").scrollTop = 0;
  }
  function cache(current) {
    port.postMessage({
      type: "cache",
      draft: { version: 1, base, current },
      revision: ++revision,
    });
  }
  function update() {
    const snapshot = editor.snapshot();
    for (const lang of languages) snapshot[lang] = merge(lang, snapshot);
    if (snapshot.theme === base.theme) snapshot.theme = latest.theme;
    base = latest;
    colors();
    editor.begin(snapshot);
    offer();
    cache(snapshot);
  }
  function clear() {
    base = latest;
    colors();
    editor.begin(base);
    offer();
    port.postMessage({ type: "clear", revision: ++revision });
  }
  function error(message) {
    id("status").textContent = "확인 필요";
    id("msg").textContent = message;
    if (!editor) p.textContent = message;
  }
  async function receive({ data }) {
    if (data.type === "photos") {
      photosReady?.(data);
      photosReady = null;
      return;
    }
    if (data.type === "source") {
      latest = await render(data.source);
      if (requested) {
        requested = false;
        if (!changed()) id("status").textContent = "원본 변경 없음";
      }
      if (editor) offer();
    }
    if (data.type === "saved" && data.revision === revision)
      id("status").textContent = data.cleared ? "원본" : "임시 저장됨";
    if (data.type === "exported")
      id("status").textContent = data.saved ? "내보내기 완료" : "내보내기 취소";
    if (data.type === "error") error(data.message);
  }

  addEventListener("message", async (event) => {
    if (port || event.source !== parent || event.data?.type !== "studio")
      return;
    port = event.ports[0];
    port.onmessage = (event) => receive(event).catch((e) => error(e.message));
    try {
      const source = event.data.source;
      latest = await render(source);
      let current = latest,
        invalid = false;
      base = latest;
      if (source.draft) {
        try {
          const draft = JSON.parse(source.draft);
          if (
            draft.version !== 1 ||
            !languages.includes(draft.current.lang) ||
            !languages.every(
              (lang) =>
                typeof draft.base[lang] === "string" &&
                typeof draft.current[lang] === "string",
            ) ||
            !(draft.current.scale >= 55 && draft.current.scale <= 130)
          )
            throw new Error();
          for (const lang of languages)
            draft.current[lang] = fragment(draft.current[lang]).innerHTML;
          current = draft.current;
          base = draft.base;
          id("status").textContent = "편집본 복원됨";
        } catch {
          invalid = true;
        }
      }
      colors();
      editor = startEditing({
        current,
        cache,
        pickPhotos: (multiple) =>
          new Promise((resolve) => {
            photosReady = resolve;
            port.postMessage({ type: "pickPhotos", multiple });
          }),
        export: (html) => port.postMessage({ type: "export", html }),
        print: (html) => port.postMessage({ type: "print", html }),
      });
      id("accept").onclick = update;
      id("keep").onclick = () => (id("update").hidden = true);
      id("check").onclick = () => {
        requested = true;
        port.postMessage({ type: "check" });
      };
      id("reset").onclick = () =>
        ask("사진과 편집 내용을 모두 지우고 저장된 CV로 돌아갈까요?", clear);
      offer();
      if (invalid)
        error(
          "캐시를 복원하지 못해 원본을 열었습니다. 편집하면 기존 캐시가 교체됩니다.",
        );
    } catch (e) {
      error(e.message);
    }
  });
})();
