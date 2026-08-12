function alignHeader(header) {
  if (!header) return;
  const photo = $(".cv-portrait", header);
  const copy = $(".cv-identity-copy", header);
  const identity = $(".cv-identity", header);
  if (!copy || !identity || identity.getBoundingClientRect().width <= 0) return;
  const contact = $(".cv-contact", header);
  const name = $("h1", copy);
  const lastLine = $(".cv-subtitle > span:last-child", copy) || name;
  const context = document.createElement("canvas").getContext("2d");
  const textBounds = (element) => {
    const style = getComputedStyle(element);
    context.font = `${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
    const metrics = context.measureText(element.textContent);
    // Replacing text can remove just the trailing baseline marker. Never
    // measure the bottom of a wrapped address from its first line.
    const first = element.firstChild;
    const last = element.lastChild;
    const box = element.getBoundingClientRect();
    return {
      top: first?.classList?.contains("cv-text-baseline")
        ? first.getBoundingClientRect().top - metrics.actualBoundingBoxAscent
        : box.top,
      bottom: last !== first && last?.classList?.contains("cv-text-baseline")
        ? last.getBoundingClientRect().top + metrics.actualBoundingBoxDescent
        : box.bottom,
    };
  };
  copy.style.removeProperty("height");
  copy.style.removeProperty("margin-top");
  contact?.style.removeProperty("min-height");
  const columns = getComputedStyle(header).gridTemplateColumns.split(/\s+/);
  const contactBounds = () => {
    const first = $(".cv-contact-link:first-child", contact);
    const last = $(".cv-contact-link:last-child", contact);
    return {
      top: Math.min(
        textBounds($(".cv-contact-text", first)).top,
        $(".cv-contact-icon", first).getBoundingClientRect().top,
      ),
      bottom: Math.max(
        textBounds($(".cv-contact-text", last)).bottom,
        $(".cv-contact-icon", last).getBoundingClientRect().bottom,
      ),
    };
  };
  const trimBannerLeading = () => {
    if (
      !header.matches(
        '[data-institution-brand][data-cv-color-mode="color"] .cv-print-page > .cv-paper-header',
      )
    )
      return;
    // Measure the banner padding from visible ink and the portrait, excluding line-box whitespace.
    const row = identity.getBoundingClientRect();
    const bounds = [
      { top: textBounds(name).top, bottom: textBounds(lastLine).bottom },
    ];
    if (photo && !photo.hidden) bounds.push(photo.getBoundingClientRect());
    if (contact) bounds.push(contactBounds());
    const top = Math.min(...bounds.map((item) => item.top));
    const bottom = Math.max(...bounds.map((item) => item.bottom));
    header.style.gridTemplateRows = `${bottom - top}px`;
    for (const column of header.children)
      column.style.marginTop = `${row.top - top}px`;
  };
  if (!contact || columns.length === 1 || getComputedStyle(contact).alignContent === "start") {
    // Keep short contact lists together at the top, with their natural row gap.
    if (contact && columns.length > 1)
      copy.style.marginTop = `${contactBounds().top - textBounds(name).top}px`;
    // Increasing the portrait width can wrap the affiliation onto another line.
    for (let pass = 0; pass < 8; pass += 1) {
      const top = textBounds(name).top;
      const bottom = textBounds(lastLine).bottom;
      window.SiteCVPrint.sizePortrait(photo, identity, top, bottom);
      if (Math.abs(textBounds(lastLine).bottom - bottom) < 0.5) break;
    }
    if (!contact || columns.length > 1) trimBannerLeading();
    return;
  }
  // Reserve enough room for unchanged text sizes when contacts are short.
  for (let pass = 0; pass < 8; pass += 1) {
    const bounds = contactBounds();
    window.SiteCVPrint.sizePortrait(photo, identity, bounds.top, bounds.bottom);
    const minimum = textBounds(lastLine).bottom - textBounds(name).top;
    if (minimum <= bounds.bottom - bounds.top + 0.5) break;
    const rect = contact.getBoundingClientRect();
    const leading = bounds.top - rect.top;
    const trailing = rect.bottom - bounds.bottom;
    contact.style.minHeight = `${minimum + leading + trailing}px`;
  }
  const bounds = contactBounds();
  window.SiteCVPrint.sizePortrait(photo, identity, bounds.top, bounds.bottom);
  const rect = copy.getBoundingClientRect();
  const leading = textBounds(name).top - rect.top;
  const trailing = rect.bottom - textBounds(lastLine).bottom;
  copy.style.height = `${Math.max(rect.height, bounds.bottom - bounds.top + leading + trailing)}px`;
  copy.style.marginTop = `${bounds.top - identity.getBoundingClientRect().top - leading}px`;
  trimBannerLeading();
}

const $ = (s, r = document) => r.querySelector(s),
  $$ = (s, r = document) => [...r.querySelectorAll(s)],
  id = (x) => document.getElementById(x),
  p = id("cv-paper"),
  root = document.documentElement,
  cfg = root.dataset;
let preview = false;
function align() {
  try {
    alignHeader($(".cv-paper-header", p));
  } catch {}
}
function alignEditedHeader(header) {
  const pages = header.closest(".cv-print-pages");
  if (!pages) return align();
  // Measure in the same coordinates as pagination, without replacing the
  // editable nodes or moving the caret during composition.
  const zoom = pages.style.zoom;
  pages.style.zoom = "1";
  try {
    header.style.removeProperty("grid-template-rows");
    for (const column of header.children) column.style.removeProperty("margin-top");
    alignHeader(header);
    if (header.classList.contains("cv-header-stacked")) {
      const photo = $(".cv-portrait", header);
      if (photo) photo.parentElement.style.marginTop = `-${photo.style.marginTop}`;
    }
  } finally {
    pages.style.zoom = zoom;
  }
}
function show(l) {
  SiteCVPrint.clear(p);
  root.lang = cfg.lang = l;
  p.innerHTML = id(l).innerHTML;
  const inst = InstitutionThemes.find((i) => i.id === cfg.themeId);
  cfg.cvColorMode = cfg.themeId === "mono" ? "monotone" : "color";
  const colors = JSON.parse(id("studio-colors").textContent);
  SiteThemes.applyWebsite(
    inst
      ? { color_theme: "institution", institution_theme: inst }
      : {
          ...colors,
          color_theme: cfg.themeId === "mono" ? "slate" : cfg.themeId,
        },
  );
  for (const im of $$("img", p))
    im.onload = () => {
      if (!preview) align();
    };
  align();
  if (preview) paginate();
}
function paginate() {
  SiteCVPrint.clear(p);
  const z = cfg.scale / 100;
  p.style.setProperty("--ratio", z);
  p.style.setProperty("--cv-print-content-width", 182 / z + "mm");
  p.style.setProperty("--cv-print-content-height", 270 / z + 1 + "mm");
  window.markSource?.();
  SiteCVPrint.prepare(p, cfg.lang === "ko" ? "(계속)" : "(Cont'd)", (h) => {
    try {
      alignHeader(h);
    } catch {}
  });
  const pages = $$(".cv-print-page", p);
  pages.forEach((e, i) => (e.dataset.page = i + 1 + " / " + pages.length));
  if (preview) window.bindPages?.();
  if (id("count"))
    id("count").textContent = pages.length
      ? pages.length + "쪽"
      : "분할 실패 · 배율을 낮추세요";
}
function media(on) {
  for (const sheet of $$("style.native"))
    for (const rule of sheet.sheet.cssRules) {
      if (!(rule instanceof CSSMediaRule)) continue;
      const q = rule.orig || rule.media.mediaText;
      if (["print", "screen", "(max-width: 620px)"].includes(q)) {
        rule.orig = q;
        rule.media.mediaText = on ? (q === "print" ? "all" : "not all") : q;
      }
    }
}
addEventListener("beforeprint", () => {
  if (preview) window.flushPages?.();
  paginate();
});
addEventListener("afterprint", () => {
  if (!preview) {
    SiteCVPrint.clear(p);
    align();
  }
});
if (!id("tools")) {
  show(cfg.lang);
  if (cfg.printOnly === "true") {
    window.addEventListener("load", async () => {
      await document.fonts.ready;
      window.print();
    }, { once: true });
  }
}
function ask(text, action, initialFocus = "cancel") {
  const dialog = id("ask");
  $("div", dialog).textContent = text;
  dialog.returnValue = "";
  for (const button of $$("button", dialog)) {
    button.autofocus = button.value === initialFocus;
    button.onclick = (event) => {
      event.preventDefault();
      dialog.close(button.value);
    };
  }
  dialog.onclose = () => {
    if (dialog.returnValue === "ok") action();
  };
  dialog.showModal();
}
