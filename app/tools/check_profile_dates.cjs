"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const root = path.resolve(__dirname, "../..");
const read = (name) => fs.readFileSync(path.join(root, name), "utf8");
const readJSON = (name) => JSON.parse(read(name));
const versions = require("../assets/js/data-version.js");
const legacyFields = ["period", "period_en", "period_ko", "period_kr"];

function environment(profile = readJSON("data/profile.json"), overrides = {}) {
  const window = {
    SiteDataVersion: versions,
    PublicationBibliography: require("../assets/js/publication-bibliography.js"),
  };
  const fetch = async (name) => ({
    ok: true,
    json: async () => structuredClone(name === "data/profile.json" ? profile : overrides[name] ?? readJSON(name)),
  });
  vm.runInNewContext(read("app/assets/js/data.js"), { window, fetch, Intl, Date, URL });
  return window.SiteData;
}

function loadItem(section, item) {
  const profile = readJSON("data/profile.json");
  profile[section] = [item];
  return environment(profile, section === "education" ? { "data/awards.json": [] } : {}).loadAll();
}

function renderers(D, name) {
  const nodes = new Map();
  const document = {
    querySelector(selector) {
      if (!nodes.has(selector)) nodes.set(selector, { innerHTML: "" });
      return nodes.get(selector);
    },
  };
  const window = { SiteData: D, PublicationCitations: { createClient: () => ({}) } };
  const result = name === "app"
    ? 'renderEducation(); renderExperience(); renderTeaching(); renderAcademicActivities(); renderAwards(); return { periods: [document.querySelector("#education-list").innerHTML, document.querySelector("#experience-list").innerHTML], teaching: document.querySelector("#teaching-list").innerHTML, academic: document.querySelector("#academic_activities-list").innerHTML, awards: document.querySelector("#awards-list").innerHTML };'
    : "return { periods: [renderEducation(), renderExperience()], teaching: renderTeaching(), academic: renderAcademicActivities(), awards: renderAwards() };";
  const source = read(`app/assets/js/${name}.js`);
  const instrumented = source.replace(/  init\(\);\s*\}\(\)\);\s*$/, `
  window.renderProfileDatesForTest = (data, lang, template = "original") => {
    state.data = data;
    state.lang = lang;
    state.template = template;
    ${result}
  };
}());`);
  assert.notEqual(instrumented, source, `${name}: replace startup with a renderer test entry point`);
  vm.runInNewContext(instrumented, { window, document, URL, URLSearchParams, Intl, Date });
  return window.renderProfileDatesForTest;
}

