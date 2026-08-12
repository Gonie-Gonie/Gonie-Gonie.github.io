(function () {
  "use strict";

  const defaultSettings = {
    provider: "openai",
    model: "",
    has_api_key: false,
    thinking: "",
    context_mode: "text_only",
    auto_translate_on_blur: false,
  };
  const providers = new Set(["openai", "gemini", "claude"]);
  const settingsPanel = document.getElementById("panel-settings");
  const card = document.createElement("article");
  card.className = "settings-card ai-translation-card";
  card.setAttribute("aria-labelledby", "ai-translation-title");
  card.innerHTML = `
    <div class="card-heading"><h3 id="ai-translation-title">AI 번역</h3></div>
    <form id="ai-translation-form" autocomplete="off">
      <fieldset class="ai-translation-fields" disabled>
        <label class="board-field">
          <span>API 제공사</span>
          <select id="ai-translation-provider" class="board-input">
            <option value="openai">OpenAI (ChatGPT)</option>
            <option value="gemini">Google Gemini</option>
            <option value="claude">Anthropic (Claude)</option>
          </select>
        </label>
        <label class="board-field">
          <span>모델</span>
          <select id="ai-translation-model" class="board-input" disabled>
            <option value="">기본 모델</option>
          </select>
        </label>
        <label class="board-field">
          <span>추론 수준</span>
          <select id="ai-translation-thinking" class="board-input">
            <option value="">제공사 기본값</option>
            <option value="low">낮음</option>
            <option value="medium">중간</option>
            <option value="high">높음</option>
          </select>
        </label>
        <div class="board-field ai-translation-key">
          <span><label for="ai-translation-key">API 키</label></span>
          <input id="ai-translation-key" class="board-input" type="password" maxlength="512"
            autocomplete="new-password" spellcheck="false" autocapitalize="off" aria-describedby="ai-translation-key-status">
          <span id="ai-translation-key-status" class="ai-translation-help" hidden><span id="ai-translation-key-status-text"></span> <span id="ai-translation-storage" class="ai-translation-storage" hidden>(<a id="ai-translation-storage-link" href="#ai-translation-storage" aria-label="API 키 저장 폴더 열기">바로가기</a>)</span></span>
        </div>
        <div class="ai-translation-options">
          <label class="board-field">
            <span>번역에 보낼 정보</span>
            <select id="ai-translation-context" class="board-input">
              <option value="text_only">번역할 국문만</option>
              <option value="profile_keywords">번역할 국문과 프로필 맥락 요약</option>
            </select>
          </label>
          <div class="board-field ai-translation-auto">
            <span id="ai-translation-auto-label">자동 번역</span>
            <div class="ai-translation-auto-control" role="radiogroup" aria-labelledby="ai-translation-auto-label">
              <label><input id="ai-translation-auto-on-blur" name="ai-translation-auto" type="radio" value="yes" class="sr-only" aria-label="Y (자동 번역 사용)"><span>Y</span></label>
              <label><input id="ai-translation-auto-off" name="ai-translation-auto" type="radio" value="no" class="sr-only" aria-label="N (자동 번역 사용 안 함)" checked><span>N</span></label>
            </div>
          </div>
        </div>
        <label class="board-field ai-translation-summary">
          <span>저장된 프로필 맥락 요약</span>
          <textarea id="ai-translation-context-summary" class="board-textarea" rows="6" readonly
            spellcheck="false" placeholder="저장된 프로필 맥락 요약이 없습니다."></textarea>
        </label>
      </fieldset>
      <div class="ai-translation-actions">
        <button id="ai-translation-refresh-context" class="button button-primary" type="button" disabled>프로필 맥락 갱신</button>
        <button id="ai-translation-clear-key" class="button button-secondary" type="button" disabled>API 키 삭제</button>
        <button id="ai-translation-retry" class="button button-secondary" type="button" hidden>설정 다시 불러오기</button>
        <button id="ai-translation-usage" class="button button-secondary" type="button" aria-haspopup="dialog" disabled>사용량</button>
      </div>
      <output id="ai-translation-status" class="ai-translation-status" role="status" aria-live="polite">설정을 불러오는 중…</output>
    </form>
  `;
  settingsPanel.insertBefore(card, settingsPanel.querySelector(".shortcut-settings-card"));

  const usageDialog = document.createElement("dialog");
  usageDialog.id = "ai-translation-usage-dialog";
  usageDialog.className = "ai-translation-usage-dialog";
  usageDialog.setAttribute("aria-labelledby", "ai-translation-usage-title");
  usageDialog.innerHTML = `
    <div class="ai-translation-usage-heading">
      <h3 id="ai-translation-usage-title">AI 사용량</h3>
      <button id="ai-translation-usage-close" class="button button-secondary" type="button">닫기</button>
    </div>
    <div class="ai-translation-usage-range" role="group" aria-label="조회 기간">
      <span class="ai-translation-usage-range-label">기간</span>
      <input id="ai-translation-usage-start" class="board-input" type="date" aria-label="조회 시작일" required>
      <span aria-hidden="true">–</span>
      <input id="ai-translation-usage-end" class="board-input" type="date" aria-label="조회 종료일" required>
    </div>
    <div class="ai-translation-usage-table-wrap" tabindex="0" role="region" aria-label="날짜별 AI 사용량" aria-busy="false">
      <table class="ai-translation-usage-table" aria-label="날짜별 API 사용량 및 추정 비용">
        <thead>
          <tr><th rowspan="2" scope="col">날짜</th><th rowspan="2" scope="col">모델</th><th rowspan="2" scope="col">추론 수준</th><th colspan="3" scope="colgroup">프로필 요약</th><th colspan="3" scope="colgroup">번역</th><th colspan="2" scope="colgroup">합계</th></tr>
          <tr><th scope="col">횟수</th><th scope="col">토큰</th><th scope="col">추정 비용</th><th scope="col">횟수</th><th scope="col">토큰</th><th scope="col">추정 비용</th><th scope="col">토큰</th><th scope="col">추정 비용</th></tr>
        </thead>
        <tbody></tbody>
        <tfoot></tfoot>
      </table>
    </div>
    <output class="ai-translation-usage-status" role="status" aria-live="polite"></output>
  `;
  document.body.append(usageDialog);

  const form = card.querySelector("form");
  const fields = form.querySelector("fieldset");
  const provider = form.querySelector("#ai-translation-provider");
  const model = form.querySelector("#ai-translation-model");
  const key = form.querySelector("#ai-translation-key");
  const keyStatus = form.querySelector("#ai-translation-key-status");
  const keyStatusText = form.querySelector("#ai-translation-key-status-text");
  const thinking = form.querySelector("#ai-translation-thinking");
  const context = form.querySelector("#ai-translation-context");
  const autoTranslate = form.querySelector("#ai-translation-auto-on-blur");
  const autoTranslateOff = form.querySelector("#ai-translation-auto-off");
  const contextSummary = form.querySelector("#ai-translation-context-summary");
  const storage = form.querySelector("#ai-translation-storage");
  const storageLink = form.querySelector("#ai-translation-storage-link");
  const refreshContext = form.querySelector("#ai-translation-refresh-context");
  const clearKey = form.querySelector("#ai-translation-clear-key");
  const retry = form.querySelector("#ai-translation-retry");
  const usageButton = form.querySelector("#ai-translation-usage");
  const status = form.querySelector("#ai-translation-status");
  const usageStart = usageDialog.querySelector("#ai-translation-usage-start");
  const usageEnd = usageDialog.querySelector("#ai-translation-usage-end");
  const usageTableWrap = usageDialog.querySelector(".ai-translation-usage-table-wrap");
  const usageBody = usageDialog.querySelector("tbody");
  const usageFoot = usageDialog.querySelector("tfoot");
  const usageStatus = usageDialog.querySelector(".ai-translation-usage-status");
  const usageInteger = new Intl.NumberFormat("ko-KR", { maximumFractionDigits: 0 });
  const usageCurrency = new Intl.NumberFormat("en-US", {
    style: "currency", currency: "USD", minimumFractionDigits: 5, maximumFractionDigits: 5,
  });
  let usageRequestVersion = 0;
  let bridge;
  let saved;
  let storageDirectory = "";
  let models = {};
  let busy = false;
  let locked = false;
  let pending;
  let loadFailed = false;
  let previousAvailability = false;
  let previousAutoPreference = false;
  let previousDirty = false;

  function available() {
    return !busy && Boolean(saved?.has_api_key);
  }

  function autoOnBlur() {
    return available() && saved.auto_translate_on_blur;
  }

  function isDirty() {
    return Boolean(saved && (
      provider.value !== saved.provider
      || model.value !== saved.model
      || thinking.value !== saved.thinking
      || context.value !== saved.context_mode
      || autoTranslate.checked !== saved.auto_translate_on_blur
      || key.value.trim()
    ));
  }

  function renderModelOptions(preferred) {
    const catalog = models[provider.value];
    const entries = Array.isArray(catalog) ? catalog.filter((entry) => typeof entry?.id === "string" && entry.id) : [];
    model.replaceChildren(...entries.map((entry) => new Option(entry.label || entry.id, entry.id)));
    if (entries.length) {
      model.value = entries.some((entry) => entry.id === preferred) ? preferred : entries[0].id;
    } else {
      model.append(new Option("기본 모델", ""));
    }
    model.disabled = !entries.length;
  }

  function refresh() {
    const savedKeyForProvider = saved?.has_api_key && provider.value === saved.provider;
    const canClearKey = saved?.has_api_key || Boolean(contextSummary.value.trim()) || loadFailed;
    const dirty = isDirty();
    const validSelection = providers.has(provider.value)
      && Array.isArray(models[provider.value]) && models[provider.value].some((entry) => entry?.id && entry.id === model.value)
      && ["", "low", "medium", "high"].includes(thinking.value);
    const canRefreshContext = Boolean(saved) && validSelection
      && (savedKeyForProvider || Boolean(key.value.trim())) && typeof bridge?.RefreshAITranslationContext === "function";
    fields.disabled = locked || busy || !saved;
    refreshContext.disabled = locked || busy || !canRefreshContext;
    refreshContext.title = canRefreshContext ? "현재 선택한 모델과 추론 수준으로 저장된 프로필의 맥락을 갱신합니다."
      : "제공사·모델을 선택하고 API 키를 입력해 주세요.";
    clearKey.disabled = locked || busy || !canClearKey;
    retry.hidden = !loadFailed;
    retry.disabled = locked || busy;
    usageButton.disabled = locked || typeof bridge?.LoadAITranslationUsage !== "function";
    key.placeholder = savedKeyForProvider ? "빈 칸이면 저장된 키 유지" : "선택한 제공사의 API 키 입력";
    keyStatusText.textContent = savedKeyForProvider ? "이 제공사의 키가 저장되어 있습니다"
      : saved?.has_api_key ? "제공사를 변경해 저장하면 이전 제공사의 키가 삭제됩니다." : "";
    keyStatus.hidden = !keyStatusText.textContent;
    storage.hidden = !savedKeyForProvider || !storageDirectory;
    const nextAvailability = available();
    const nextAutoPreference = saved?.auto_translate_on_blur === true;
    if (nextAvailability !== previousAvailability || nextAutoPreference !== previousAutoPreference) {
      previousAvailability = nextAvailability;
      previousAutoPreference = nextAutoPreference;
      window.dispatchEvent(new CustomEvent("profile-ai-translation-change", {
        detail: { available: nextAvailability, autoOnBlur: autoOnBlur() },
      }));
    }
    if (dirty !== previousDirty) {
      previousDirty = dirty;
      window.dispatchEvent(new CustomEvent("profile-ai-translation-draft-change", { detail: { dirty } }));
    }
  }

  function restoreDraft() {
    key.value = "";
    if (!saved) return;
    provider.value = saved.provider;
    renderModelOptions(saved.model);
    thinking.value = saved.thinking;
    context.value = saved.context_mode;
    (saved.auto_translate_on_blur ? autoTranslate : autoTranslateOff).checked = true;
  }

  function applySettings(value) {
    loadFailed = false;
    saved = {
      provider: providers.has(value?.provider) ? value.provider : defaultSettings.provider,
      model: typeof value?.model === "string" ? value.model : defaultSettings.model,
      has_api_key: providers.has(value?.provider) && value.has_api_key === true,
      thinking: ["low", "medium", "high"].includes(value?.thinking) ? value.thinking : defaultSettings.thinking,
      context_mode: value?.context_mode === "profile_keywords" ? value.context_mode : defaultSettings.context_mode,
      auto_translate_on_blur: value?.auto_translate_on_blur === true,
    };
    models = value?.models || {};
    restoreDraft();
    saved.model = model.value;
    contextSummary.value = typeof value?.context_summary === "string" ? value.context_summary : "";
    contextSummary.scrollTop = 0;
    storageDirectory = typeof value?.storage_directory === "string" ? value.storage_directory : "";
    storageLink.title = storageDirectory;
  }

  function showStatus(text, error = false) {
    status.textContent = text;
    status.dataset.kind = error ? "error" : "";
  }

  function showError(error, apiKey = "") {
    const message = typeof error === "string" ? error : error?.message;
    const publicMessage = typeof message === "string" && message && (!apiKey || !message.includes(apiKey))
      ? message : "AI 번역 설정을 처리하지 못했습니다.";
    showStatus(publicMessage, true);
    return publicMessage;
  }

  async function load() {
    if (!bridge || busy || saved) return;
    busy = true;
    showStatus("설정을 불러오는 중…");
    refresh();
    try {
      applySettings(await bridge.LoadAITranslationSettings());
      showStatus("");
    } catch (error) {
      loadFailed = true;
      showError(error);
    } finally {
      busy = false;
      refresh();
    }
  }

  async function persist(removeKey) {
    const apiKey = removeKey ? "" : key.value.trim();
    if (removeKey) key.value = "";
    const previous = saved || defaultSettings;
    const request = {
      provider: removeKey ? previous.provider : provider.value,
      model: removeKey ? previous.model : model.value,
      thinking: removeKey ? previous.thinking : thinking.value,
      context_mode: removeKey ? "text_only" : context.value,
      auto_translate_on_blur: !removeKey && autoTranslate.checked,
      api_key: apiKey,
      clear_api_key: removeKey,
    };
    busy = true;
    showStatus("설정을 저장하는 중…");
    refresh();
    try {
      applySettings(await bridge.SaveAITranslationSettings(request));
      showStatus(removeKey ? "저장된 API 키를 삭제했습니다." : "이 PC에 AI 번역 설정을 저장했습니다.");
    } catch (error) {
      throw new Error(showError(error, apiKey));
    } finally {
      busy = false;
      refresh();
    }
  }

  function startPersist(removeKey) {
    pending = Promise.resolve().then(() => persist(removeKey)).finally(() => {
      pending = undefined;
    });
    return pending;
  }

  async function regenerateContext() {
    const request = {
      provider: provider.value,
      model: model.value,
      thinking: thinking.value,
      api_key: key.value.trim(),
    };
    busy = true;
    showStatus("프로필 맥락 요약을 갱신하는 중…");
    refresh();
    try {
      const result = await bridge.RefreshAITranslationContext(request);
      if (typeof result?.context_summary !== "string" || !result.context_summary.trim()
        || (request.api_key && result.context_summary.includes(request.api_key))) {
        throw new Error("AI 번역 맥락 요약을 갱신하지 못했습니다.");
      }
      contextSummary.value = result.context_summary;
      contextSummary.scrollTop = 0;
      showStatus("저장된 프로필 맥락 요약을 갱신했습니다.");
    } catch (error) {
      showError(error, request.api_key);
    } finally {
      busy = false;
      refresh();
    }
  }

  async function save() {
    if (pending) await pending;
    if (isDirty()) await startPersist(false);
  }

  function discard() {
    restoreDraft();
    if (saved) showStatus("");
    refresh();
  }

  function setLocked(value) {
    const nextLock = Boolean(value);
    if (locked === nextLock) return;
    locked = nextLock;
    refresh();
  }

  function connect(value) {
    if (typeof value?.LoadAITranslationSettings !== "function" || typeof value.SaveAITranslationSettings !== "function") {
      showStatus("이 편집기에서 AI 번역 설정을 불러올 수 없습니다.", true);
      return;
    }
    bridge = value;
    refresh();
    return load();
  }

  function usageDate(date) {
    return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
  }

  function usageNumbers(value) {
    return {
      count: Number(value?.count) || 0,
      tokens: Number(value?.tokens) || 0,
      unknown_tokens: Number(value?.unknown_tokens) || 0,
      estimated_cost_usd: Number(value?.estimated_cost_usd) || 0,
      unknown_cost: Number(value?.unknown_cost) || 0,
    };
  }

  function usageCombined(summary, translation) {
    return Object.fromEntries(Object.keys(summary).map((field) => [field, summary[field] + translation[field]]));
  }

  function appendUsageMetric(row, value, unknown, count, format, groupStart = false) {
    const cell = document.createElement("td");
    if (groupStart) cell.className = "ai-translation-usage-group-start";
    if (unknown > 0) {
      if (unknown < count || value > 0) cell.append(document.createTextNode(format.format(value)));
      const missing = document.createElement("small");
      missing.className = "ai-translation-usage-unknown";
      missing.textContent = `${usageInteger.format(unknown)}건 미상`;
      cell.append(missing);
    } else {
      cell.textContent = format.format(value);
    }
    row.append(cell);
  }

  function makeUsageRow(date, summaryValue, translationValue, details) {
    const summary = usageNumbers(summaryValue);
    const translation = usageNumbers(translationValue);
    const combined = usageCombined(summary, translation);
    const row = document.createElement("tr");
    const day = document.createElement("th");
    day.scope = "row";
    day.textContent = date;
    row.append(day);
    if (details) {
      const modelCell = document.createElement("td");
      modelCell.className = "ai-translation-usage-model";
      modelCell.textContent = models[details.provider]?.find?.((entry) => entry?.id === details.model)?.label || details.model || "미상";
      modelCell.title = [details.provider, details.model].filter(Boolean).join(" · ");
      const thinkingCell = document.createElement("td");
      thinkingCell.className = "ai-translation-usage-thinking";
      thinkingCell.textContent = { low: "낮음", medium: "중간", high: "높음" }[details.thinking] || "기본값";
      row.append(modelCell, thinkingCell);
    } else {
      day.colSpan = 3;
    }
    for (const group of [summary, translation]) {
      appendUsageMetric(row, group.count, 0, group.count, usageInteger, true);
      appendUsageMetric(row, group.tokens, group.unknown_tokens, group.count, usageInteger);
      appendUsageMetric(row, group.estimated_cost_usd, group.unknown_cost, group.count, usageCurrency);
    }
    appendUsageMetric(row, combined.tokens, combined.unknown_tokens, combined.count, usageInteger, true);
    appendUsageMetric(row, combined.estimated_cost_usd, combined.unknown_cost, combined.count, usageCurrency);
    return row;
  }

  function showUsageStatus(message, error = false) {
    usageStatus.textContent = message;
    usageStatus.dataset.kind = error ? "error" : "";
  }

  function makeEmptyUsageRow() {
    const row = document.createElement("tr");
    row.setAttribute("aria-hidden", "true");
    for (let index = 0; index < 11; index++) {
      const cell = document.createElement("td");
      if ([3, 6, 9].includes(index)) cell.className = "ai-translation-usage-group-start";
      cell.textContent = "\u00a0";
      row.append(cell);
    }
    return row;
  }

  async function loadUsage() {
    if (!usageDialog.open) return;
    const version = ++usageRequestVersion;
    usageBody.replaceChildren();
    usageFoot.replaceChildren();
    const start = usageStart.value;
    const end = usageEnd.value;
    if (!start || !end || !usageStart.validity.valid || !usageEnd.validity.valid || start > end) {
      usageTableWrap.setAttribute("aria-busy", "false");
      showUsageStatus("조회 시작일과 종료일을 확인해 주세요.", true);
      return;
    }
    usageTableWrap.setAttribute("aria-busy", "true");
    showUsageStatus("사용량을 불러오는 중…");
    try {
      const usage = await bridge.LoadAITranslationUsage({ start_date: start, end_date: end });
      if (!usageDialog.open || version !== usageRequestVersion) return;
      const days = Array.isArray(usage?.days) ? [...usage.days].sort((a, b) => b.date.localeCompare(a.date)) : [];
      usageBody.replaceChildren(...(days.length
        ? days.map((day) => makeUsageRow(day.date, day.summary, day.translation, day))
        : [makeEmptyUsageRow()]));
      usageFoot.replaceChildren(makeUsageRow("총합계", usage?.totals?.summary, usage?.totals?.translation));
      const warning = typeof usage?.warning === "string" ? usage.warning : "";
      showUsageStatus(warning, Boolean(warning));
    } catch (error) {
      if (!usageDialog.open || version !== usageRequestVersion) return;
      showUsageStatus("사용량 기록을 불러오지 못했습니다.", true);
    } finally {
      if (version === usageRequestVersion) usageTableWrap.setAttribute("aria-busy", "false");
    }
  }

  function openUsage() {
    if (usageButton.disabled || usageDialog.open) return;
    if (!usageStart.value || !usageEnd.value) {
      const today = new Date();
      const first = new Date(today);
      first.setDate(first.getDate() - 29);
      usageStart.value = usageDate(first);
      usageEnd.value = usageDate(today);
    }
    usageDialog.showModal();
    loadUsage();
  }

  usageButton.addEventListener("click", openUsage);
  usageDialog.querySelector("#ai-translation-usage-close").addEventListener("click", () => usageDialog.close());
  usageDialog.addEventListener("close", () => {
    if (usageDialog.open) return;
    usageRequestVersion++;
    usageTableWrap.setAttribute("aria-busy", "false");
    usageButton.focus({ preventScroll: true });
  });
  usageStart.addEventListener("change", loadUsage);
  usageEnd.addEventListener("change", loadUsage);

  form.addEventListener("input", (event) => {
    if (event.target === provider) return;
    showStatus("");
    refresh();
  });
  form.addEventListener("change", (event) => {
    if (event.target === provider) {
      key.value = "";
      renderModelOptions(provider.value === saved?.provider ? saved.model : "");
    }
    showStatus("");
    refresh();
  });
  storageLink.addEventListener("click", async (event) => {
    event.preventDefault();
    if (storage.hidden) return;
    if (typeof bridge?.OpenAITranslationStorageFolder !== "function") {
      showStatus("API 키 저장 폴더를 열 수 없습니다.", true);
      return;
    }
    try {
      await bridge.OpenAITranslationStorageFolder();
    } catch (error) {
      showError(error);
    }
  });
  retry.addEventListener("click", load);
  refreshContext.addEventListener("click", () => {
    if (refreshContext.disabled || pending) return;
    pending = Promise.resolve().then(regenerateContext).finally(() => {
      pending = undefined;
    });
  });
  clearKey.addEventListener("click", () => {
    if (!clearKey.disabled && !pending) startPersist(true).catch(() => {});
  });
  form.addEventListener("submit", (event) => event.preventDefault());
  refresh();
  window.ProfileAITranslation = Object.freeze({ available, autoOnBlur, connect, isDirty, save, discard, setLocked });
})();
