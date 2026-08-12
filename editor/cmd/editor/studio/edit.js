function startEditing(session) {
  const tools = id("tools"),
    msg = (t) => {
      clearTimeout(messageTimer);
      id("msg").textContent = t;
      if (t)
        messageTimer = setTimeout(() => (id("msg").textContent = ""), 3500);
    },
    click = (i, f) => (id(i).onclick = f);
  const group =
      ".cv-publication-group,.cv-teaching-group,.cv-academic-activity-group,.cv-patent-group",
    unit = "figure.added,article:not(#cv-paper)," + group + ",.cv-section",
    detail =
      ".cv-contact-link,.cv-subtitle > span,.cv-detail-list > li,.cv-entry > p,.cv-entry-body > p",
    selectable = unit + "," + detail;
  let messageTimer,
    picked,
    items = [],
    anchor,
    rng,
    historyList = [],
    idx = -1,
    last = 0;

  function cleanMarks() {
    for (const n of $$("[data-picked],[data-drop]", p)) {
      delete n.dataset.picked;
      delete n.dataset.drop;
    }
  }
  let pics = [],
    skipClick = false,
    linked = [],
    changed = new Set();
  const boardOf = (a) => $(".board", a),
    rect = (n) => n.getBoundingClientRect(),
    clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const float = document.createElement("div");
  float.id = "floaters";
  float.innerHTML =
    '<button id="grip" hidden title="항목 이동">⠿</button><button id="photo" type="button" hidden></button><div id="box" hidden></div><i id="gx" hidden></i><i id="gy" hidden></i>';
  float.append(id("selectionTools").content.cloneNode(true));
  document.body.append(float);
  const itemBar = id("itemBar"),
    photoBar = id("photoBar"),
    textBar = id("textBar");
  id("font").innerHTML = $("select", id("roleRow").content).innerHTML;
  id("font").options[0].text = "글꼴";
  function itemLabel(n) {
    if (n.matches(".cv-contact-link")) return "연락처";
    if (n.matches(".cv-affiliation-name")) return "소속";
    if (n.matches(".cv-profile-title")) return "직함";
    if (n.matches("li")) return "설명";
    if (n.matches(detail)) return "세부 항목";
    if (n.matches(".cv-section")) return "대분류";
    if (n.matches(group)) return "소분류";
    return "항목";
  }
  // A single source item may occupy multiple pages in the A4 view.
  function parts(n) {
    const key = n.dataset.studioUnit;
    return preview && key != null
      ? $$('.cv-print-pages [data-studio-unit="' + key + '"]', p)
      : [n];
  }
  function toggleItem(n) {
    const pieces = parts(n);
    const selected = items.some((item) => pieces.includes(item));
    items = items.filter((item) =>
      parts(item).every((old) =>
        pieces.every((part) => !old.contains(part) && !part.contains(old)),
      ),
    );
    if (!selected) items.push(n);
    anchor = items.at(-1);
    return anchor;
  }
  function select(n, more = false) {
    if (
      n?.matches("figure") &&
      preview &&
      !n.closest("article")?.isContentEditable
    )
      n = null;
    cleanMarks();
    picked = n === p ? null : n;
    const fig = picked?.matches("figure.added");
    if (fig && more && pics[0]?.parentNode === n.parentNode) {
      pics = pics.includes(n) ? pics.filter((f) => f !== n) : [...pics, n];
      picked = pics.at(-1);
    } else pics = fig ? [n] : [];
    if (!picked || fig) items = [];
    else if (more) picked = toggleItem(picked);
    else items = [picked];
    for (let m of $$("[data-multi]", p)) delete m.dataset.multi;
    for (const m of pics)
      m.dataset.multi = pics.length === 1 ? "single" : "group";
    photoPanel();
    if (items.length) {
      for (const item of items)
        for (const part of parts(item)) part.dataset.picked = "";
      const level = id("level");
      const line = anchor?.closest(detail);
      level.options[3].hidden = !line;
      level.options[3].text = line ? itemLabel(line) : "세부 항목";
      level.value = picked.matches(detail)
        ? "detail"
        : picked.matches(".cv-section")
          ? "section"
          : picked.matches(group)
            ? "group"
            : "auto";
      level.options[0].disabled = !anchor?.closest("article:not(#cv-paper)");
      level.options[1].disabled = !anchor?.closest(group);
      level.options[2].disabled = !anchor?.closest(".cv-section");
      id("up").disabled = !picked.previousElementSibling?.matches(unit);
      id("down").disabled = !picked.nextElementSibling?.matches(unit);
    }
    for (const k of ["lineUp", "equalRow"]) id(k).disabled = pics.length < 2;
    if (pics.length) syncPhoto();
    handles();
    msg("");
  }
  function handles() {
    queueBars();
    const g = id("grip"),
      addPhoto = id("photo"),
      box = id("box");
    g.hidden = addPhoto.hidden = box.hidden = true;
    if (dragging || !picked || !p.contains(picked)) return;
    if (!pics.length) {
      if (items.length > 1 || picked.matches(detail)) return;
      const r = rect(picked),
        left = Math.max(276, r.left - 29) + "px";
      if (picked.matches("article") && (!preview || picked.isContentEditable)) {
        addPhoto.hidden = false;
        addPhoto.style.left = left;
        addPhoto.style.top = r.top + (preview ? 0 : 34) + "px";
      }
      if (preview) return;
      hovered = picked;
      g.hidden = false;
      g.style.left = left;
      g.style.top = r.top + "px";
      return;
    }
    const f = picked,
      frame = $(".frame", f),
      b = rect(frame),
      z = preview ? cfg.scale / 100 : 1;
    box.hidden = false;
    Object.assign(box.style, {
      width: frame.offsetWidth * z + "px",
      height: frame.offsetHeight * z + "px",
      left: b.left + (b.width - frame.offsetWidth * z) / 2 + "px",
      top: b.top + (b.height - frame.offsetHeight * z) / 2 + "px",
      transform:
        "rotate(" + (f.style.getPropertyValue("--angle") || "0deg") + ")",
    });
  }
  addEventListener("scroll", handles);
  addEventListener("resize", handles);
  window.markSource = () => {
    linked = [];
    changed.clear();
    if (preview)
      $$(selectable, p).forEach((node, i) => (node.dataset.studioUnit = i));
    for (const n of $$(
      ".cv-section article,.cv-paper-header h1,.cv-subtitle>span,.cv-contact-text,.cv-section>h2,.cv-section-content>section>h3",
      p,
    ))
      n.dataset.key = linked.push(n) - 1;
  };
  window.bindPages = () => {
    const copies = {};
    for (const n of $$(".cv-print-pages article[data-key]", p))
      copies[n.dataset.key] = (copies[n.dataset.key] || 0) + 1;
    for (const n of $$(".cv-print-pages [data-key]", p)) {
      if (n.closest(".cv-section-continuation") && n.matches("h2")) continue;
      if (n.matches("article") && copies[n.dataset.key] > 1) {
        for (let c of $$("figcaption", n)) c.contentEditable = "false";
        continue;
      }
      n.contentEditable = "true";
    }
  };
  function touch(n) {
    const a = n?.closest("[data-key]");
    if (preview && a?.isContentEditable) changed.add(a);
  }
  window.flushPages = () => {
    for (const n of changed) {
      const src = linked[n.dataset.key];
      if (!src || !n.isConnected) continue;
      const copy = n.cloneNode(true);
      for (let num of $$(".cv-publication-number", copy)) num.textContent = "";
      for (let m of $$("[data-multi]", copy)) delete m.dataset.multi;
      src.innerHTML = copy.innerHTML;
    }
  };
  function reflow() {
    if (!preview) return;
    flushPages();
    select(null);
    rng = anchor = null;
    paginate();
  }
  click("refresh", reflow);
  p.addEventListener("input", (e) => touch(e.target), true);
  p.addEventListener("mouseup", () => {
    const s = getSelection();
    if (s.rangeCount && !s.isCollapsed && p.contains(s.anchorNode)) {
      let n =
        s.anchorNode.nodeType === 1 ? s.anchorNode : s.anchorNode.parentElement;
      id("size").value =
        Math.round(parseFloat(getComputedStyle(n).fontSize) * 7.5) / 10;
    }
  });
  function choose(n, more = false) {
    anchor = n;
    select(n?.closest(selectable), more);
  }
  id("level").onchange = (e) => {
    const selector = {
      auto: "article:not(#cv-paper)",
      group,
      section: ".cv-section",
      detail,
    };
    select(anchor?.closest(selector[e.target.value]));
  };
  function commit() {
    if (preview) flushPages();
    const c = p.cloneNode(true);
    for (const n of $$("[data-picked],[data-drop],.cv-print-pages", c)) {
      if (n.matches(".cv-print-pages")) n.remove();
      else {
        delete n.dataset.picked;
        delete n.dataset.drop;
      }
    }
    for (let n of $$("[data-multi],[data-key],[data-studio-unit]", c)) {
      delete n.dataset.multi;
      delete n.dataset.key;
      delete n.dataset.studioUnit;
    }
    id(cfg.lang).innerHTML = c.innerHTML;
  }
  function snapshot() {
    commit();
    return {
      style: root.style.cssText,
      ko: id("ko").innerHTML,
      en: id("en").innerHTML,
      lang: cfg.lang,
      scale: cfg.scale,
      theme: cfg.themeId,
      palettes,
    };
  }
  function sync() {
    syncBatch();
    syncPalette();
    syncRole();
    id("theme").value = cfg.themeId;
    for (const button of $$("#lang button"))
      button.setAttribute(
        "aria-pressed",
        String(button.dataset.lang === cfg.lang),
      );
    id("scale").value = id("slider").value = cfg.scale;
  }
  function restore(s) {
    for (let l of ["ko", "en"]) id(l).innerHTML = s[l];
    root.style.cssText = s.style || "";
    applyRoleStyles();
    cfg.themeId = s.theme;
    palettes = s.palettes || {};
    cfg.scale = s.scale;
    select(null);
    anchor = rng = null;
    show(s.lang);
    sync();
  }
  function syncHistory() {
    id("undo").disabled = idx <= 0;
    id("redo").disabled = idx >= historyList.length - 1;
  }
  function draft() {
    syncHistory();
    id("status").textContent = "수정 중";
    session.cache(historyList[idx]);
  }
  function record(merge = false) {
    const s = snapshot(),
      now = Date.now();
    historyList.splice(idx + 1);
    if (merge && now - last < 700 && idx > 0) historyList[idx] = s;
    else {
      historyList.push(s);
      // Bound the undo buffer even when many embedded photos are present.
      const limit = Math.max(
        2,
        Math.min(24, Math.floor(48000000 / (s.ko.length + s.en.length))),
      );
      if (historyList.length > limit)
        historyList.splice(0, historyList.length - limit);
      idx = historyList.length - 1;
    }
    last = merge ? now : 0;
    draft();
  }
  function undo(step) {
    if (historyList[idx + step]) {
      restore(historyList[(idx += step)]);
      last = 0;
      draft();
    }
  }
  click("undo", () => undo(-1));
  click("redo", () => undo(1));

  function readerHTML(printOnly = false) {
    commit();
    const d = root.cloneNode(true);
    d.querySelector("main").firstElementChild.replaceChildren();
    d.querySelector("#cv-paper").removeAttribute("contenteditable");
    d.querySelector("body").classList.remove("view");
    for (const el of $$("[data-studio-init],#floaters,#ask,#tools,#editing", d))
      el.remove();
    for (const lang of ["ko", "en"]) {
      const contents = d.querySelector("#" + lang).content;
      if (printOnly && lang !== cfg.lang) {
        contents.replaceChildren();
        continue;
      }
      for (const node of $$(
        "[contenteditable],[data-origin],[data-free-resize]",
        contents,
      )) {
        node.removeAttribute("contenteditable");
        node.removeAttribute("data-origin");
        node.removeAttribute("data-free-resize");
        if (node.matches("figcaption")) {
          node.removeAttribute("role");
          node.removeAttribute("aria-label");
        }
      }
    }
    d.querySelector("#reader").hidden = false;
    d.querySelector("title").textContent = "CV";
    if (printOnly) {
      d.dataset.printOnly = "true";
      for (const button of $$("#reader button:not(:last-child)", d)) button.remove();
    }
    return "<!doctype html>" + d.outerHTML;
  }
  click("clean", () => session.export(readerHTML()));
  click("pdf", () => session.print(readerHTML(true)));
  function populateThemes() {
    const themes = id("theme");
    themes.replaceChildren();
    const colors = JSON.parse(id("studio-colors").textContent);
    for (const i of [...SiteThemes.presets, { id: "mono", name: "흑백" }])
      themes.add(new Option(i.name || i.label, i.id));
    for (const key of SiteThemes.customIDs)
      if (colors.custom_themes?.[key])
        themes.add(new Option(SiteThemes.resolve(colors, key).label, key));
    const institutions = document.createElement("optgroup");
    institutions.label = "기관별 테마";
    for (const i of [...InstitutionThemes].sort((a, b) =>
      a.name.localeCompare(b.name, "ko"),
    ))
      institutions.append(new Option(i.name, i.id));
    themes.append(institutions);
  }
  function reload(l) {
    commit();
    select(null);
    anchor = rng = null;
    show(l);
    sync();
    record();
  }
  for (const button of $$("#lang button"))
    button.onclick = () => {
      if (cfg.lang !== button.dataset.lang) reload(button.dataset.lang);
    };
  id("theme").onchange = (e) => {
    cfg.themeId = e.target.value;
    reload(cfg.lang);
  };
  // Drafts remember edits per theme. Only the active colors on <body> travel
  // with the reader, including when it reapplies the root theme on KR/EN changes.
  let palettes = {};
  const themeFields = {
    brand: "배너·배지",
    "on-brand": "배너·배지 글자",
    "brand-secondary": "배너 밑줄",
    accent: "강조색",
    "on-accent": "배지 글자",
    "accent-strong": "소분류",
    ink: "기본 글자",
    "ink-soft": "설명",
    "ink-faint": "날짜·번호",
    line: "구분선",
    "line-strong": "인용선",
    surface: "용지 배경",
  };
  const colorRows = new Map();
  const isHex = (value) => /^#[0-9a-f]{6}$/i.test(value);
  function buildPalette() {
    for (const [key, label] of Object.entries(themeFields)) {
      const row = id("colorRow").content.firstElementChild.cloneNode(true);
      const [swatch, hex] = $$("input", row);
      const reset = $("button", row);
      swatch.id = "palette-" + key;
      $("label", row).htmlFor = swatch.id;
      $("label", row).textContent = label;
      hint(swatch, label);
      hint(hex, label + " · HEX");
      hint(reset, label + " 복원");
      reset.innerHTML = icon("resetPic");
      reset.onclick = () => changePalette(key);
      swatch.oninput = () => {
        hex.value = swatch.value;
        document.body.style.setProperty("--" + key, swatch.value);
      };
      swatch.onchange = () => changePalette(key, swatch.value);
      hex.oninput = () => {
        hex.setAttribute("aria-invalid", !/^#?[0-9a-f]{6}$/i.test(hex.value));
      };
      hex.onkeydown = (e) => {
        if (e.key === "Escape") hex.value = swatch.value;
        if (e.key === "Enter" || e.key === "Escape") hex.blur();
      };
      hex.onchange = () => {
        const value = "#" + hex.value.replace(/^#/, "").toLowerCase();
        if (isHex(value)) changePalette(key, value);
        else syncPalette();
      };
      colorRows.set(key, { row, swatch, hex, reset });
      id("colorRows").append(row);
    }
  }
  function syncPalette() {
    const branded = root.hasAttribute("data-institution-brand");
    const saved = palettes[cfg.themeId] || {};
    const style = document.body.style;
    for (const key of colorRows.keys()) style.removeProperty("--" + key);
    const defaults = getComputedStyle(document.body);
    for (const [key, field] of colorRows) {
      field.row.hidden = key.includes("brand") ? !branded : branded && key === "on-accent";
      if (field.row.hidden) continue;
      field.base = defaults.getPropertyValue("--" + key).trim().toLowerCase();
      const value = isHex(saved[key]) ? saved[key] : field.base;
      field.swatch.value = field.hex.value = value;
      field.hex.removeAttribute("aria-invalid");
      field.reset.disabled = value === field.base;
    }
    for (const [key, field] of colorRows)
      if (!field.row.hidden && !field.reset.disabled)
        style.setProperty("--" + key, field.swatch.value);
    id("resetColors").disabled = !$("#colorRows .line:not([hidden]) button:enabled");
  }
  function changePalette(key, value) {
    const theme = cfg.themeId;
    const colors = key ? { ...palettes[theme] } : {};
    if (key && value && value !== colorRows.get(key).base) colors[key] = value;
    else if (key) delete colors[key];
    palettes = { ...palettes };
    if (Object.keys(colors).length) palettes[theme] = colors;
    else delete palettes[theme];
    syncPalette();
    syncRole();
    record();
  }
  click("palette", () => {
    const panel = id("themeColors");
    panel.hidden = !panel.hidden;
    id("palette").setAttribute("aria-expanded", !panel.hidden);
  });
  click("resetColors", () => changePalette());
  function toggle() {
    const pos =
      scrollY /
      Math.max(1, document.documentElement.scrollHeight - innerHeight);
    commit();
    select(null);
    anchor = rng = null;
    preview = !preview;
    media(preview);
    document.body.classList.toggle("view", preview);
    p.contentEditable = String(!preview);
    id("pages").hidden = !preview;
    id("view").setAttribute("aria-pressed", String(preview));
    if (preview) {
      paginate();
    } else {
      SiteCVPrint.clear(p);
      id("count").textContent = "";
      align();
    }
    syncRole();
    scrollTo(0, pos * (document.documentElement.scrollHeight - innerHeight));
  }
  click("view", toggle);
  let raf;
  for (let k of ["slider", "scale"])
    id(k).oninput = (e) => {
      let v = +e.target.value;
      if (v < 55 || v > 130) return;
      cfg.scale = v;
      id(k === "slider" ? "scale" : "slider").value = v;
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(() => {
        if (!preview) toggle();
        else reflow();
        record(true);
      });
    };
  id("scale").onchange = sync;
  p.spellcheck = false;
  p.contentEditable = "true";
  p.oninput = (e) => {
    const caption = e.target.closest("figcaption");
    if (caption && !e.isComposing && caption.innerHTML === "<br>")
      caption.replaceChildren();
    touch(e.target);
    const cursor = getSelection().anchorNode;
    const header = e.target.closest(".cv-paper-header") ||
      cursor?.parentElement?.closest(".cv-paper-header");
    if (header && p.contains(header)) alignEditedHeader(header);
    if (pics.length) syncPhoto();
    record(true);
    requestAnimationFrame(handles);
  };
  p.onpaste = (e) => {
    e.preventDefault();
    const photos = [...e.clipboardData.files].filter((file) =>
      file.type.startsWith("image/"),
    );
    if (photos.length) {
      insertPhotos(photos);
      return;
    }
    document.execCommand(
      "insertText",
      false,
      e.clipboardData.getData("text/plain"),
    );
  };
  p.ondragover = (e) => e.preventDefault();
  p.ondrop = (e) => {
    e.preventDefault();
    const files = [...e.dataTransfer.files].filter((f) =>
      f.type.startsWith("image/"),
    );
    if (!files.length) return;
    choose(e.target);
    insertPhotos(files);
  };
  p.onclick = (e) => {
    e.preventDefault();
    if (skipClick) {
      skipClick = false;
      return;
    }
    if (e.target.closest("figure.added img, figure.added figcaption")) return;
    const more = e.ctrlKey || e.metaKey;
    if (more) getSelection().removeAllRanges();
    choose(e.target, more);
  };
  document.addEventListener("selectionchange", () => {
    const s = getSelection();
    if (s.rangeCount && p.contains(s.anchorNode) && p.contains(s.focusNode))
      rng = s.getRangeAt(0).cloneRange();
  });
  function format(cmd, value) {
    const input = document.activeElement;
    if (!rng || rng.collapsed)
      return msg("변경할 글자를 먼저 드래그해 선택하세요.");
    const s = getSelection();
    s.removeAllRanges();
    s.addRange(rng);
    document.execCommand("styleWithCSS", false, true);
    if (cmd === "size") {
      document.execCommand("styleWithCSS", false, false);
      document.execCommand("fontSize", false, "7");
      for (const f of $$('font[size="7"]', p)) {
        f.removeAttribute("size");
        f.style.fontSize = value + "pt";
      }
    } else document.execCommand(cmd, false, value);
    rng = s.rangeCount ? s.getRangeAt(0).cloneRange() : null;
    if (preview) {
      const node = s.anchorNode?.parentElement;
      touch(node);
    }
    record(true);
    if (!preview) align();
    handles();
    if (input === id("size")) input.focus({ preventScroll: true });
  }
  click("bold", () => format("bold"));
  id("size").oninput = (e) => {
    if (+e.target.value >= 5 && +e.target.value <= 96)
      format("size", e.target.value);
  };
  for (let [k, d] of [
    ["smaller", -1],
    ["larger", 1],
  ])
    click(k, () => {
      id("size").value = Math.min(96, Math.max(5, +id("size").value + d));
      format("size", id("size").value);
    });
  for (let k of ["italic", "underline"]) click(k, () => format(k));
  id("font").onchange = (e) => {
    if (e.target.value) format("fontName", e.target.value);
    e.target.value = "";
  };
  id("color").oninput = (e) => format("foreColor", e.target.value);
  document.addEventListener("keydown", (e) => {
    if (
      e.key === "Delete" && items.length > 1 && !e.isComposing &&
      !id("ask").open && !e.target.matches("input,select,textarea") &&
      getSelection().isCollapsed
    ) {
      e.preventDefault();
      deleteItems();
      return;
    }
    if (
      !e.target.matches("input,select,textarea") &&
      pics.length &&
      !e.target.closest("figcaption")
    ) {
      if (e.key === "Delete") {
        e.preventDefault();
        removePics();
        return;
      }
      if (e.key.startsWith("Arrow")) {
        e.preventDefault();
        nudge(e.key, e.shiftKey ? 10 : 1);
        return;
      }
      if (e.ctrlKey && e.key.toLowerCase() === "d") {
        e.preventDefault();
        duplicate();
        return;
      }
    }
    if (!e.ctrlKey) return;
    let k = e.key.toLowerCase();
    if (k === "p") {
      e.preventDefault();
      if (!e.repeat) id("pdf").click();
      return;
    }
    if (k === "s") {
      e.preventDefault();
      if (e.target.matches("input,select")) e.target.blur();
      draft();
    }
    if (["y", "z"].includes(k) && !e.target.matches("input")) {
      e.preventDefault();
      undo(k === "y" || e.shiftKey ? 1 : -1);
    }
  });
  function valid() {
    if (picked && p.contains(picked)) return true;
    msg("편집할 항목을 먼저 클릭하세요.");
  }
  function done(n) {
    anchor = n;
    select(n);
    record();
    n?.scrollIntoView({ block: "nearest" });
  }
  function move(dir) {
    if (!valid()) return;
    let a = dir < 0 ? picked.previousElementSibling : picked.nextElementSibling;
    if (picked.matches("figure")) {
      let list = $$(".cv-section article", p),
        i = list.indexOf(picked.closest("article"));
      if (list[i + dir]) transfer(picked, list[i + dir]);
      else return;
    } else if (a && a.matches(unit)) {
      if (dir < 0) a.before(picked);
      else a.after(picked);
    } else return;
    done(picked);
  }
  click("up", () => move(-1));
  click("down", () => move(1));
  function removeItem(node) {
    const parent = node.parentElement;
    const subgroup = node.closest(group);
    const section = node.closest(".cv-section");
    node.remove();
    if (parent.matches(".cv-contact") && !$(".cv-contact-link", parent)) {
      parent.parentElement.classList.add("cv-paper-header-no-contact");
      parent.remove();
    } else if (parent.matches(".cv-detail-list,.cv-subtitle") && !parent.children.length) {
      parent.remove();
    }
    if (subgroup && !$("article", subgroup)) subgroup.remove();
    if (section && !$("article", section)) section.remove();
  }
  function deleteItems() {
    if (!items.length || !valid()) return;
    const lang = cfg.lang === "ko" ? "국문" : "영문";
    const label = items.length > 1 ? "항목" : itemLabel(picked);
    ask(`현재 ${lang} CV에서 선택한 ${label} ${items.length}개를 삭제할까요?`, () => {
      // Flush any edits before locating the source nodes. A flush can replace
      // the children of an article, including its individual bullet points.
      if (preview) flushPages();
      const targets = preview
        ? items.map((item) => {
            const key = item.dataset.studioUnit;
            return key == null ? null : $('[data-studio-unit="' + key + '"]', p);
          })
        : items;
      if (targets.some((node) => !node || node.closest(".cv-print-pages"))) {
        reflow();
        msg("페이지를 다시 나눴습니다. 삭제할 항목을 다시 선택하세요.");
        return;
      }
      getSelection().removeAllRanges();
      select(null);
      rng = anchor = null;
      for (const node of targets) if (p.contains(node)) removeItem(node);
      align();
      if (preview) paginate();
      syncRole();
      record();
    }, "ok");
  }
  click("del", deleteItems);
  click("copy", () => {
    if (pics.length) return duplicate();
    if (valid()) {
      const n = picked.cloneNode(true);
      n.removeAttribute("data-origin");
      for (const child of $$("[data-origin]", n))
        child.removeAttribute("data-origin");
      picked.after(n);
      done(n);
    }
  });
  click("add", () => {
    if (!picked || picked.matches(".cv-section")) {
      const s = document.createElement("section");
      s.className = "cv-section";
      s.innerHTML =
        '<h2>새 분류</h2><div class="cv-section-content"><article class="cv-entry"><h3>새 항목</h3><p>상세 내용</p></article></div>';
      if (picked) picked.after(s);
      else p.append(s);
      done($("article", s));
      return;
    }
    if (!valid()) return;
    let a = picked.closest("article:not(#cv-paper)") || $("article", picked);
    if (!a) return msg("기존 항목을 선택하세요.");
    const n = document.createElement("article");
    n.className = a.className;
    if (a.matches(".cv-publication"))
      n.innerHTML =
        '<span class="cv-publication-number" aria-hidden="true"></span><div class="cv-publication-citation">저자 (연도). 논문 제목. 저널명, 권, 페이지.</div>';
    else if (a.matches(".cv-entry-dated"))
      n.innerHTML =
        '<time class="cv-entry-time">기간</time><div class="cv-entry-body"><h3>새 항목</h3><p>상세 내용</p></div>';
    else n.innerHTML = "<h3>새 항목</h3><p>상세 내용</p>";
    a.after(n);
    done(n);
  });
  const units = {
    above: "px",
    below: "px",
    bw: "px",
    bc: "",
    radius: "px",
    cs: "pt",
    ca: "",
    cf: "",
    gap: "px",
    cc: "",
    weight: "",
  };
  const photoVariable = (key) => "--photo-" + key;
  // Store overrides alongside the theme in the draft. The rendered stylesheet
  // also travels with a read-only HTML export, without the editing script.
  const roles = {
    title: ["항목 제목", ".cv-entry h3, .cv-entry .cv-teaching-title"],
    body: [
      "본문",
      ".cv-entry p:not(.cv-entry-meta, .cv-award-publication, .cv-invited-talk-topic)",
    ],
    list: ["글머리표 설명", ".cv-detail-list"],
    section: ["대분류", ".cv-section > h2"],
    group: ["소분류", ".cv-section-content > section > h3"],
    date: ["기간 · 날짜", ".cv-entry-time"],
    publication: ["논문 인용", ".cv-publication"],
    reference: [
      "수상 논문 · 발표 제목",
      ".cv-award-publication, .cv-invited-talk-topic",
    ],
    meta: [
      "부가 정보",
      ".cv-entry-meta, .cv-project-funder, .cv-teaching-audience",
    ],
    name: ["이름", ".cv-identity h1"],
    subtitle: ["소속 · 직위", ".cv-subtitle"],
    contact: ["연락처", ".cv-contact"],
  };
  const roleFields = {
    roleFont: "font-family",
    roleSize: "font-size",
    roleColor: "color",
  };
  const roleRows = new Map();
  function buildRoleTable() {
    const body = $("#roleTable tbody");
    for (const [key, [label]] of Object.entries(roles)) {
      const row = $("tr", id("roleRow").content).cloneNode(true);
      row.dataset.role = key;
      $("th", row).textContent = label;
      const reset = $("button", row);
      reset.innerHTML = icon("resetPic");
      hint(reset, label + " 기본 서식 복원");
      reset.onclick = () => changeRole(key);
      for (const input of $$("[data-field]", row)) {
        hint(input, label + " · " + tips[input.dataset.field]);
        input.onchange = () => changeRole(key, input);
      }
      roleRows.set(key, row);
      body.append(row);
    }
  }
  function applyRoleStyles() {
    const rules = [];
    for (const [key, [, selector]] of Object.entries(roles)) {
      const declarations = [];
      for (const prop of Object.values(roleFields)) {
        const variable = "--studio-" + key + "-" + prop;
        if (root.style.getPropertyValue(variable))
          declarations.push(prop + ":var(" + variable + ")");
      }
      if (declarations.length)
        rules.push(
          "#cv-paper :is(" + selector + "){" + declarations.join(";") + "}",
        );
    }
    id("roleStyles").textContent = rules.join("\n");
  }
  function hexColor(value) {
    const rgb = value.match(/\d+/g);
    return rgb?.length >= 3
      ? "#" +
          rgb
            .slice(0, 3)
            .map((v) => Number(v).toString(16).padStart(2, "0"))
            .join("")
      : "#000000";
  }
  function syncRole() {
    const area = preview ? $(".cv-print-pages", p) || p : p;
    for (const [key, row] of roleRows) {
      const prefix = "--studio-" + key + "-",
        sample = $(roles[key][1], area),
        cs = getComputedStyle(sample || p);
      $("select", row).value = root.style.getPropertyValue(
        prefix + "font-family",
      );
      $('input[type="number"]', row).value =
        parseFloat(root.style.getPropertyValue(prefix + "font-size")) ||
        Math.round(parseFloat(cs.fontSize) * 75) / 100;
      $('input[type="color"]', row).value =
        root.style.getPropertyValue(prefix + "color") || hexColor(cs.color);
      $("button", row).disabled = !Object.values(roleFields).some((prop) =>
        root.style.getPropertyValue(prefix + prop),
      );
    }
  }
  function changeRole(key, input) {
    const prefix = "--studio-" + key + "-";
    if (input) {
      if (!input.validity.valid) return;
      const field = input.dataset.field,
        value = input.value;
      root.style.setProperty(
        prefix + roleFields[field],
        value && field === "roleSize" ? value + "pt" : value,
      );
    } else {
      for (const prop of Object.values(roleFields))
        root.style.removeProperty(prefix + prop);
    }
    applyRoleStyles();
    if (preview) reflow();
    else align();
    handles();
    syncRole();
    record();
  }

  function syncBatch() {
    for (const [k, u] of Object.entries(units)) {
      const n = id(k),
        v = root.style.getPropertyValue(photoVariable(k));
      n.value = v
        ? u
          ? parseFloat(v)
          : v
        : n.defaultValue || n.options?.[0]?.value || "0";
    }
  }
  for (const [k, u] of Object.entries(units))
    id(k).oninput = (e) => {
      const n = e.target;
      if (n.value === "" || !n.validity.valid) return;
      const prop = photoVariable(k);
      root.style.setProperty(prop, n.value + u);
      // Clear overrides from older drafts only for the property being changed.
      for (const area of [p, id("ko").content, id("en").content])
        for (const el of $$(".board,figure.added", area))
          el.style.removeProperty(prop);
      handles();
      record(true);
    };
  const keepsRatio = (figure) => !figure.hasAttribute("data-free-resize");
  click("lock", () => {
    const unlock = pics.every(keepsRatio);
    for (const figure of pics)
      figure.toggleAttribute("data-free-resize", unlock);
    finish();
  });
  function syncPhoto() {
    const locked = pics.every(keepsRatio);
    const state = locked ? "true" : pics.some(keepsRatio) ? "mixed" : "false";
    const button = id("lock");
    if (button.getAttribute("aria-pressed") !== state) {
      button.setAttribute("aria-pressed", state);
      button.innerHTML = icon(locked ? "lock" : "unlock");
    }

    const point = coords(picked),
      z = preview ? cfg.scale / 100 : 1;
    id("px").value = (point.x / z).toFixed(1);
    id("py").value = (point.y / z).toFixed(1);
    id("width").value = +parseFloat(picked.style.width).toFixed(1);
    for (let k of ["angle", "crop", "cx", "cy"])
      id(k).value =
        (parseFloat(picked.style.getPropertyValue("--" + k)) || 0) *
        (k === "crop" ? 100 : 1);
  }
  for (const k of ["px", "py"])
    id(k).onchange = (e) => {
      if (!pics.length) return;
      let r = coords(picked),
        d =
          +e.target.value * (preview ? cfg.scale / 100 : 1) -
          (k === "px" ? r.x : r.y);
      nudge(k === "px" ? "ArrowRight" : "ArrowDown", d);
      syncPhoto();
    };
  function board(a) {
    let b = boardOf(a);
    if (b) return b;
    b = document.createElement("div");
    b.className = "board";
    b.contentEditable = "false";
    ($(".cv-entry-body,.cv-publication-citation", a) || a).append(b);
    return b;
  }
  function coords(f) {
    const b = rect(f.parentNode),
      w = (b.width * parseFloat(f.style.width)) / 100,
      x = (b.width * parseFloat(f.style.marginLeft)) / 100,
      y = (b.width * parseFloat(f.style.marginTop)) / 100,
      h = w / Number(f.style.getPropertyValue("--aspect"));
    return { x, y, w, h, f };
  }
  function put(f, x, y, w, h) {
    const W = rect(f.parentNode).width;
    if (!W) return;
    w = clamp(w, Math.min(24, W), W);
    h = clamp(h, 12, W * 2);
    f.style.width = (w / W) * 100 + "%";
    f.style.marginLeft = (clamp(x, 0, W - w) / W) * 100 + "%";
    f.style.marginTop = (clamp(y, 0, W * 3) / W) * 100 + "%";
    f.style.setProperty("--aspect", w / h);
    touch(f);
  }
  function finish() {
    for (let f of pics) touch(f);
    if (pics.length) syncPhoto();
    handles();
    record();
  }
  function transfer(f, a) {
    const old = f.parentNode;
    touch(old);
    const dest = board(a);
    dest.append(f);
    if (!old.children.length) old.remove();
    touch(dest);
    const r = coords(f);
    put(f, r.x, 0, r.w, r.h);
  }
  function removePics() {
    if (!pics.length) return;
    const b = picked.parentNode;
    touch(b);
    pics.forEach((n) => n.remove());
    if (!b.children.length) b.remove();
    done(null);
  }
  function duplicate() {
    if (!pics.length) return;
    const f = picked.cloneNode(true),
      r = coords(picked);
    picked.after(f);
    put(f, r.x + 16, r.y + 16, r.w, r.h);
    done(f);
  }
  function nudge(k, v) {
    for (let f of pics) {
      const { x, y, w, h } = coords(f);
      put(
        f,
        x + (k === "ArrowRight" ? v : k === "ArrowLeft" ? -v : 0),
        y + (k === "ArrowDown" ? v : k === "ArrowUp" ? -v : 0),
        w,
        h,
      );
    }
    handles();
    syncPhoto();
    record(true);
  }
  click("dup", duplicate);
  click("all", () => {
    if (!pics.length) return;
    const list = [...picked.parentNode.children];
    list.forEach((n, i) => select(n, i > 0));
  });
  for (const k of ["front", "back"])
    click(k, () => {
      for (const f of pics)
        f.parentNode[k === "front" ? "append" : "prepend"](f);
      finish();
    });
  for (const [k, key] of [
    ["flip", "--flip"],
    ["flipY", "--fy"],
  ])
    click(k, () => {
      for (const f of pics)
        f.style.setProperty(key, -(Number(f.style.getPropertyValue(key)) || 1));
      finish();
    });
  click("fit", () => {
    for (const f of pics)
      f.style.setProperty(
        "--fit",
        f.style.getPropertyValue("--fit") === "contain" ? "cover" : "contain",
      );
    finish();
  });
  click("resetPic", () => {
    for (const f of pics) {
      f.style.setProperty("--aspect", f.dataset.original);
      for (let k of ["flip", "fy", "fit"]) f.style.removeProperty("--" + k);
      for (let [k, v] of Object.entries({
        crop: 1,
        cx: "50%",
        cy: "50%",
        angle: "0deg",
      }))
        f.style.setProperty("--" + k, v);
    }
    finish();
  });
  for (const k of ["angle", "width", "crop", "cx", "cy"])
    id(k).oninput = (e) => {
      if (!e.target.value || !e.target.validity.valid) return;
      let v = +e.target.value;
      for (let f of pics) {
        if (k === "width") {
          const { x, y, w, h } = coords(f),
            nw = (rect(f.parentNode).width * v) / 100;
          put(f, x, y, nw, keepsRatio(f) ? (h * nw) / w : h);
        } else
          f.style.setProperty(
            "--" + k,
            k === "crop" ? v / 100 : v + (k === "angle" ? "deg" : "%"),
          );
        touch(f);
      }
      handles();
      record(true);
    };
  let picking = false;
  async function upload(kind) {
    if (picking) return;
    const target = picked,
      multiple = kind === "new";
    picking = true;
    try {
      const { files, message } = await session.pickPhotos(multiple);
      await insertPhotos(files, kind, target);
      if (message) msg(message);
    } catch {
      msg("사진을 가져오지 못했습니다.");
    } finally {
      picking = false;
    }
  }
  click("portrait", () => upload("portrait"));
  click("photo", () => upload("new"));
  click("caption", () => {
    const caption = $("figcaption", picked);
    caption.focus();
    const range = document.createRange();
    range.selectNodeContents(caption);
    range.collapse(false);
    getSelection().removeAllRanges();
    getSelection().addRange(range);
    caption.scrollIntoView({ block: "nearest" });
  });
  click("replace", () => upload("replace"));
  click("removePic", removePics);
  p.addEventListener("focusin", (e) => {
    const figure = e.target.closest("figure.added");
    if (
      figure &&
      e.target.matches("figcaption") &&
      (picked !== figure || pics.length > 1)
    )
      select(figure);
  });
  async function preparePhoto(file) {
    const im = await createImageBitmap(file),
      c = document.createElement("canvas");
    try {
      const r = Math.min(1, 2000 / Math.max(im.width, im.height));
      c.width = Math.max(1, Math.round(im.width * r));
      c.height = Math.max(1, Math.round(im.height * r));
      c.getContext("2d").drawImage(im, 0, 0, c.width, c.height);
      const src = c.toDataURL("image/webp", 0.95);
      if (!src.startsWith("data:image/")) throw new Error();
      return { src, ratio: c.width / c.height };
    } finally {
      im.close();
      c.width = c.height = 0;
    }
  }
  async function insertPhotos(files, kind = "new", target = picked) {
    if (!files.length) return;
    const a =
      target?.closest("article:not(#cv-paper)") ||
      (target && $("article", target));
    if (kind === "new" && (!a || (preview && !a.isContentEditable)))
      return msg("사진을 넣을 항목을 먼저 클릭하세요.");
    const images = [];
    for (const file of files) {
      try {
        images.push(await preparePhoto(file));
      } catch {
        // Preserve the valid images in a mixed selection.
      }
    }
    if (!images.length) return msg("이미지를 읽지 못했습니다.");
    if (kind !== "portrait" && (target !== picked || !p.contains(target)))
      return msg("사진을 넣을 항목을 다시 선택해 주세요.");
    let start,
      cols = Math.min(3, images.length),
      rowY = 0,
      next = 0;
    for (const [i, { src, ratio }] of images.entries()) {
      if (kind === "portrait") {
        for (let area of [p, id("ko").content, id("en").content]) {
          const container = $(".cv-identity", area);
          if (!container) continue;
          let photo = $(".cv-portrait", container);
          if (!photo) {
            photo = document.createElement("img");
            photo.className = "cv-portrait";
            photo.alt = "";
            container.prepend(photo);
          }
          photo.onload = align;
          photo.src = src;
        }
        if (preview) reflow();
        queueBars();
        record();
        return;
      }
      if (kind === "replace") {
        $("img", picked).src = src;
        picked.dataset.original = ratio;
        finish();
        return;
      }
      const b = board(a),
        W = rect(b).width;
      if (start == null) {
        start = b.children.length ? rect(b).height + 12 : 0;
        next = start;
      }
      if (i % cols === 0) rowY = next;
      let n = document.createElement("figure");
      n.className = "added";
      n.dataset.original = ratio;
      n.innerHTML =
        '<div class="frame"><img draggable="false" alt=""></div><figcaption contenteditable="true" role="textbox" aria-label="사진 설명"></figcaption>';
      $("img", n).src = src;
      for (let [k, v] of Object.entries({
        crop: 1,
        cx: "50%",
        cy: "50%",
        angle: "0deg",
      }))
        n.style.setProperty("--" + k, v);
      b.append(n);
      const w = Math.min(
        W * (cols === 1 ? 0.45 : (1 - 0.03 * (cols - 1)) / cols),
        W * ratio,
      );
      put(n, (i % cols) * ((1.03 * W) / cols), rowY, w, w / ratio);
      next = Math.max(next, rowY + w / ratio + 12);
      select(n, i > 0);
    }
    anchor = picked;
    finish();
    picked?.scrollIntoView({ block: "nearest" });
    if (images.length < files.length) msg("일부 이미지를 읽지 못했습니다.");
  }
  const actions = [
    "왼쪽",
    "가로 중앙",
    "오른쪽",
    "위쪽",
    "세로 중앙",
    "아래쪽",
    "가로 균등",
    "세로 균등",
    "너비 통일",
    "높이 통일",
  ];
  function arrange(i) {
    if (i === 9 && pics.length > 1 && isSpanning()) return layoutRow(true);
    const rows = pics.map(coords),
      W = rect(picked.parentNode).width;
    if (!rows.length) return;
    let minX = Math.min(...rows.map((r) => r.x)),
      maxX = Math.max(...rows.map((r) => r.x + r.w)),
      minY = Math.min(...rows.map((r) => r.y)),
      maxY = Math.max(...rows.map((r) => r.y + r.h));
    if (rows.length === 1) {
      minX = minY = 0;
      maxX = W;
      maxY = rect(picked.parentNode).height;
    }
    if (i === 6 || i === 7) {
      if (rows.length < 3)
        return msg("균등 간격은 사진 3장 이상을 선택하세요.");
      const k = i === 6 ? "x" : "y",
        d = i === 6 ? "w" : "h";
      rows.sort((a, b) => a[k] - b[k]);
      let pos = rows[0][k],
        gap =
          (rows.at(-1)[k] +
            rows.at(-1)[d] -
            pos -
            rows.reduce((s, r) => s + r[d], 0)) /
          (rows.length - 1);
      for (const r of rows) {
        r[k] = pos;
        pos += r[d] + gap;
      }
    }
    for (let { x, y, w, h, f } of rows) {
      if (i < 3) x = minX + ((maxX - minX - w) * i) / 2;
      if (i >= 3 && i < 6) y = minY + ((maxY - minY - h) * (i - 3)) / 2;
      if (i >= 8) {
        let factor = i === 8 ? rows[0].w / w : rows[0].h / h;
        w *= factor;
        h *= factor;
      }
      put(f, x, y, w, h);
    }
    finish();
  }
  actions.forEach((name, i) => {
    const b = document.createElement("button");
    b.title = name;
    b.setAttribute("aria-label", name);
    let x = [2, 12, 22][i % 3],
      y = [2, 7, 12][i % 3];
    b.innerHTML =
      '<svg viewBox="0 0 24 24" fill="currentColor">' +
      (i < 6
        ? '<g transform="rotate(' +
          (i < 3 ? 0 : 90) +
          ' 12 12)"><path stroke="currentColor" d="M' +
          x +
          ' 1v22"/><rect x="' +
          y +
          '" y="5" width="10" height="5"/><rect x="' +
          (2 + 2 * (i % 3)) +
          '" y="14" width="16" height="5"/></g>'
        : i < 8
          ? '<path transform="rotate(' +
            (i === 6 ? 0 : 90) +
            ' 12 12)" d="M2 4h4v16H2zM10 7h4v10h-4zM18 4h4v16h-4z"/>'
          : '<path transform="rotate(' +
            (i === 8 ? 0 : 90) +
            ' 12 12)" d="M2 3h20v5H2zM2 15h20v5H2z"/>') +
      "</svg>";
    b.onclick = () => arrange(i);
    id("icons").append(b);
  });
  function guides(f) {
    const area = f.parentNode,
      b = rect(area),
      xs = [0, b.width / 2, b.width],
      ys = [0];
    for (const sib of area.children)
      if (!pics.includes(sib)) {
        const r = coords(sib);
        xs.push(r.x, r.x + r.w / 2, r.x + r.w);
        ys.push(r.y, r.y + r.h / 2, r.y + r.h);
      }
    for (const n of $$(
      "h2,h3,p,time,.cv-entry-body,.cv-publication-citation,.cv-section-content",
      f.closest(".cv-print-page") || p,
    )) {
      const r = rect(n);
      if (
        !r.width ||
        r.bottom < b.top - 400 ||
        r.top > b.bottom + 400 ||
        area.contains(n)
      )
        continue;
      xs.push(
        r.left - b.left,
        r.right - b.left,
        (r.left + r.right) / 2 - b.left,
      );
      if (!n.contains(area) && r.top < b.top + 8)
        ys.push(r.top - b.top, r.bottom - b.top);
    }
    return [xs, ys];
  }
  function photoDrag(e, mode = "move") {
    const f = e.target.closest("figure.added img")?.closest("figure") || picked;
    if (!f || !f.matches("figure")) return;
    if (preview && !f.closest("article")?.isContentEditable) {
      msg("두 페이지에 나뉜 사진은 연속 보기에서 편집하세요.");
      return;
    }
    e.preventDefault();
    e.stopPropagation();
    if (
      tools.contains(document.activeElement) ||
      float.contains(document.activeElement) ||
      document.activeElement.matches("figcaption")
    )
      document.activeElement.blur();
    getSelection().removeAllRanges();
    rng = null;
    anchor = f;
    if (e.shiftKey && mode === "move") {
      select(f, true);
      return;
    }
    if (!pics.includes(f)) select(f);
    if (mode !== "move" && picked !== f) select(f);
    const area = f.parentNode,
      base = rect(area),
      rows = pics.map(coords),
      r = coords(f),
      targets = guides(f),
      locks = [null, null],
      a0 = parseFloat(f.style.getPropertyValue("--angle")) || 0;
    let sx = e.clientX + scrollX,
      sy = e.clientY + scrollY,
      moved = false,
      dest = null;
    const M = Math.min(...rows.map((t) => t.x)),
      R = Math.max(...rows.map((t) => t.x + t.w)),
      T = Math.min(...rows.map((t) => t.y)),
      B = Math.max(...rows.map((t) => t.y + t.h));
    function snap(axis, vals) {
      const bar = id(axis ? "gy" : "gx"),
        origin = rect(area)[axis ? "top" : "left"];
      bar.hidden = true;
      let best = locks[axis];
      if (!best || Math.abs(vals[best.i] - best.t) > 10) {
        best = null;
        let d = 5;
        vals.forEach((v, i) => {
          for (const t of targets[axis])
            if (Math.abs(v - t) < d) {
              d = Math.abs(v - t);
              best = { i, t };
            }
        });
      }
      locks[axis] = best;
      if (!best) return 0;
      bar.hidden = false;
      bar.style[axis ? "top" : "left"] = origin + best.t + "px";
      return best.t - vals[best.i];
    }
    function update(m) {
      let dx = m.clientX + scrollX - sx,
        dy = m.clientY + scrollY - sy;
      if (!moved && Math.hypot(dx, dy) < 3) return;
      moved = true;
      document.body.classList.add("moving");
      dest?.removeAttribute("data-drop");
      dest = null;
      if (mode === "move" && m.ctrlKey && pics.length === 1) {
        let hit = document
          .elementFromPoint(m.clientX, m.clientY)
          ?.closest("article:not(#cv-paper)");
        if (
          hit &&
          p.contains(hit) &&
          !hit.contains(f) &&
          (!preview || hit.isContentEditable)
        ) {
          dest = hit;
          hit.dataset.drop = "after";
        }
        return;
      }
      if (mode === "turn") {
        let ang =
          (Math.atan2(
            m.clientY - base.top - r.y - r.h / 2,
            m.clientX - base.left - r.x - r.w / 2,
          ) *
            180) /
            Math.PI +
          90;
        f.style.setProperty(
          "--angle",
          (m.shiftKey ? Math.round(ang / 15) * 15 : Math.round(ang)) + "deg",
        );
      } else if (mode === "move") {
        if (Math.abs(dx) > 1) dx += snap(0, [M + dx, (M + R) / 2 + dx, R + dx]);
        if (Math.abs(dy) > 1) dy += snap(1, [T + dy, (T + B) / 2 + dy, B + dy]);
        dx = clamp(dx, -M, base.width - R);
        dy = Math.max(dy, -T);
        for (const q of rows) put(q.f, q.x + dx, q.y + dy, q.w, q.h);
      } else {
        const L = mode.includes("w"),
          U = mode.includes("n"),
          X = L || mode.includes("e"),
          Y = U || mode.includes("s");
        const rad = (a0 * Math.PI) / 180;
        let u = dx * Math.cos(rad) + dy * Math.sin(rad),
          v = dy * Math.cos(rad) - dx * Math.sin(rad);
        const ax = X ? snap(0, [r.x + (L ? 0 : r.w) + u]) : 0,
          ay = Y ? snap(1, [r.y + (U ? 0 : r.h) + v]) : 0;
        let w = r.w + (X ? (u + ax) * (L ? -1 : 1) : 0),
          h = r.h + (Y ? (v + ay) * (U ? -1 : 1) : 0);
        const maxW = L ? r.x + r.w : base.width - r.x;
        if (keepsRatio(f) !== m.shiftKey) {
          let factor =
            !X || (Y && !ax && (ay || Math.abs(v) > Math.abs(u)))
              ? h / r.h
              : w / r.w;
          factor = clamp(
            factor,
            24 / r.w,
            Math.min(
              maxW / r.w,
              U ? (r.y + r.h) / r.h : (2 * base.width) / r.h,
            ),
          );
          w = r.w * factor;
          h = r.h * factor;
        } else {
          w = clamp(w, 24, maxW);
          h = clamp(h, 14, U ? r.y + r.h : base.width * 2);
        }
        put(f, r.x + (L ? r.w - w : 0), r.y + (U ? r.h - h : 0), w, h);
      }
      handles();
      syncPhoto();
    }
    function stop() {
      document.body.classList.remove("moving");
      removeEventListener("pointermove", update);
      removeEventListener("pointerup", stop);
      removeEventListener("pointercancel", stop);
      if (dest) {
        dest.removeAttribute("data-drop");
        transfer(f, dest);
      }
      id("gx").hidden = id("gy").hidden = true;
      if (!moved && mode === "move") select(f);
      if (moved) {
        skipClick = true;
        setTimeout(() => (skipClick = false), 80);
        finish();
      }
    }
    addEventListener("pointermove", update);
    addEventListener("pointerup", stop);
    addEventListener("pointercancel", stop);
  }
  for (const [k, x, y] of [
    ["nw", 0, 0],
    ["n", 50, 0],
    ["ne", 100, 0],
    ["e", 100, 50],
    ["se", 100, 100],
    ["s", 50, 100],
    ["sw", 0, 100],
    ["w", 0, 50],
    ["turn", 50, -1],
  ]) {
    const h = document.createElement("button");
    h.className = k;
    h.style.cssText =
      "left:" +
      x +
      "%;top:" +
      (y < 0 ? "-22px" : y + "%") +
      ";cursor:" +
      (y < 0 ? "grab" : k + "-resize");
    h.onpointerdown = (e) => photoDrag(e, k);
    if (y < 0) h.textContent = "↻";
    id("box").append(h);
  }
  p.onpointerdown = (e) => {
    if (e.target.matches("figure.added img")) photoDrag(e);
  };
  function isSpanning() {
    const q = pics.map(coords),
      W = rect(picked.parentNode).width;
    return (
      Math.min(...q.map((r) => r.x)) < 1 &&
      Math.max(...q.map((r) => r.x + r.w)) > W - 1
    );
  }
  function layoutRow(equal) {
    if (pics.length < 2) return;
    const seq = pics.map(coords).sort((a, b) => a.x - b.x || a.y - b.y),
      W = rect(picked.parentNode).width,
      N = seq.length;
    const y = Math.min(...seq.map((t) => t.y)),
      gap =
        clamp(+id("spacing").value, 0, Math.min(120, (W * 0.45) / (N - 1))) *
        (preview ? cfg.scale / 100 : 1);
    const space = W - gap * (N - 1),
      total = seq.reduce((a, b) => a + b.w, 0),
      ratio = seq.reduce((a, b) => a + b.w / b.h, 0);
    const factor = Math.min(1, space / total),
      H = space / ratio,
      delta = equal ? gap : (W - factor * total) / (N - 1);
    let pos = 0;
    for (const r of seq) {
      const w = equal ? (H * r.w) / r.h : r.w * factor,
        h = equal ? H : r.h * factor;
      r.f.style.width = (w / W) * 100 + "%";
      r.f.style.marginLeft = (pos / W) * 100 + "%";
      r.f.style.marginTop = (y / W) * 100 + "%";
      r.f.style.setProperty("--aspect", w / h);
      touch(r.f);
      pos += w + delta;
    }
    finish();
  }
  click("lineUp", () => layoutRow(false));
  click("equalRow", () => layoutRow(true));
  id("spacing").onchange = () => {
    if (pics.length > 1) layoutRow(true);
  };
  click("strike", () => format("strikeThrough"));
  click("unformat", () => format("removeFormat"));
  const tips = {
    roleFont: "공통 글꼴",
    roleSize: "공통 글자 크기 · pt",
    roleColor: "공통 글자 색상",
    check: "저장된 원본 CV의 변경 확인",
    reset: "캐시 초기화 · 편집 내용을 지우고 저장된 CV로 복원",
    strike: "취소선",
    unformat: "글자 서식 지우기",
    accept: "일치하는 항목의 편집을 유지하고 원본 업데이트",
    keep: "원본을 반영하지 않고 편집본 유지",
    theme: "기관 또는 색상 테마를 바꿉니다",
    clean: "편집 도구가 없는 배포용 HTML 저장",
    pdf: "기본 브라우저에서 인쇄 · PDF 저장",
    view: "A4 페이지 보기와 연속 편집 보기 전환",
    refresh: "수정된 내용에 맞게 페이지를 다시 나눕니다",
    slider: "A4 인쇄 배율 조절",
    scale: "인쇄 배율 입력 · 55~130%",
    font: "선택한 글자의 글꼴 변경",
    size: "글자 크기 입력 · pt",
    bold: "굵게 · Ctrl+B",
    italic: "기울임 · Ctrl+I",
    underline: "밑줄 · Ctrl+U",
    color: "선택한 글자 색상",
    undo: "실행 취소 · Ctrl+Z",
    redo: "다시 실행 · Ctrl+Y",
    smaller: "글자 크기 1pt 줄이기",
    larger: "글자 크기 1pt 키우기",
    level: "선택 범위 변경 · Ctrl+클릭으로 여러 항목 선택",
    drag: "누른 채 문서의 원하는 위치로 끌어 이동",
    up: "한 항목 위로 이동",
    down: "한 항목 아래로 이동",
    add: "항목 추가 · 대분류 선택 시 새 분류 추가",
    copy: "선택 항목 복제",
    del: "현재 언어의 CV에서 삭제 · Ctrl+클릭으로 여러 항목 선택",
    portrait: "국문·영문 증명사진 동시 교체",
    photo: "선택한 항목에 사진 추가 · 여러 장 선택 또는 본문에 드롭",
    arrangePhotos: "사진 정렬 · 간격 · 크기 통일",
    positionPhoto: "위치 · 너비 · 회전",
    cropPhoto: "자르기 · 사진 맞춤",
    replace: "선택 사진의 위치와 크기를 유지하고 교체",
    caption: "선택 사진의 캡션 편집 · Shift+클릭으로 여러 장 선택",
    removePic: "선택한 사진 삭제 · Delete",
    lock: "선택 사진 비율 고정 · Shift로 잠시 전환",
    all: "같은 항목의 사진 모두 선택",
    lineUp: "맨 왼쪽과 오른쪽을 본문 폭에 맞추고 사이 간격을 균등하게 배치",
    equalRow: "사진 비율을 유지하며 높이와 간격을 통일하고 본문 양끝에 맞춤",
    spacing: "높이를 맞춰 채울 때 사진 사이 간격 · px",
    px: "사진 묶음의 왼쪽 기준 가로 위치",
    py: "사진 묶음 위쪽 기준 세로 위치",
    width: "항목 너비에 대한 사진 너비 비율",
    angle: "회전 각도",
    front: "맨 앞으로 가져오기",
    back: "맨 뒤로 보내기",
    dup: "선택한 사진 복제 · Ctrl+D",
    flip: "좌우 뒤집기",
    flipY: "상하 뒤집기",
    crop: "사진 틀 안에서 확대",
    cx: "가로 자르기 중심",
    cy: "세로 자르기 중심",
    resetPic: "원본 비율과 방향 복원",
    fit: "사진 틀 채우기와 전체 사진 맞춤 전환",
    bw: "테두리 두께 · px",
    bc: "테두리 색상",
    radius: "모서리 둥글기 · px",
    above: "사진 묶음 위쪽 여백",
    below: "사진 묶음 아래쪽 여백",
    cf: "캡션 글꼴",
    ca: "캡션 가로 정렬",
    cc: "캡션 색상",
    cs: "캡션 글자 크기 · pt",
    gap: "사진과 캡션 사이 간격 · px",
    weight: "캡션 굵기",
  };
  function hint(n, t) {
    if (!t) return;
    n.dataset.tip = t;
    n.setAttribute("aria-label", t);
    n.removeAttribute("title");
  }
  for (const area of [tools, itemBar, photoBar, textBar])
    for (const n of $$("button,select,input,summary", area))
      hint(n, tips[n.id] || n.title || n.dataset.tip || n.innerText);
  for (const n of $$("button", id("box")))
    hint(
      n,
      n.className === "turn"
        ? "회전 · Shift를 누르면 15° 단위"
        : "사진 크기 조절",
    );
  hint(id("grip"), "드래그하여 순서 변경");
  hint(id("photo"), tips.photo);
  function layer(name, cls = "") {
    const d = document.createElement("div");
    d.id = name;
    d.className = cls;
    d.hidden = true;
    float.append(d);
    return d;
  }
  const tip = layer("tip4"),
    ghost = layer("ghost"),
    line = layer("insertLine");
  let tt,
    hot,
    task = 0,
    dragging = false,
    hovered = null;
  function hideTip() {
    clearTimeout(tt);
    hot = null;
    tip.hidden = true;
  }
  function showTip(e) {
    const n = e.target.closest("[data-tip]");
    if (n === hot) return;
    hideTip();
    if (!n || e.buttons) return;
    hot = n;
    tt = setTimeout(() => {
      if (!n.isConnected || !n.offsetWidth) return;
      const b = rect(n);
      tip.textContent = n.dataset.tip;
      tip.hidden = false;
      tip.style.left =
        clamp(b.left, 6, innerWidth - tip.offsetWidth - 6) + "px";
      tip.style.top =
        (b.bottom + tip.offsetHeight + 10 > innerHeight
          ? b.top - tip.offsetHeight - 6
          : b.bottom + 6) + "px";
    }, 280);
  }
  document.addEventListener("pointerover", showTip);
  document.addEventListener("focusin", (e) => {
    if (e.target.matches(":focus-visible")) showTip(e);
  });
  document.addEventListener("focusout", hideTip);
  document.addEventListener("pointerout", (e) => {
    if (hot && !hot.contains(e.relatedTarget)) hideTip();
  });
  document.addEventListener("pointerdown", hideTip, true);
  document.addEventListener("scroll", hideTip, true);
  const icons = {
    palette: "M12 3a9 9 0 0 0 0 18c2 0 2.6-1.5 1.7-3-1.1-1.9 0-3 1.8-3H17c3 0 4-2 4-4 0-4.5-4-8-9-8ZM7 12h.8M9 8h.8M13 7h.8M16 10h.8",
    undo: "M9 4 3 10l6 6M3 10h11a6 6 0 0 1 0 12",
    redo: "M15 4l6 6-6 6m6-6H10a6 6 0 0 0 0 12",
    clean: "M12 2v13m-5-5 5 5 5-5M3 15v6h18v-6",
    pdf: "M6 8V3h12v5M6 18H2V8h20v10h-4M6 14h12v8H6zM18 11h1",
    check:
      "M3 10a9 9 0 0 1 15-4l3 3M21 4v5h-5M21 14a9 9 0 0 1-15 4l-3-3M3 20v-5h5",
    reset: "M3 4v6h6m-6 0a9 9 0 1 1 2 8M12 7v5l3 2",
    view: "M5 2h10l4 4v16H5zM14 2v6h5M9 12h6m-6 4h6",
    refresh: "M5 10V2h14v8M5 14v8h14v-8M2 12h3m3 0h3m3 0h3m3 0h2",
    portrait:
      "M4 2h16v20H4zM9 9a3 3 0 1 0 6 0 3 3 0 1 0-6 0M7 19a5 5 0 0 1 10 0",
    photo: "M13 4H3v16h18v-9M3 17l5-5 5 5 3-3 5 5M16 5h6m-3-3v6M7 8h.1",
    up: "M12 21V3m-7 7 7-7 7 7",
    down: "M12 3v18m-7-7 7 7 7-7",
    drag: "M9 4h.2m5.8 0h.2M9 12h.2m5.8 0h.2M9 20h.2m5.8 0h.2",
    add: "M12 4v16M4 12h16",
    arrangePhotos: "M3 3v18M7 6h13v4H7zM7 14h9v4H7z",
    positionPhoto:
      "M12 2v20M2 12h20M8 6l4-4 4 4M8 18l4 4 4-4M6 8l-4 4 4 4M18 8l4 4-4 4",
    cropPhoto: "M6 2v16h16M2 6h16v16",
    lock: "M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3M12 14v3",
    unlock: "M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0M12 14v3",
    flipY: "M2 12h20M5 8h14V2zM5 16h14v6z",
    resetPic: "M3 4v6h6M3 10a9 9 0 1 1 2 8",
    fit: "M8 3H3v5m13-5h5v5M3 16v5h5m13-5h5v-5M6 8h12v8H6z",
    caption: "M3 4h18v16H3z M7 9h10M7 13h8M7 17h5",
    replace: "M3 7h16l-4-4m6 14H5l4 4M5 7v5m14 5v-5",
    dup: "M8 8h13v13H8z M4 16H2V2h14v2",
    removePic: "M4 6h16M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7",
    all: "M8 3H3v5m13-5h5v5M3 16v5h5m13-5v5h-5M7 7h10v10H7z",
    lineUp: "M2 3v18M22 3v18M2 12h20M6 8l-4 4 4 4m12-8 4 4-4 4",
    equalRow: "M2 3h20M2 21h20M3 6h7v12H3zM13 6h8v12h-8z",
    front: "M4 9V4h12v4M4 12v4h4M9 9h12v12H9z",
    back: "M3 3h12v12H3zM18 9h3v12H9v-3",
    flip: "M12 2v20M8 5v14H2zM16 5v14h6z",
  };
  icons.del = icons.removePic;
  icons.copy = icons.dup;
  buildPalette();
  buildRoleTable();
  for (const key of Object.keys(icons)) {
    const button = id(key);
    if (!button) continue;
    const labels = {
      view: "A4",
      refresh: "재분할",
    };
    button.innerHTML = icon(key) + (labels[key] || "");
  }
  function icon(k) {
    return (
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="' +
      icons[k] +
      '"/></svg>'
    );
  }
  // Keep the actual inputs mounted while dragging sliders or changing selection.
  for (const bar of [itemBar, textBar, photoBar]) {
    bar.onmousedown = (e) => {
      if (e.target.closest("button")) e.preventDefault();
    };
    bar.onclick = () => {
      hideTip();
      queueBars();
    };
  }
  const panels = $$("button[aria-controls]", photoBar);
  function photoPanel(active) {
    for (const button of panels) {
      const open = button === active;
      button.setAttribute("aria-expanded", String(open));
      id(button.getAttribute("aria-controls")).hidden = !open;
    }
  }
  for (const button of panels)
    button.onclick = () =>
      photoPanel(
        button.getAttribute("aria-expanded") === "true" ? null : button,
      );
  function paintPhotos() {
    const multi = pics.length > 1;
    const count = $(".count", photoBar);
    count.hidden = !multi;
    count.textContent = pics.length + "장";
    for (const k of ["caption", "replace", "dup"]) id(k).hidden = multi;
    for (const k of ["lineUp", "equalRow"]) id(k).hidden = !multi;
    id("all").hidden = picked.parentNode.children.length < 2;
    id("spacing").parentElement.hidden = !multi;
    for (const [i, button] of $$("#icons button").entries())
      button.hidden = i >= 6 && (!multi || (i < 8 && pics.length < 3));
  }
  function at(bar, r, gap) {
    if (r.bottom < 0 || r.top > innerHeight) {
      bar.hidden = true;
      return;
    }
    bar.hidden = false;
    let w = bar.offsetWidth,
      h = bar.offsetHeight;
    bar.style.left =
      clamp(
        (r.left + r.right - w) / 2,
        Math.max(4, Math.min(281, innerWidth - w - 5)),
        innerWidth - w - 5,
      ) + "px";
    bar.style.top =
      clamp(
        r.top > h + gap + 6 ? r.top - gap - h : r.bottom + 10,
        5,
        innerHeight - h - 6,
      ) + "px";
  }
  function queueBars() {
    cancelAnimationFrame(task);
    task = requestAnimationFrame(updateBars);
  }
  function placePortraitButton() {
    const button = id("portrait");
    const identity = $(
      preview ? ".cv-print-page .cv-identity" : ".cv-identity",
      p,
    );
    const portrait = identity && $(".cv-portrait", identity);
    const r = identity && rect(portrait || identity);
    button.hidden = !r || r.top < -24 || r.top > innerHeight || r.left < 274;
    if (button.hidden) return;
    const label = portrait ? tips.portrait : "국문·영문 증명사진 추가";
    if (button.dataset.tip !== label) {
      hint(button, label);
      button.innerHTML = icon(portrait ? "replace" : "portrait");
    }
    button.style.left = Math.max(276, r.left - (portrait ? 10 : 31)) + "px";
    button.style.top = r.top - (portrait ? 8 : 0) + "px";
  }
  p.addEventListener("load", queueBars, true);
  function updateBars() {
    placePortraitButton();
    if (dragging || document.body.classList.contains("moving")) {
      itemBar.hidden = photoBar.hidden = textBar.hidden = true;
      return;
    }
    const s = getSelection();
    if (
      !s.isCollapsed &&
      p.contains(s.anchorNode) &&
      p.contains(s.focusNode) &&
      s.toString().trim()
    ) {
      itemBar.hidden = photoBar.hidden = true;
      const a =
        s.anchorNode.nodeType === 1 ? s.anchorNode : s.anchorNode.parentNode;
      const cs = getComputedStyle(a);
      if (!textBar.contains(document.activeElement)) {
        id("size").value = Math.round(parseFloat(cs.fontSize) * 7.5) / 10;
        const family = cs.fontFamily.split(",")[0].replace(/["']/g, "").trim();
        id("color").value = hexColor(cs.color);
        id("font").value = [...id("font").options].some(
          (o) => o.value === family,
        )
          ? family
          : "";
      }
      for (const k of ["bold", "italic", "underline", "strike"])
        id(k).classList.toggle(
          "on",
          document.queryCommandState(k === "strike" ? "strikeThrough" : k),
        );
      at(textBar, s.getRangeAt(0).getBoundingClientRect(), 9);
      return;
    }
    if (!textBar.contains(document.activeElement) || pics.length)
      textBar.hidden = true;
    const empty = !preview && !picked && !$(".cv-section", p);
    if (
      !pics.length &&
      (picked?.isConnected || empty) &&
      textBar.hidden
    ) {
      const multi = items.length > 1;
      const compact = preview || multi || picked?.matches(detail);
      const labelOnly = multi || (picked && !picked.closest(".cv-section"));
      for (const control of itemBar.children) {
        if (empty) control.hidden = control.id !== "add";
        else if (control.id === "itemCount") {
          control.hidden = !labelOnly;
          control.textContent = multi ? items.length + "개" : itemLabel(picked);
        } else if (control.id === "level") control.hidden = labelOnly;
        else control.hidden = compact && control.id !== "del";
      }
      const r = empty
        ? rect($(".cv-paper-header", p) || p)
        : rect(picked.closest(".cv-contact") || picked);
      at(itemBar, r, 9);
      if (empty)
        itemBar.style.top = Math.min(r.bottom + 8, innerHeight - 48) + "px";
      else if (r.top < 55 && r.bottom > innerHeight - 55)
        itemBar.style.top = "6px";
    } else itemBar.hidden = true;
    if (pics.length && picked?.isConnected) {
      paintPhotos();
      const rs = pics.map(rect);
      at(
        photoBar,
        {
          left: Math.min(...rs.map((b) => b.left)),
          right: Math.max(...rs.map((b) => b.right)),
          top: Math.min(...rs.map((b) => b.top)),
          bottom: Math.max(...rs.map((b) => b.bottom)),
        },
        39,
      );
    } else photoBar.hidden = true;
  }
  document.addEventListener("selectionchange", queueBars);
  document.addEventListener("pointerup", () =>
    requestAnimationFrame(queueBars),
  );
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !id("ask").open) {
      if (
        panels.some((button) => button.getAttribute("aria-expanded") === "true")
      ) {
        photoPanel();
        queueBars();
        return;
      }
      if (document.activeElement.matches("figcaption"))
        document.activeElement.blur();
      getSelection().removeAllRanges();
      select(null);
      textBar.hidden = photoBar.hidden = true;
      hideTip();
    }
  });
  document.addEventListener("pointerdown", (e) => {
    if (
      !id("ask").contains(e.target) &&
      !float.contains(e.target) &&
      !tools.contains(e.target) &&
      !p.contains(e.target)
    ) {
      select(null);
      textBar.hidden = true;
    }
  });
  const grip = id("grip");
  p.addEventListener("pointermove", (e) => {
    if (
      preview ||
      e.buttons ||
      dragging ||
      picked ||
      !getSelection().isCollapsed
    )
      return;
    const n = e.target.closest(selectable);
    if (!n || n.matches("figure," + detail)) {
      grip.hidden = true;
      return;
    }
    hovered = n;
    const b = rect(n);
    grip.hidden = false;
    grip.style.left = Math.max(276, b.left - 27) + "px";
    grip.style.top = b.top + "px";
  });
  function itemDrag(e) {
    if (preview || pics.length) return;
    const n =
      e.currentTarget === grip && hovered?.isConnected ? hovered : picked;
    if (!n || n === p) return;
    e.preventDefault();
    getSelection().removeAllRanges();
    anchor = n;
    select(n);
    dragging = true;
    itemBar.hidden = grip.hidden = id("photo").hidden = true;
    const siblings = [...n.parentElement.children].filter(
      (x) => x.matches(unit) && x !== n,
    );
    let next,
      ev,
      moved = false;
    ghost.textContent = n.innerText.trim().slice(0, 65);
    function move(m) {
      ev = m;
      if (!siblings.length || (!moved && Math.abs(m.clientY - e.clientY) < 4))
        return;
      moved = true;
      ghost.hidden = line.hidden = false;
      ghost.style.left =
        clamp(m.clientX + 12, 276, innerWidth - ghost.offsetWidth - 5) + "px";
      ghost.style.top =
        clamp(m.clientY + 14, 4, innerHeight - ghost.offsetHeight - 6) + "px";
      next = siblings.find((a) => {
        const r = rect(a);
        return m.clientY < r.top + r.height / 2;
      });
      const r = rect(next || siblings.at(-1));
      line.style.left = r.left + "px";
      line.style.width = r.width + "px";
      line.style.top = (next ? r.top - 3 : r.bottom + 1) + "px";
    }
    const timer = setInterval(() => {
      if (ev && (ev.clientY < 50 || ev.clientY > innerHeight - 50)) {
        scrollBy(0, ev.clientY < 50 ? -16 : 16);
        move(ev);
      }
    }, 45);
    function end(evt) {
      clearInterval(timer);
      for (let k of ["pointerup", "pointercancel"]) removeEventListener(k, end);
      removeEventListener("pointermove", move);
      dragging = false;
      ghost.hidden = line.hidden = true;
      hovered = null;
      if (moved && evt.type === "pointerup") {
        if (next) next.before(n);
        else siblings.at(-1).after(n);
        done(n);
      } else handles();
    }
    addEventListener("pointermove", move);
    addEventListener("pointerup", end);
    addEventListener("pointercancel", end);
  }
  grip.onpointerdown = id("drag").onpointerdown = itemDrag;

  function begin(snapshotToLoad) {
    if (preview) toggle();
    populateThemes();
    applyRoleStyles();
    if (snapshotToLoad) restore(snapshotToLoad);
    else {
      show(cfg.lang);
      sync();
      select(null);
    }
    historyList = [snapshot()];
    idx = 0;
    last = 0;
    syncHistory();
  }
  begin(session.current);
  return { begin, snapshot };
}