async function main() {
  const D = environment();
  const actual = await D.loadAll();
  const closed = { start_date: "2020-03-31", end_date: "2026-02-28" };
  const open = { start_date: "2026-05-17", end_date: "" };
  for (const lang of ["ko", "en"]) {
    assert.equal(D.profilePeriod(closed, lang), "2020.03.–2026.02.");
    assert.equal(D.profilePeriod(open, lang), `2026.05.–${lang === "ko" ? "현재" : "present"}`);
    assert.equal(D.profilePeriod(closed, lang, "day"), "2020.03.31.–2026.02.28.");
    assert.equal(D.profilePeriod(open, lang, "day"), `2026.05.17.–${lang === "ko" ? "현재" : "present"}`);
  }
  assert.equal(D.profilePeriod(open), "2026.05.–present");

  const reviewDates = ["2026-08-15", "2023-05-02", "2025-07-01"];
  assert.equal(D.academicReviewSummary(reviewDates, "ko"), "3편 (2023.05. – )");
  assert.equal(D.academicReviewSummary(reviewDates, "en"), "3 papers (2023.05. – )");
  assert.equal(D.academicReviewSummary(["2024-02-29"], "en"), "1 paper (2024.02. – )");
  assert.deepEqual(reviewDates, ["2026-08-15", "2023-05-02", "2025-07-01"]);
  const review = { journal_en: "Review journal", journal_ko: "리뷰 저널", completed_dates: reviewDates };
  const reviews = { ...actual, academicActivities: { ...actual.academicActivities, reviews: [review] } };
  for (const [name, templates] of [
    ["app", [undefined]],
    ["cv", ["original", "academic", "institutional", "ledger"]]
  ]) {
    const render = renderers(D, name);
    for (const template of templates) {
      assert.ok(render(reviews, "ko", template).academic.includes("3편 (2023.05. – )"));
      assert.ok(render(reviews, "en", template).academic.includes("3 papers (2023.05. – )"));
    }
  }

  const talk = {
    date: "2025-02-01", event_en: "Invited event", event_ko: "초청 행사", topic_en: "Invited topic", topic_ko: "초청 주제",
    city_en: " City & Borough ", city_ko: "도시", country_en: "Country", country_ko: "국가",
  };
  const legacyTalk = { date: "2025-01-01", event_en: "Legacy event", event_ko: "이전 행사", topic_en: "Legacy topic", topic_ko: "이전 주제" };
  const loadInvitedTalks = (invited_talks) => environment(undefined, {
    "data/academic_activities.json": { ...readJSON("data/academic_activities.json"), invited_talks },
  }).loadAll();
  const talks = await loadInvitedTalks([talk, legacyTalk]);
  assert.equal(D.invitedTalkLocation({ city_en: " City ", city_ko: "  " }, "ko"), "City");
  assert.equal(D.invitedTalkLocation({ country_ko: "국가" }, "en"), "국가");
  assert.equal(D.invitedTalkLocation(legacyTalk, "en"), "");
  for (const field of ["city_en", "city_ko", "country_en", "country_ko"]) {
    await assert.rejects(loadInvitedTalks([{ ...talk, [field]: false }]), new RegExp(`${field} must be a single-line string`));
  }
  const maxLengthCity = "\u{20000}".repeat(2000);
  await loadInvitedTalks([{ ...talk, city_ko: maxLengthCity }]);
  for (const city_ko of [`${maxLengthCity}도`, "도시\n광역권", "도시\u0085광역권", "도시\u2028광역권"]) {
    await assert.rejects(loadInvitedTalks([{ ...talk, city_ko }]), /city_ko must be a single-line string/);
  }
  for (const name of ["app", "cv"]) {
    const render = renderers(D, name);
    assert.match(render(talks, "en").academic, /Invited event<\/h[35]>\s*<p>City &amp; Borough, Country<\/p>\s*<p>Invited topic<\/p>/);
    assert.match(render(talks, "ko").academic, /초청 행사<\/h[35]>\s*<p>도시, 국가<\/p>\s*<p>초청 주제<\/p>/);
    assert.match(render(talks, "en").academic, /Legacy event<\/h[35]>\s*<p>Legacy topic<\/p>/);
  }

  for (const section of ["education", "experience"]) {
    for (const [start_date, end_date] of [
      ["2024-02-29", "2024-03-31"],
      ["2026-05-17", "2026-05-17"],
      ["2026-05-17", ""],
    ]) {
      const loaded = await loadItem(section, { start_date, end_date });
      assert.equal(loaded.profile[section][0].start_date, start_date, "Loading retains the full start date");
      assert.equal(loaded.profile[section][0].end_date, end_date, "Loading retains the full end date");
    }
    await assert.rejects(loadItem(section, { start_date: open.start_date }), /end_date/, "An ongoing item must explicitly store an empty end_date");
    for (const invalid of ["", "2023-02-29", "2026-04-31", "2026-00-01", "2026-13-01", "2026-05", "0000-01-01", " 2026-05-01", "2026-05-01 ", null, false, 20260501]) {
      await assert.rejects(loadItem(section, { start_date: invalid, end_date: "" }), /start_date/);
      if (invalid !== "") {
        await assert.rejects(loadItem(section, { start_date: "0001-01-01", end_date: invalid }), /end_date/);
      }
    }
    await assert.rejects(loadItem(section, { end_date: "2026-05-17" }), /start_date/);
    await assert.rejects(loadItem(section, { start_date: "2026-05-17", end_date: "2026-05-16" }), /end_date/);
    for (const [field, period, expectedEnd] of [
      ["period", "2022.03.–2026.02.", "2026-02-01"],
      ["period_en", "2022.03–Present", ""],
      ["period_ko", "2022.03–현재", ""],
      ["period_kr", "2022.03–현재", ""],
    ]) {
      const loaded = await loadItem(section, { [field]: period });
      const item = loaded.profile[section][0];
      assert.equal(item.start_date, "2022-03-01", "Legacy months become first-of-month dates");
      assert.equal(item.end_date, expectedEnd);
      assert.ok(legacyFields.every((key) => !Object.hasOwn(item, key)), "Loaded records only expose date fields");
    }
    const mixed = await loadItem(section, {
      ...closed,
      period: "1990.01.–1995.01.", period_en: "1990.01–Present", period_ko: "1990.01–현재", period_kr: "1990.01–현재",
    });
    assert.equal(mixed.profile[section][0].start_date, closed.start_date);
    assert.equal(mixed.profile[section][0].end_date, closed.end_date);
    assert.ok(legacyFields.every((key) => !Object.hasOwn(mixed.profile[section][0], key)));
    const markedInvalid = { start_date: "", end_date: "", period: "2022.03.–2026.02." };
    await assert.rejects(loadItem(section, markedInvalid), /start_date/, "Legacy text cannot override explicitly supplied dates");
    for (const item of actual.profile[section]) {
      assert.match(item.start_date, /^\d{4}-\d{2}-\d{2}$/);
      assert.equal(typeof item.end_date, "string");
      assert.ok(legacyFields.every((key) => !Object.hasOwn(item, key)), "Current data stores date fields only");
    }
  }

  const closedItem = {
    ...closed, degree_en: "Degree", degree_ko: "학위", institution_en: "University", institution_ko: "대학교",
    title_en: "Researcher", title_ko: "연구원",
  };
  const openItem = { ...closedItem, ...open };
  const hiddenItem = { ...closedItem, start_date: "1991-09-13", end_date: "1999-12-29", visible_in_CV: false };
  const fixture = { ...actual, profile: { ...actual.profile, education: [closedItem, openItem, hiddenItem], experience: [closedItem, openItem, hiddenItem] } };
  for (const name of ["app", "cv"]) {
    const render = renderers(D, name);
    for (const lang of ["ko", "en"]) {
      for (const html of render(fixture, lang).periods) {
        const text = html.replace(/<[^>]*>/g, "").replace(/\s+/g, "");
        assert.ok(text.includes("2020.03.") && text.includes("2026.02."), `${name}: closed periods show dates`);
        assert.ok(text.includes("2026.05.") && text.includes(lang === "ko" ? "현재" : "present"), `${name}: blank end dates use the selected language`);
        assert.ok(!text.includes("Present"), `${name}: the English current-date label is lowercase`);
        assert.ok(!text.includes("2020-03-31") && !text.includes("2026-02-28"), `${name}: dates use the display format`);
        assert.equal(text.includes("2020.03.31."), name === "cv", `${name}: start days appear in the CV only`);
        assert.equal(text.includes("2026.02.28."), name === "cv", `${name}: end days appear in the CV only`);
        assert.equal(text.includes("2026.05.17."), name === "cv", `${name}: ongoing start days appear in the CV only`);
        assert.equal(text.includes("1991.09."), name === "app", `${name}: CV visibility is preserved`);
      }
    }
  }

  const thesis = {
    ...closedItem, id: "test-thesis", thesis_en: "Visible thesis", thesis_ko: "공개 학위논문",
    degree_en: "Ph.D. in Engineering", degree_ko: "학과 공학박사", advisor_en: "Prof. Kim", advisor_ko: "김 교수",
  };
  assert.equal(D.awardThesisDetails({ ...thesis, degree_ko: "건축학과 박사" }, "ko").description,
    "대학교 박사 학위논문 (지도교수: 김 교수님)");
  const hiddenThesis = { ...thesis, id: "hidden-thesis", thesis_en: "Web-only thesis", thesis_ko: "홈페이지 전용 학위논문", visible_in_CV: false };
  const publication = {
    id: "test-paper", title_en: "Awarded paper", publication_type: "international-journal", author_ids: [actual.people[0].id], topic: "",
  };
  const award = { date: "2026-05-01", title_en: "Award", title_ko: "상장", organization_en: "University", organization_ko: "대학교" };
  const awards = [
    { ...award, publication_id: publication.id },
    { ...award, thesis_id: thesis.id },
    { ...award, thesis_id: hiddenThesis.id },
    { ...award, id: "legacy-award" },
  ];
  const legacyPublication = { ...publication, id: "legacy-paper", award_id: "legacy-award" };
  const anotherLegacyPublication = { ...legacyPublication, id: "another-legacy-paper" };
  const awardProfile = { ...readJSON("data/profile.json"), education: [thesis, hiddenThesis] };
  const awardData = (rows) => environment(awardProfile, {
    "data/awards.json": rows, "data/publications.json": [publication, legacyPublication, anotherLegacyPublication],
  }).loadAll();
  const awarded = await awardData(awards);
  assert.equal(awarded.awards[0].publications[0], awarded.publications[0]);
  assert.equal(awarded.awards[1].thesis, awarded.profile.education[0]);
  assert.equal(awarded.awards[3].publications[0], awarded.publications[1]);
  assert.equal(awarded.awards[3].publications[1], awarded.publications[2]);
  assert.ok(awarded.publications.every((item) => item.hasAward));
  await assert.rejects(awardData([{ ...award, publication_id: "missing-paper" }, awards[3]]), /publication_id.*unknown id/);
  await assert.rejects(awardData([{ ...award, thesis_id: [thesis.id] }, awards[3]]), /thesis_id.*id must be/);
  await assert.rejects(awardData([{ ...award, publication_id: publication.id, thesis_id: thesis.id }, awards[3]]), /specify only one/);
  const cleared = await awardData([{ ...awards[3], publication_id: "", thesis_id: "" }]);
  assert.equal(cleared.awards[0].publications.length, 0);
  assert.equal(cleared.awards[0].thesis, undefined);
  assert.ok(cleared.publications.every((item) => !item.hasAward));
  const withOneReference = await awardData([{ ...awards[1], publication_id: "" }, awards[3]]);
  assert.equal(withOneReference.awards[0].thesis.id, thesis.id);
  await assert.rejects(loadItem("education", { ...closedItem, id: "missing-title", thesis_en: " " }), /id requires a nonblank thesis/);
  for (const name of ["app", "cv"]) {
    const render = renderers(D, name);
    const english = render(awarded, "en").awards;
    const korean = render(awarded, "ko").awards;
    assert.match(english, /<strong>Visible thesis<\/strong>/);
    assert.match(english, /Ph\.D\. thesis, University \(Advisor: Prof\. Kim\)/);
    assert.match(korean, /<strong>공개 학위논문<\/strong>/);
    assert.match(korean, /대학교 공학박사 학위논문 \(지도교수: 김 교수님\)/);
    assert.equal(english.includes("Web-only thesis"), name === "app");
    if (name === "app") {
      assert.deepEqual([...english.matchAll(/aria-controls="(award-details-\d+)"/g)].map((match) => match[1]),
        ["award-details-0", "award-details-1", "award-details-2", "award-details-3"]);
    }
  }

  const legacyCourse = { title_en: "Legacy course", title_ko: "이전 강의", period: "Spring 1998 (intensive)", detail_en: "Original description", detail_ko: "기존 설명" };
  const course = {
    category: "full_time", title_en: "Design & Energy", title_ko: "설계와 에너지", audience_en: "Graduate <students>", audience_ko: "대학원생",
    start_year: "2024", end_year: "", notes_en: ["Envelope modeling", "Design exercise"], notes_ko: ["외피 모델링"]
  };
  const lecturer = { ...course, category: "lecturer", title_en: "Evening seminar", title_ko: "저녁 세미나" };
  const webOnlyCourse = { ...lecturer, title_en: "Web only course", title_ko: "홈페이지 전용 강의", visible_in_CV: false };
  const guest = { ...course, category: "guest", title_en: "Workshop", title_ko: "워크숍", start_year: "2025", end_year: "2025" };
  const combinedCourse = { ...course, detail_en: "Original course detail", detail_ko: "기존 과목 설명" };
  const teaching = [guest, legacyCourse, lecturer, combinedCourse, webOnlyCourse];
  const teachingProfile = { ...readJSON("data/profile.json"), teaching };
  const teachingFixture = await environment(teachingProfile).loadAll();
  assert.equal(JSON.stringify(teachingFixture.profile.teaching), JSON.stringify(teaching), "Teaching load preserves legacy and structured source fields");
  assert.equal(D.teachingPresentation({ ...course, end_year: "2026" }).period, "2024 – 2026");
  assert.equal(D.teachingPresentation({ ...course, start_year: "" }).period, "");
  assert.equal(D.teachingPresentation(guest).period, "2025");
  assert.equal(D.teachingPresentation({ ...course, title_ko: " " }, "ko").title, course.title_en);
  assert.equal(D.teachingPresentation({ ...combinedCourse, notes_ko: [] }, "ko").description, "기존 과목 설명");
  assert.equal(D.teachingPresentation({ ...combinedCourse, notes_ko: [], detail_ko: "" }, "ko").description,
    "Envelope modeling Design exercise Original course detail");
  for (const invalid of [
    { ...course, category: "unknown" }, { ...course, category: "" }, { ...course, notes_en: [42] },
    { ...course, start_year: "0000" }, { ...course, start_year: 2024 }, { ...course, end_year: "2023" },
    { ...course, start_year: "", end_year: "2025" }
  ]) {
    await assert.rejects(loadItem("teaching", invalid), /profile.json teaching/);
  }
  const teachingLabels = {
    ko: ["전임교원", "시간강사", "초청강의/워크숍"],
    en: ["Full-Time Faculty", "Part-Time Lecturer", "Guest Lectures &amp; Workshops"],
  };
  for (const name of ["app", "cv"]) {
    const render = renderers(D, name);
    for (const lang of ["ko", "en"]) {
      const { teaching: html } = render(teachingFixture, lang);
      assert.deepEqual([...html.matchAll(/data-teaching-category="([^"]*)"/g)].map((match) => match[1]), ["full_time", "lecturer", "guest", ""]);
      for (const label of teachingLabels[lang]) assert.ok(html.includes(label), label);
      for (const label of teachingLabels[lang === "ko" ? "en" : "ko"]) assert.ok(!html.includes(label), label);
      assert.equal(html.includes(lang === "ko" ? "홈페이지 전용 강의" : "Web only course"), name === "app");
      assert.match(html, /Spring 1998\s*<\/span>\s*<span class="period-part">\(intensive\)/);
      assert.doesNotMatch(html, /<(?:ul|li)\b/);
      if (lang === "ko") {
        assert.match(html, /<h[45][^>]*>설계와 에너지 <span class="(?:cv-)?teaching-audience">대학원생<\/span><\/h[45]>/);
        for (const text of ["<p>외피 모델링 기존 과목 설명</p>", "2024 – 현재", "<p>기존 설명</p>"]) assert.ok(html.includes(text), text);
        assert.ok(!html.includes("Design exercise"));
      } else {
        assert.match(html, /<h[45][^>]*>Design &amp; Energy <span class="(?:cv-)?teaching-audience">Graduate &lt;students&gt;<\/span><\/h[45]>/);
        for (const text of ["<p>Envelope modeling Design exercise Original course detail</p>", "2024 – present", "<p>Original description</p>"]) assert.ok(html.includes(text), text);
      }
    }
  }
  console.log("Profile dates and links: degree and experience dates, award references, invited-talk locations, grouped teaching and legacy fields checked.");
}

main().catch((error) => { console.error(error); process.exitCode = 1; });
