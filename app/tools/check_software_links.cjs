"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const root = path.resolve(__dirname, "../..");
const versions = require("../assets/js/data-version.js");
const source = fs.readFileSync(path.join(root, "app/assets/js/data.js"), "utf8");
const readJSON = (name) => JSON.parse(fs.readFileSync(path.join(root, name), "utf8"));

async function main() {
  const url = "https://example.org/docs";
  const links = [
    url,
    { url, label: "Documentation" },
    { url, label: "Shared", label_en: "Old English", label_ko: "기존 국문", extension: true },
    { url, label_en: "English fallback", label_ko: "기존 국문" },
    { url, label: " ", label_en: "", label_ko: "국문 대체값" },
    { url, label_en: "", label_ko: "" },
  ];
  const software = versions.decode(readJSON("data/software.json"), "software.json", { collection: true }).data;
  software[0].links = links;
  const raw = JSON.stringify(software);
  const window = {
    SiteDataVersion: versions,
    PublicationBibliography: require("../assets/js/publication-bibliography.js"),
  };
  const fetch = async (name) => ({
    ok: true,
    json: async () => structuredClone(name === "data/software.json" ? software : readJSON(name)),
  });
  vm.runInNewContext(source, { window, fetch, Intl, Date, URL });
  const D = window.SiteData;

  const loaded = await D.loadAll();
  const loadedLinks = loaded.software[0].links;
  assert.equal(JSON.stringify(software), raw, "loading must not mutate source data");
  assert.equal(loadedLinks[0], url);
  assert.equal(loadedLinks[2].extension, true);
  for (const link of loadedLinks.slice(1)) {
    assert.equal(Object.hasOwn(link, "label_en"), false);
    assert.equal(Object.hasOwn(link, "label_ko"), false);
  }
  const expected = ["Documentation", "Shared", "English fallback", "국문 대체값"];
  for (const lang of ["en", "ko"]) {
    const result = D.softwareLinks(loaded.software[0], lang).map(({ label }) => label);
    assert.deepEqual(Array.from(result.slice(1, 5)), expected);
    assert.equal(result[0], lang === "ko" ? "웹페이지" : "Webpage");
    assert.equal(result[5], result[0]);
    assert.equal(D.softwareLinkInfo(links[2], lang).label, "Shared");
    assert.equal(D.softwareLinkInfo("https://github.com/example/repo", lang).label, "GitHub");
    assert.equal(D.softwareLinkInfo("javascript:alert(1)", lang), null);
  }
  console.log("Software links: shared display names, read-time legacy normalization, URL and automatic labels checked.");
}

main().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
