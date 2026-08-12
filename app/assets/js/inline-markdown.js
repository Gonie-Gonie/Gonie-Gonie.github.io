(function (root, factory) {
  "use strict";
  const render = factory();
  if (typeof module === "object" && module.exports) module.exports = render;
  else root.inlineMarkdown = render;
}(typeof window !== "undefined" ? window : globalThis, function () {
  "use strict";

  const entities = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#039;" };
  const escape = (text) => text.replace(/[&<>"']/g, (char) => entities[char]);

  function webURL(value) {
    if (!/^https?:\/\//i.test(value) || /[\u0000-\u0020\u007f\\]/.test(value)) return "";
    try {
      return new URL(value).href;
    } catch {
      return "";
    }
  }

  // Match code and link destinations as units so their punctuation stays literal.
  const tokens = new RegExp([
    /\\(?<escaped>\*{1,3}|_{1,3}|\+\+|~~|[\\[\]+~^`])/.source,
    /(?<!`)`(?<code>[^`\r\n]+)`(?!`)/.source,
    /!?\[(?<label>[^\[\]\r\n]*)\]\((?<url>(?:[^\s()<>]|\([^\s()<>]*\))+)\)/.source,
    /~~|\+\+|\*{1,3}|_{1,3}/.source,
    /~(?<sub>[^\s~]+)~|\^(?<sup>[^\s^]+)\^/.source
  ].join("|"), "g");
  const tags = { "*": "em", "_": "em", "**": "strong", "__": "strong", "++": "u", "~~": "del" };

  function render(value, { bold = false, preview = false, links = true } = {}) {
    const source = String(value ?? "");
    if (source.startsWith("\\raw ")) {
      const text = source.slice(5);
      return { text, html: '<span class="inline-raw">' + escape(text) + '</span>' };
    }
    const parts = [];
    const stack = [];
    const literal = (text) => {
      if (text) parts.push({ text, html: escape(text) });
    };

    function delimiter(token, before, after) {
      const open = stack.at(-1);
      if (token.startsWith("_") && /[a-z0-9]/i.test(before) && /[a-z0-9]/i.test(after)) {
        literal(token);
        return;
      }
      // In a closing *** run, close the innermost span first.
      if (open && token.startsWith(open.marker) && /\S/.test(before)) {
        stack.pop();
        const tag = open.tag;
        parts[open.index] = { text: "", html: tag ? "<" + tag + ">" : "" };
        parts.push({ text: "", html: tag ? "</" + tag + ">" : "" });
        const rest = token.slice(open.marker.length);
        if (rest) delimiter(rest, before, after);
        return;
      }
      if (!/\S/.test(after) || stack.length >= 16) {
        literal(token);
        return;
      }
      if (token === "***" || token === "___") {
        delimiter(token.slice(0, 2), before, after);
        delimiter(token[2], before, after);
        return;
      }
      const tag = bold && tags[token] === "strong" ? "" : tags[token];
      stack.push({ marker: token, index: parts.length, tag });
      literal(token); // Unmatched openers stay visible.
    }

    let cursor = 0;
    for (const match of source.matchAll(tokens)) {
      const token = match[0];
      const { escaped, code, label, url, sub, sup } = match.groups;
      literal(source.slice(cursor, match.index));
      cursor = match.index + token.length;
      if (escaped) {
        literal(escaped);
      } else if (code || sub || sup) {
        const tag = code ? "code" : sub ? "sub" : "sup";
        const text = code || sub || sup;
        parts.push({ text, html: `<${tag}>${escape(text)}</${tag}>` });
      } else if (url) {
        const href = links && !token.startsWith("!") && webURL(url);
        if (!href) {
          literal(token);
          continue;
        }
        const content = label?.trim()
          ? render(label, { bold, preview, links: false })
          : { text: url, html: escape(url) };
        // The desktop preview must never navigate away from unsaved changes.
        const html = preview
          ? '<span class="cv-preview-link">' + content.html + '</span>'
          : '<a class="inline-link" href="' + escape(href) + '" target="_blank" rel="noopener noreferrer">' + content.html + '</a>';
        parts.push({ text: content.text, html });
      } else {
        delimiter(token, source[match.index - 1] || "", source[cursor] || "");
      }
    }
    literal(source.slice(cursor));
    return {
      html: parts.map((part) => part.html).join(""),
      text: parts.map((part) => part.text).join("")
    };
  }

  return render;
}));
