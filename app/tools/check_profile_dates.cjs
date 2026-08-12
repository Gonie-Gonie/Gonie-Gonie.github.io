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
    ? 'renderEducation(); renderExperience(); renderTeaching(); renderAcademicActivities(); renderAwards(); renderCertifications(); return { periods: [document.querySelector("#education-list").innerHTML, document.querySelector("#experience-list").innerHTML], teaching: document.querySelector("#teaching-list").innerHTML, academic: document.querySelector("#academic_activities-list").innerHTML, awards: document.querySelector("#awards-list").innerHTML, certifications: document.querySelector("#certifications-list").innerHTML };'
    : "return { periods: [renderEducation(), renderExperience()], teaching: renderTeaching(), academic: renderAcademicActivities(), awards: renderAwards(), certifications: renderCertifications() };";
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
  for (const [period, lines] of [
    ["2026.05.–현재", ["2026.05.", "현재"]],
    ["2020.03.31.–2026.02.28.", ["2020.03.31.", "2026.02.28."]],
    ["2022–2025 (8 semesters)", ["2022", "2025 (8 semesters)"]],
    ["2026-05-17", ["2026-05-17"]],
    ["Spring 1998 (intensive)", ["Spring 1998 (intensive)"]],
    ["3편 (2023.05. – )", ["3편 (2023.05. – )"]],
    ["Spring – Fall 2024", ["Spring – Fall 2024"]]
  ]) {
    assert.deepEqual(Array.from(D.periodLines(period)), lines);
    const html = D.periodColumnHTML(period);
    assert.equal([...html.matchAll(/class="period-column-line"/g)].length, lines.length);
    assert.equal([...html.matchAll(/class="period-column-separator" aria-hidden="true">–</g)].length, lines.length - 1);
  }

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

  const reviewOrder = [
    { journal_en: "Review oldest", journal_ko: "리뷰 가장 이전", completed_dates: ["2026-12-31", "2023-05-02"] },
    { journal_en: "Review earlier day", journal_ko: "리뷰 월중 이전", completed_dates: ["2026-02-01"] },
    { journal_en: "Review tied first", journal_ko: "리뷰 동률 첫째", completed_dates: ["2026-08-01", "2026-02-18"] },
    { journal_en: "Review hidden newest", journal_ko: "리뷰 CV 숨김", completed_dates: ["2026-04-01"], visible_in_CV: false },
    { journal_en: "Review tied second", journal_ko: "리뷰 동률 둘째", completed_dates: ["2026-02-18"] },
    { journal_en: "Review newest", journal_ko: "리뷰 최신", completed_dates: ["2026-03-01"] },
    { journal_en: "Review missing dates", journal_ko: "리뷰 날짜 없음", completed_dates: [] },
  ];
  const expectedReviewOrder = [3, 5, 2, 4, 1, 0, 6];
  const reviewSnapshot = structuredClone(reviewOrder);
  assert.deepEqual(Array.from(D.academicReviewsByFirstDate(reviewOrder), (item) => reviewOrder.indexOf(item)), expectedReviewOrder);
  assert.deepEqual(reviewOrder, reviewSnapshot, "Sorting reviews must preserve the original records and dates");
  assert.equal(D.academicReviewSummary(undefined, "ko"), "0편");
  const orderedTalks = [
    { date: "2020-01-01", event_en: "Talk earlier first", event_ko: "초청 이전 첫째", topic_en: "Topic A", topic_ko: "주제 A" },
    { date: "2026-01-01", event_en: "Talk later second", event_ko: "초청 최신 둘째", topic_en: "Topic B", topic_ko: "주제 B" },
  ];
  const orderedReviews = { ...actual, academicActivities: { ...actual.academicActivities, reviews: reviewOrder, invited_talks: orderedTalks } };
  for (const [name, templates] of [
    ["app", [undefined]],
    ["cv", ["original", "academic", "institutional", "ledger"]]
  ]) {
    const render = renderers(D, name);
    for (const template of templates) {
      for (const lang of ["ko", "en"]) {
        const html = render(orderedReviews, lang, template).academic;
        const names = expectedReviewOrder.filter((index) => name === "app" || reviewOrder[index].visible_in_CV !== false)
          .map((index) => reviewOrder[index][`journal_${lang}`]);
        let previous = -1;
        for (const label of names) {
          const position = html.indexOf(label);
          assert.ok(position > previous, `${name}/${lang}/${template}: ${label} appears in earliest-review descending order`);
          previous = position;
        }
        assert.equal(html.includes(reviewOrder[3][`journal_${lang}`]), name === "app");
        assert.ok(html.indexOf(orderedTalks[0][`event_${lang}`]) < html.indexOf(orderedTalks[1][`event_${lang}`]), "Other academic activity order must be preserved");
      }
    }
  }
  assert.deepEqual(reviewOrder, reviewSnapshot, "Rendering must preserve the source review order and dates");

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
    const topic = name === "cv" ? '<p class="cv-invited-talk-topic">' : "<p>";
    const templates = name === "cv" ? ["original", "academic", "institutional", "ledger"] : [undefined];
    for (const template of templates) {
      const date = template === "institutional" ? "\\s*<time\\b[^>]*>[\\s\\S]*?</time>" : "";
      assert.match(render(talks, "en", template).academic, new RegExp(`Invited event</h[35]>${date}\\s*<p>City &amp; Borough, Country</p>\\s*${topic}Invited topic</p>`));
      assert.match(render(talks, "ko", template).academic, new RegExp(`초청 행사</h[35]>${date}\\s*<p>도시, 국가</p>\\s*${topic}초청 주제</p>`));
      assert.match(render(talks, "en", template).academic, new RegExp(`Legacy event</h[35]>${date}\\s*${topic}Legacy topic</p>`));
    }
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
    { ...award, publication_id: publication.id, pdf: "test award.pdf" },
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
  assert.equal(awarded.awards[0].pdf, "test award.pdf");
  await assert.rejects(awardData([{ ...award, pdf: "../invalid.pdf" }]), /pdf must be a PDF filename/);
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
      for (const html of [english, korean]) assert.match(html, /href="data\/document\/test%20award\.pdf"/);
    }
  }

  const certification = {
    date: "2026-05-01", name_en: "Example certification", name_ko: "예시 자격",
    issuer_en: "Certification issuer", issuer_ko: "예시 발급기관",
  };
  for (const legacyPDF of [undefined, "", "example.pdf", "../invalid.pdf", false, null]) {
    const legacy = { ...certification, pdf: legacyPDF };
    const loaded = await loadItem("certifications", legacy);
    assert.ok(!Object.hasOwn(loaded.profile.certifications[0], "pdf"));
    assert.deepEqual(JSON.parse(JSON.stringify(loaded.profile.certifications[0])), certification);
    // Renderers must also ignore the old field when supplied with unnormalized data.
    const fixture = { ...loaded, profile: { ...loaded.profile, certifications: [legacy] } };
    for (const name of ["app", "cv"]) {
      const render = renderers(D, name);
      for (const lang of ["en", "ko"]) {
        const html = render(fixture, lang).certifications;
        assert.ok(html.includes(certification[`name_${lang}`]));
        assert.ok(html.includes(certification[`issuer_${lang}`]));
        assert.ok(html.includes(certification.date));
        assert.doesNotMatch(html, /has-document|document-action|\.pdf|data\/document/);
      }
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
  const legacyGuest = { ...legacyCourse, category: "guest", title_en: "Legacy workshop", title_ko: "기존 워크숍" };
  const combinedCourse = { ...course, detail_en: "Original course detail", detail_ko: "기존 과목 설명" };
  const training = {
    category: "professional_training", title_en: "Simulation for practitioners", title_ko: "실무 시뮬레이션 교육",
    audience_en: "Industry professionals", audience_ko: "업계 실무자",
    location_en: "Seoul Station <room A>", location_ko: "서울역 & 교육장",
    participant_count: 56,
    start_date: "2024-02-29", end_date: "2024-03-02",
    notes_en: ["Simulation <exercises>", "  ", "Energy assessment"], notes_ko: ["시뮬레이션 & 실습", "부하 계산", ""]
  };
  const { participant_count: _count, ...trainingWithoutCount } = training;
  const sameDayTraining = { ...training, title_en: "Single-day training", title_ko: "하루 교육", participant_count: 1, location_en: "Daejeon Station", location_ko: "대전역", audience_en: "", audience_ko: "", start_date: "2026-05-17", end_date: "2026-05-17" };
  const singleTraining = { ...trainingWithoutCount, title_en: "Single event training", title_ko: "단일 행사 교육", location_en: "", location_ko: "", audience_en: "", audience_ko: "", start_date: "2026-05-18", end_date: "", notes_en: [], notes_ko: [] };
  const webOnlyTraining = { ...training, title_en: "Web-only training", title_ko: "홈페이지 전용 실무교육", visible_in_CV: false };
  const datedGuest = { ...trainingWithoutCount, category: "guest", title_en: "Dated invited lecture", title_ko: "날짜 기반 초청 강의", start_date: "2026-01-02", end_date: "2026-01-04", notes_en: ["Lecture <topic>", "Discussion"], notes_ko: ["강의 & 주제", "토론"] };
  const singleGuest = { ...datedGuest, title_en: "One-language lecture", title_ko: "한 언어 강의", start_date: "2026-01-05", end_date: "", notes_en: [], notes_ko: ["국문만 입력된 설명", "두 번째 설명"] };
  const sameDayGuest = { ...datedGuest, start_date: "2026-01-06", end_date: "2026-01-06" };
  const { end_date: _unused, ...missingEndGuest } = { ...datedGuest, start_date: "2026-01-07" };
  const teaching = [training, datedGuest, singleGuest, sameDayGuest, legacyCourse, lecturer, combinedCourse, webOnlyCourse, sameDayTraining, singleTraining, webOnlyTraining];
  const teachingProfile = { ...readJSON("data/profile.json"), teaching };
  const teachingFixture = await environment(teachingProfile).loadAll();
  assert.equal(JSON.stringify(teachingFixture.profile.teaching), JSON.stringify(teaching), "Teaching load preserves legacy and structured source fields");
  assert.deepEqual(Array.from(D.teachingGroups(teaching).find((group) => group.category === "professional_training").items), [singleTraining, sameDayTraining, training, webOnlyTraining]);
  assert.deepEqual(Array.from(D.teachingGroups(teaching).find((group) => group.category === "guest").items), [sameDayGuest, singleGuest, datedGuest]);
  assert.equal(JSON.stringify(teachingFixture.profile.teaching), JSON.stringify(teaching), "Teaching sort does not change source order");
  assert.deepEqual(Array.from(D.teachingGroups([course, { ...course, start_year: "2026" }])[0].items, (item) => item.start_year), ["2026", "2024"]);
  assert.equal(D.teachingPresentation({ ...course, end_year: "2026" }).period, "2024 – 2026");
  assert.equal(D.teachingPresentation({ ...course, start_year: "" }).period, "");
  assert.equal(D.teachingPresentation(guest).period, "");
  assert.equal(D.teachingPresentation(legacyGuest).period, "");
  for (const lang of ["ko", "en"]) {
    assert.equal(D.teachingPresentation(training, lang).period, "2024-02-29 – 2024-03-02");
    assert.equal(D.teachingPresentation(sameDayTraining, lang).period, "2026-05-17");
    assert.equal(D.teachingPresentation(singleTraining, lang).period, "2026-05-18");
    assert.equal(D.teachingPresentation(datedGuest, lang).period, "2026-01-02 – 2026-01-04");
    assert.equal(D.teachingPresentation(singleGuest, lang).period, "2026-01-05");
    assert.equal(D.teachingPresentation(sameDayGuest, lang).period, "2026-01-06");
    assert.equal(D.teachingPresentation(course, lang).period, `2024 – ${lang === "ko" ? "현재" : "present"}`);
  }
  assert.equal(D.teachingPresentation({ ...training, title_ko: "", audience_ko: "", notes_ko: [] }, "ko").title, training.title_en);
  assert.equal(D.teachingPresentation({ ...training, title_ko: "", audience_ko: "", notes_ko: [] }, "ko").audience, training.audience_en);
  assert.deepEqual(Array.from(D.teachingPresentation({ ...training, title_ko: "", audience_ko: "", notes_ko: [] }, "ko").notes), ["Simulation <exercises>", "Energy assessment"]);
  assert.deepEqual(Array.from(D.teachingPresentation(training, "en").notes), ["Simulation <exercises>", "부하 계산", "Energy assessment"]);
  assert.deepEqual(Array.from(D.teachingPresentation(training, "ko").notes), ["시뮬레이션 & 실습", "부하 계산", "Energy assessment"]);
  assert.deepEqual(Array.from(D.teachingPresentation({ ...training, detail_ko: "기존 실무교육 설명" }, "ko").notes), ["시뮬레이션 & 실습", "부하 계산", "Energy assessment", "기존 실무교육 설명"]);
  assert.equal(D.teachingPresentation(training, "en").description, "");
  assert.deepEqual(Array.from(D.teachingPresentation(singleGuest, "en").notes), singleGuest.notes_ko);
  assert.deepEqual(Array.from(D.teachingPresentation(singleTraining, "ko").notes), []);
  assert.deepEqual(Array.from(D.teachingPresentation(course, "en").notes), []);
  assert.equal(D.teachingPresentation(training, "ko").metadata, "서울역 & 교육장");
  assert.equal(D.teachingPresentation(training, "en").metadata, "Seoul Station <room A>");
  assert.equal(D.teachingPresentation(training, "ko").audienceLine, "[56명] 업계 실무자");
  assert.equal(D.teachingPresentation(training, "en").audienceLine, "[56 participants] Industry professionals");
  assert.equal(D.teachingPresentation(trainingWithoutCount, "ko").audienceLine, "업계 실무자");
  assert.equal(D.teachingPresentation({ ...training, audience_ko: " " }, "ko").audienceLine, "[56명] Industry professionals");
  assert.equal(D.teachingPresentation(sameDayTraining, "en").audienceLine, "[1 participant]");
  assert.equal(D.teachingPresentation(sameDayTraining, "ko").audienceLine, "[1명]");
  assert.equal(D.teachingPresentation(singleTraining, "en").audienceLine, "");
  assert.equal(D.teachingPresentation({ ...training, location_ko: " " }, "ko").location, training.location_en);
  assert.equal(D.teachingPresentation({ ...training, location_en: "" }, "en").location, training.location_ko);
  assert.equal(D.teachingPresentation({ ...training, location_en: "", location_ko: "" }, "ko").metadata, "");
  assert.equal(D.teachingPresentation(sameDayTraining, "ko").metadata, "대전역");
  assert.equal(D.teachingPresentation(singleTraining, "en").metadata, "");
  assert.equal(D.teachingPresentation(datedGuest, "ko").metadata, training.audience_ko);
  assert.equal(D.teachingPresentation(datedGuest, "ko").audienceLine, "");
  await loadItem("teaching", trainingWithoutCount);
  await loadItem("teaching", { ...training, participant_count: Number.MAX_SAFE_INTEGER });
  for (const count of [0, -1, 0.5, "56", "", null, true, Number.MAX_SAFE_INTEGER + 1]) {
    await assert.rejects(loadItem("teaching", { ...training, participant_count: count }), /participant_count/);
  }
  const { location_ko: _locationKO, location_en: _locationEN, ...trainingWithoutLocation } = training;
  await loadItem("teaching", trainingWithoutLocation);
  await loadItem("teaching", { ...training, location_en: "", location_ko: "" });
  await loadItem("teaching", { ...training, start_year: "", end_year: "" });
  await loadItem("teaching", { ...datedGuest, start_year: "", end_year: "" });
  for (const item of [training, datedGuest]) {
    await loadItem("teaching", { ...item, notes_en: [], notes_ko: [] });
    await loadItem("teaching", { ...item, notes_en: ["  ", "English only"], notes_ko: ["국문만", ""] });
    await loadItem("teaching", { ...item, notes_en: ["English", "Extra bullet"], notes_ko: ["국문"] });
    for (const invalid of [
      { notes_en: [" "], notes_ko: [] }, { notes_en: ["First", ""], notes_ko: ["첫 번째", " "] },
      { notes_en: [42] }, { notes_ko: null }, { notes_ko: "Description" }
    ]) {
      await assert.rejects(loadItem("teaching", { ...item, ...invalid }), /profile.json teaching/);
    }
  }
  for (const invalid of [guest, legacyGuest, missingEndGuest]) {
    await assert.rejects(loadItem("teaching", invalid), /profile.json teaching/);
  }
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
  for (const invalid of [
    { start_date: undefined }, { start_date: "" }, { start_date: "2024-02" }, { start_date: 2024 },
    { start_date: "2024-02-30" }, { start_date: " 2024-02-29" }, { start_date: "0000-02-29" },
    { end_date: undefined }, { end_date: false }, { end_date: null }, { end_date: "2024-03-02 " },
    { end_date: "2024-02-28" }, { end_date: "2026-02-29" }, { start_year: "2024" }, { end_year: "2024" },
    { location_en: false }, { location_ko: null }, { location_en: ["서울역"] },
  ]) {
    await assert.rejects(loadItem("teaching", { ...training, ...invalid }), /profile.json teaching/);
  }
  for (const invalid of [
    { start_date: undefined }, { start_date: "" }, { start_date: "2026-01" }, { start_date: 2026 },
    { start_date: "2026-02-29" }, { start_date: " 2026-01-01" }, { start_date: "0000-01-01" },
    { end_date: undefined }, { end_date: false }, { end_date: null }, { end_date: "2026-01-04 " },
    { end_date: "2026-01-01" }, { end_date: "2026-02-30" }, { start_year: "2026" }, { end_year: "2026" },
  ]) {
    await assert.rejects(loadItem("teaching", { ...datedGuest, ...invalid }), /profile.json teaching/);
  }
  const teachingLabels = {
    ko: ["전임교원", "시간강사", "초청 강의", "실무 교육"],
    en: ["Full-Time Faculty", "Part-Time Lecturer", "Invited Lectures", "Professional Training"],
  };
  for (const name of ["app", "cv"]) {
    const render = renderers(D, name);
    for (const lang of ["ko", "en"]) {
      const { teaching: html } = render(teachingFixture, lang);
      assert.deepEqual([...html.matchAll(/data-teaching-category="([^"]*)"/g)].map((match) => match[1]), ["full_time", "lecturer", "guest", "", "professional_training"]);
      for (const label of teachingLabels[lang]) assert.ok(html.includes(label), label);
      for (const label of teachingLabels[lang === "ko" ? "en" : "ko"]) assert.ok(!html.includes(label), label);
      assert.equal(html.includes(lang === "ko" ? "홈페이지 전용 강의" : "Web only course"), name === "app");
      assert.match(html, /Spring 1998\s*<\/span>\s*<span class="period-part">\(intensive\)/);
      const annualHtml = html.slice(0, html.indexOf('data-teaching-category="guest"'));
      const legacyHtml = html.slice(html.indexOf('data-teaching-category=""'), html.indexOf('data-teaching-category="professional_training"'));
      assert.doesNotMatch(annualHtml + legacyHtml, /<(?:ul|li)\b/);
      assert.doesNotMatch(html, /(?:워크숍|Workshops)/);
      if (lang === "ko") {
        assert.match(html, /<h[45][^>]*>설계와 에너지 <span class="(?:cv-)?teaching-audience">대학원생<\/span><\/h[45]>/);
        for (const text of ["<p>외피 모델링 기존 과목 설명</p>", "2024 – 현재", "<p>기존 설명</p>"]) assert.ok(html.includes(text), text);
        assert.ok(!html.includes("Design exercise"));
      } else {
        assert.match(html, /<h[45][^>]*>Design &amp; Energy <span class="(?:cv-)?teaching-audience">Graduate &lt;students&gt;<\/span><\/h[45]>/);
        for (const text of ["<p>Envelope modeling Design exercise Original course detail</p>", "2024 – present", "<p>Original description</p>"]) assert.ok(html.includes(text), text);
      }
      for (const template of name === "app" ? [undefined] : ["original", "academic", "institutional", "ledger"]) {
        const rendered = render(teachingFixture, lang, template).teaching;
        const trainingHtml = rendered.slice(rendered.indexOf('data-teaching-category="professional_training"'));
        const expected = D.teachingPresentation(training, lang);
        const metadataHTML = lang === "ko" ? "서울역 &amp; 교육장" : "Seoul Station &lt;room A&gt;";
        assert.match(trainingHtml, new RegExp(`<h[45][^>]*>${expected.title} <span class="(?:cv-)?teaching-audience">${metadataHTML}</span></h[45]>`));
        const audienceClass = name === "app" ? "teaching-audience-line" : "cv-teaching-audience-line";
        const audienceHTML = `<p class="${audienceClass}">${expected.audienceLine}</p>`;
        const oneAudienceHTML = `<p class="${audienceClass}">${lang === "ko" ? "[1명]" : "[1 participant]"}</p>`;
        assert.ok(trainingHtml.includes(audienceHTML));
        assert.ok(trainingHtml.includes(oneAudienceHTML));
        assert.ok(!trainingHtml.includes(`<p class="${audienceClass}"></p>`));
        const locationOnly = lang === "ko" ? "대전역" : "Daejeon Station";
        const noMetadataTitle = lang === "ko" ? "단일 행사 교육" : "Single event training";
        assert.match(trainingHtml, new RegExp(`<h[45][^>]*>${sameDayTraining[`title_${lang}`]} <span class="(?:cv-)?teaching-audience">${locationOnly}</span></h[45]>`));
        assert.match(trainingHtml, new RegExp(`<h[45][^>]*>${noMetadataTitle}</h[45]>`));
        const listClass = name === "app" ? "teaching-notes" : "cv-detail-list";
        const expectedTrainingNotes = lang === "ko" ? ["시뮬레이션 &amp; 실습", "부하 계산", "Energy assessment"] : ["Simulation &lt;exercises&gt;", "부하 계산", "Energy assessment"];
        const notesHTML = (values) => `<ul class="${listClass}">${values.map((value) => `<li>${value}</li>`).join("")}</ul>`;
        assert.ok(trainingHtml.includes(notesHTML(expectedTrainingNotes)));
        assert.ok(trainingHtml.indexOf(audienceHTML) < trainingHtml.indexOf(notesHTML(expectedTrainingNotes), trainingHtml.indexOf(audienceHTML)));
        assert.ok(trainingHtml.indexOf(noMetadataTitle) < trainingHtml.indexOf(locationOnly));
        assert.ok(trainingHtml.indexOf(locationOnly) < trainingHtml.indexOf(expected.title));
        assert.ok(!trainingHtml.includes(`<p>${expectedTrainingNotes.join(" ")}</p>`));
        assert.ok(!trainingHtml.includes(`<ul class="${listClass}"></ul>`));
        assert.doesNotMatch(trainingHtml, /<li>\s*<\/li>/);
        assert.ok(trainingHtml.includes("2024-02-29 – 2024-03-02"));
        assert.ok(trainingHtml.includes("2026-05-17"));
        assert.ok(!trainingHtml.includes("2026-05-17 –"));
        assert.ok(trainingHtml.includes("2026-05-18"));
        assert.ok(!trainingHtml.includes("2026-05-18 –"));
        assert.equal(trainingHtml.includes(lang === "ko" ? "홈페이지 전용 실무교육" : "Web-only training"), name === "app");
        const guestHtml = rendered.slice(rendered.indexOf('data-teaching-category="guest"'), rendered.indexOf('data-teaching-category=""'));
        assert.ok(!guestHtml.includes(metadataHTML));
        assert.ok(!guestHtml.includes(audienceClass));
        assert.ok(guestHtml.includes(notesHTML(lang === "ko" ? ["강의 &amp; 주제", "토론"] : ["Lecture &lt;topic&gt;", "Discussion"])));
        assert.ok(guestHtml.includes(notesHTML(singleGuest.notes_ko)), "One-language lecture uses fallback list");
        assert.ok(guestHtml.includes("2026-01-02 – 2026-01-04"));
        for (const date of ["2026-01-05", "2026-01-06"]) {
          assert.ok(guestHtml.includes(date));
          assert.ok(!guestHtml.includes(`${date} –`));
        }
        if (name === "cv") {
          const stackedDates = [...guestHtml.matchAll(/class="cv-entry-time cv-entry-time-stacked" aria-label="([^"]*)"/g)].map((match) => match[1]);
          assert.deepEqual(stackedDates, ["2026-01-02 – 2026-01-04"]);
        }
      }
    }
  }
  console.log("Profile dates and links: degree and experience dates, award references, invited-talk locations, grouped teaching and legacy fields checked.");
}

main().catch((error) => { console.error(error); process.exitCode = 1; });
