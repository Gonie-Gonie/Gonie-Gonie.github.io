"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const root = path.resolve(__dirname, "../..");
const versions = require("../assets/js/data-version.js");
const inline = require("../assets/js/inline-markdown.js");
const source = fs.readFileSync(path.join(root, "app/assets/js/data.js"), "utf8");
const readJSON = (name) => JSON.parse(fs.readFileSync(path.join(root, name), "utf8"));
const plain = (value) => JSON.parse(JSON.stringify(value));

function environment(overrides) {
  const window = {
    SiteDataVersion: versions,
    PublicationBibliography: require("../assets/js/publication-bibliography.js"),
  };
  const fetch = async (name) => ({
    ok: true,
    json: async () => structuredClone(Object.hasOwn(overrides, name) ? overrides[name] : readJSON(name)),
  });
  vm.runInNewContext(source, { window, fetch, Intl, Date, URL });
  return window.SiteData;
}

function checkInlineMarkdown() {
  const script = "inline-markdown.js";
  assert.equal(fs.readFileSync(path.join(root, "editor/cmd/editor/frontend/dist", script), "utf8"),
    fs.readFileSync(path.join(root, "app/assets/js", script), "utf8"));
  assert.deepEqual(inline("**강조**와 *기울임*, ++밑줄++"), {
    html: "<strong>강조</strong>와 <em>기울임</em>, <u>밑줄</u>",
    text: "강조와 기울임, 밑줄"
  });
  assert.equal(inline("__bold__ _text_").html, "<strong>bold</strong> <em>text</em>");
  assert.equal(inline("<u>text</u>").html, "&lt;u&gt;text&lt;/u&gt;");
  assert.deepEqual(inline("~~old~~ CO~2~ m^2^"), {
    html: "<del>old</del> CO<sub>2</sub> m<sup>2</sup>",
    text: "old CO2 m2"
  });
  assert.equal(inline("~~**CO~2~**~~ m^−2^", { bold: true }).html, "<del>CO<sub>2</sub></del> m<sup>−2</sup>");
  assert.equal(inline("`**x** [a](https://example.org) <img>`").html, "<code>**x** [a](https://example.org) &lt;img&gt;</code>");
  assert.equal(inline("**예1 **예2").html, "**예1 **예2");
  assert.equal(inline("\\**예시\\** ++적용++").html, "**예시** <u>적용</u>");
  assert.equal(inline("\\~~a\\~~ \\~x\\~ \\^2\\^ \\`code\\`").html, "~~a~~ ~x~ ^2^ `code`");
  const raw = "**예1**   **예2** [주소](https://example.org)\n`x` <img>";
  assert.deepEqual(inline("\\raw " + raw, { bold: true }), {
    text: raw,
    html: '<span class="inline-raw">' + raw.replace("<img>", "&lt;img&gt;") + "</span>"
  });
  assert.equal(inline("**one *two***").html, "<strong>one <em>two</em></strong>");
  assert.equal(inline("**one** ***two*** ++three++", { bold: true }).html, "one <em>two</em> <u>three</u>");
  const url = "https://example.org/x_(y)?q=a_b_c&n=1";
  const link = inline(`[**연구** *자료*](${url})`, { bold: true });
  assert.equal(link.text, "연구 자료");
  assert.equal(link.html, '<a class="inline-link" href="https://example.org/x_(y)?q=a_b_c&amp;n=1" target="_blank" rel="noopener noreferrer">연구 <em>자료</em></a>');
  assert.equal(inline(`[](${url})`).text, url);
  assert.equal(inline(`<${url}>`).html, "&lt;https://example.org/x_(y)?q=a_b_c&amp;n=1&gt;");
  assert.equal(inline(`[CO~2~](${url})`, { preview: true }).html, '<span class="cv-preview-link">CO<sub>2</sub></span>');
  assert.equal(inline(`[자료](${url})`, { preview: true }).html, '<span class="cv-preview-link">자료</span>');
  assert.equal(inline("\\*literal\\*").html, "*literal*");
  for (const plain of ["CO2_mass_flow C++ 2 * 3", "**unfinished", "# Title\n- item", "![photo](https://example.org/photo.png)",
    "[bad](javascript:alert(1))", "[bad](data:text/html,test)", "[bad](file:///secret)", "[bad](https://)"]) {
    assert.equal(inline(plain).html, plain);
  }
  assert.equal(inline("<script>alert(1)</script>").html, "&lt;script&gt;alert(1)&lt;/script&gt;");
  assert.doesNotMatch(inline('[<img src=x onerror=alert(1)>](https://example.org/)').html, /<img/i);
}

