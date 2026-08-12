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
        <label class="board-field ai-translation-key">
          <span>API 키</span>
          <input id="ai-translation-key" class="board-input" type="password" maxlength="512"
            autocomplete="new-password" spellcheck="false" autocapitalize="off" aria-describedby="ai-translation-key-status">
          <span id="ai-translation-key-status" class="ai-translation-help"></span>
        </label>
        <div class="ai-translation-options">
          <label class="board-field">
            <span>번역에 보낼 정보</span>
            <select id="ai-translation-context" class="board-input">
              <option value="text_only">번역할 국문만</option>
              <option value="profile_keywords">번역할 국문과 프로필 맥락 요약</option>
            </select>
          </label>
          <label class="board-field ai-translation-auto">
            <input id="ai-translation-auto-on-blur" type="checkbox">
            <span>자동 번역</span>
          </label>
        </div>
        <p id="ai-translation-storage" class="ai-translation-help ai-translation-storage" hidden>
          API key 저장 위치: <span id="ai-translation-storage-path"></span>
          <a id="ai-translation-storage-link" href="#ai-translation-storage" aria-label="API 키 저장 폴더 열기">바로가기</a>
        </p>
      </fieldset>
      <div class="ai-translation-actions">
        <button id="ai-translation-clear-key" class="button button-secondary" type="button" disabled>API 키 삭제</button>
        <button id="ai-translation-retry" class="button button-secondary" type="button" hidden>설정 다시 불러오기</button>
      </div>
      <output id="ai-translation-status" class="ai-translation-status" role="status" aria-live="polite">설정을 불러오는 중…</output>
    </form>
  `;
  settingsPanel.insertBefore(card, settingsPanel.querySelector(".shortcut-settings-card"));

  const form = card.querySelector("form");
  const fields = form.querySelector("fieldset");
  const provider = form.querySelector("#ai-translation-provider");
  const model = form.querySelector("#ai-translation-model");
  const key = form.querySelector("#ai-translation-key");
  const keyStatus = form.querySelector("#ai-translation-key-status");
  const thinking = form.querySelector("#ai-translation-thinking");
  const context = form.querySelector("#ai-translation-context");
  const autoTranslate = form.querySelector("#ai-translation-auto-on-blur");
  const storage = form.querySelector("#ai-translation-storage");
  const storagePath = form.querySelector("#ai-translation-storage-path");
  const storageLink = form.querySelector("#ai-translation-storage-link");
  const clearKey = form.querySelector("#ai-translation-clear-key");
  const retry = form.querySelector("#ai-translation-retry");
  const status = form.querySelector("#ai-translation-status");
  let bridge;
  let saved;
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
    const canClearKey = saved?.has_api_key || loadFailed;
    fields.disabled = locked || busy || !saved;
    clearKey.disabled = locked || busy || !canClearKey;
    retry.hidden = !loadFailed;
    retry.disabled = locked || busy;
    key.placeholder = savedKeyForProvider ? "빈 칸이면 저장된 키 유지" : "선택한 제공사의 API 키 입력";
    keyStatus.textContent = savedKeyForProvider ? "이 제공사의 키가 저장되어 있습니다."
      : saved?.has_api_key ? "제공사를 변경해 저장하면 이전 제공사의 키가 삭제됩니다." : "";
    const nextAvailability = available();
    const nextAutoPreference = saved?.auto_translate_on_blur === true;
    if (nextAvailability !== previousAvailability || nextAutoPreference !== previousAutoPreference) {
      previousAvailability = nextAvailability;
      previousAutoPreference = nextAutoPreference;
      window.dispatchEvent(new CustomEvent("profile-ai-translation-change", {
        detail: { available: nextAvailability, autoOnBlur: autoOnBlur() },
      }));
    }
    const dirty = isDirty();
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
    autoTranslate.checked = saved.auto_translate_on_blur;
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
    storagePath.textContent = typeof value?.storage_directory === "string" ? value.storage_directory : "";
    storage.hidden = !storagePath.textContent;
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
    showStatus(!removeKey && request.context_mode === "profile_keywords"
      ? "프로필 맥락 요약을 만드는 중…" : "설정을 저장하는 중…");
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

  function save() {
    return pending || (isDirty() ? startPersist(false) : Promise.resolve());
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
    return load();
  }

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
  clearKey.addEventListener("click", () => {
    if (!clearKey.disabled && !pending) startPersist(true).catch(() => {});
  });
  form.addEventListener("submit", (event) => event.preventDefault());
  refresh();
  window.ProfileAITranslation = Object.freeze({ available, autoOnBlur, connect, isDirty, save, discard, setLocked });
})();