async function main() {
  checkInlineMarkdown();
  for (const collection of ["projects", "software"]) {
    const file = `data/${collection}.json`;
    const render = collection === "projects" ? "projectNotes" : "softwareNotes";
    for (const [englishCount, koreanCount] of [[1, 3], [3, 1]]) {
      const items = versions.decode(readJSON(file), file, { collection: true }).data;
      const english = Array.from({ length: englishCount }, (_, index) => `English description ${index + 1}`);
      const korean = Array.from({ length: koreanCount }, (_, index) => `Korean description ${index + 1}`);
      Object.assign(items[0], { notes_en: english, notes_kr: korean });
      const before = JSON.stringify(items);
      const D = environment({ [file]: items });
      const loaded = (await D.loadAll())[collection][0];
      assert.deepEqual(plain(loaded.notes_en), english);
      assert.deepEqual(plain(loaded.notes_kr), korean);
      assert.deepEqual(plain(D[render](loaded, "en")), [...english, ...korean.slice(english.length)], `${collection}: all English notes retain their order`);
      assert.deepEqual(plain(D[render](loaded, "ko")), [...korean, ...english.slice(korean.length)], `${collection}: all Korean notes retain their order`);
      assert.equal(JSON.stringify(items), before, "Loading never pads or truncates source arrays");

      const longer = englishCount > koreanCount ? "notes_en" : "notes_kr";
      for (const invalid of ["", " ", null, 42]) {
        const invalidItems = structuredClone(items);
        invalidItems[0][longer][invalidItems[0][longer].length - 1] = invalid;
        await assert.rejects(environment({ [file]: invalidItems }).loadAll(), /notes_(en|kr)/);
      }
      for (const language of ["notes_en", "notes_kr"]) {
        const invalidItems = structuredClone(items);
        invalidItems[0][language] = [];
        await assert.rejects(environment({ [file]: invalidItems }).loadAll(), /non-empty array/);
      }
    }

    const loadNotes = async (notes_en, notes_kr) => {
      const items = versions.decode(readJSON(file), file, { collection: true }).data;
      Object.assign(items[0], { notes_en, notes_kr });
      const data = environment({ [file]: items });
      return { data, item: (await data.loadAll())[collection][0] };
    };
    const english = ["First English", "", "Third English"];
    const korean = ["", "둘째", "셋째"];
    const { data, item } = await loadNotes(english, korean);
    assert.deepEqual(plain(item.notes_en), english, `${collection}: preserve English position placeholders`);
    assert.deepEqual(plain(item.notes_kr), korean, `${collection}: preserve Korean position placeholders`);
    assert.deepEqual(plain(data[render](item, "en")), ["First English", "둘째", "Third English"]);
    assert.deepEqual(plain(data[render](item, "ko")), ["First English", "둘째", "셋째"]);

    const englishOnly = await loadNotes(["Only English", "More English"], [""]);
    assert.deepEqual(plain(englishOnly.data[render](englishOnly.item, "ko")), ["Only English", "More English"]);
    const koreanOnly = await loadNotes(["", ""], ["한국어만", "한국어 설명"]);
    assert.deepEqual(plain(koreanOnly.data[render](koreanOnly.item, "en")), ["한국어만", "한국어 설명"]);

    await assert.rejects(loadNotes(["First", ""], ["첫째", ""]), /text in at least one language at position 2/);
    await assert.rejects(loadNotes([" \t"], ["첫째"]), /notes_en\[0\] must be text or an empty string/);
    const maxNotes = Array(100).fill("Description");
    await loadNotes(maxNotes, [""]);
    await assert.rejects(loadNotes([...maxNotes, "Too many"], [""]), /at most 100 strings/);
  }

  const D = environment({});
  for (const lang of ["en", "ko"]) {
    const other = lang === "en" ? "ko" : "en";
    const media = { [`caption_${lang}`]: "  ", [`caption_${other}`]: "Only caption" };
    const file = "data/projects.json";
    const projects = versions.decode(readJSON(file), file, { collection: true }).data;
    projects[0].media = [{ ...media, src: "image.png" }];
    const project = (await environment({ [file]: projects }).loadAll()).projects[0];
    assert.equal(D.pick(project.media[0], "caption", lang), "Only caption");
    assert.equal(D.pick({ [`label_${other}`]: "Topic" }, "label", lang), "Topic");
    assert.match(D.educationThesisHTML({ [`thesis_${other}`]: "Thesis title" }, lang), /Thesis title/);
    assert.match(D.personNotesHTML({ notes_en: ["First", ""], notes_ko: ["", "둘째"] }, lang), /First.*둘째/);
  }

  const publicationNotes = [
    [{}, "", ""],
    [{ note: " Legacy note " }, "Legacy note", "Legacy note"],
    [{ note: "Legacy", note_en: " English ", note_ko: " 한국어 " }, "English", "한국어"],
    [{ note_en: "English", note_ko: "" }, "English", "English"],
    [{ note_en: "  ", note_ko: "한국어" }, "한국어", "한국어"],
    [{ note: "Old note", note_en: "", note_ko: "" }, "", ""],
    [{ note: "Old note", note_ko: "" }, "", ""],
  ];
  for (const [paper, english, korean] of publicationNotes) {
    assert.equal(D.publicationNote(paper, "en"), english);
    assert.equal(D.publicationNote(paper, "ko"), korean);
  }

  const publicationFile = "data/publications.json";
  const papers = versions.decode(readJSON(publicationFile), publicationFile, { collection: true }).data;
  Object.assign(papers[0], { note: "Old note", note_en: "", note_ko: "한국어" });
  const loaded = (await environment({ [publicationFile]: papers }).loadAll()).publications[0];
  assert.equal(D.publicationNote(loaded, "en"), "한국어");
  for (const field of ["note", "note_en", "note_ko"]) {
    const invalid = structuredClone(papers);
    invalid[0][field] = false;
    await assert.rejects(environment({ [publicationFile]: invalid }).loadAll(), new RegExp(`${field} must be a string`));
  }
  console.log("Content notes: paired project/software notes and bilingual publication notes, including legacy fallbacks and explicit empty values, passed.");
}

main().catch((error) => { console.error(error); process.exitCode = 1; });
