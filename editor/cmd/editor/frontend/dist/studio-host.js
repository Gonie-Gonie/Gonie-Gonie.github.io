(() => {
  "use strict";
  const panel = document.getElementById("panel-studio");
  const status = panel.querySelector("p");
  let port,
    loading = false;
  let writing = false,
    pending;

  // Keep at most one pending snapshot while a large photo draft is being written.
  async function persist(bridge, channel, snapshot) {
    pending = snapshot;
    if (writing) return;
    writing = true;
    try {
      while (pending) {
        const data = pending;
        pending = null;
        const cleared = data.type === "clear";
        try {
          await bridge.SaveCVStudioDraft(
            cleared ? "" : JSON.stringify(data.draft),
          );
          channel.postMessage({
            type: "saved",
            revision: data.revision,
            cleared,
          });
        } catch {
          channel.postMessage({
            type: "error",
            message: cleared
              ? "캐시를 지우지 못했습니다. 다시 시도해 주세요."
              : "캐시 저장에 실패했습니다. 편집본을 HTML로 내보내 주세요.",
          });
        }
      }
    } finally {
      writing = false;
    }
  }

  function report(error) {
    const message =
      "CV 스튜디오를 불러오지 못했습니다. " + (error?.message || error);
    if (port) port.postMessage({ type: "error", message });
    else {
      status.hidden = false;
      status.textContent = message;
    }
  }

  // Keep paths and staging tokens in the host. The frame only gets image bytes.
  async function pickPhotos(bridge, channel, multiple) {
    const files = [];
    let message = "";
    try {
      const paths = await bridge.SelectUploadFiles(
        multiple ? "studio" : "studio-replace",
      );
      if (paths?.length) {
        const { items, rejected } = await bridge.StageBoardMedia(paths);
        try {
          message = rejected[0]?.reason || "";
          for (const item of items) {
            const query = new URLSearchParams({
              stage_token: item.stage_token,
            });
            const response = await fetch("/__editor_media?" + query);
            if (!response.ok) throw new Error();
            files.push(await response.blob());
          }
        } finally {
          if (items.length)
            await bridge.DiscardBoardMedia(
              items.map((item) => item.stage_token),
            );
        }
      }
    } catch {
      message = "사진을 가져오지 못했습니다. 파일을 확인해 주세요.";
    }
    channel.postMessage({ type: "photos", files, message });
  }

  // The sandbox has no access to Wails. Only accept these operations on its private port.
  function connect(bridge, channel) {
    channel.onmessage = async ({ data }) => {
      if (channel !== port) return;
      if (data.type === "cache" || data.type === "clear") {
        await persist(bridge, channel, data);
      } else if (data.type === "pickPhotos") {
        await pickPhotos(bridge, channel, data.multiple);
      } else if (data.type === "print") {
        try {
          await bridge.PrintCVStudio(data.html);
        } catch {
          channel.postMessage({
            type: "error",
            message: "기본 브라우저에서 인쇄 창을 열지 못했습니다. HTML로 내보낸 후 인쇄해 주세요.",
          });
        }
      } else if (data.type === "export") {
        try {
          const saved = await bridge.ExportCVStudioHTML(data.html);
          channel.postMessage({ type: "exported", saved });
        } catch (error) {
          channel.postMessage({
            type: "error",
            message: "내보내기 실패 · " + error,
          });
        }
      } else if (data.type === "check") {
        await open(bridge);
      }
    };
  }

  async function open(bridge) {
    if (loading) return;
    loading = true;
    try {
      if (!port) {
        status.hidden = false;
        status.textContent = "저장된 CV를 불러오는 중입니다.";
      }
      const { document: shell, ...source } = await bridge.LoadCVStudio(!port);
      if (port) {
        port.postMessage({ type: "source", source });
        return;
      }
      const frame = document.createElement("iframe");
      frame.title = "CV 스튜디오";
      frame.sandbox = "allow-scripts";
      const { port1, port2 } = new MessageChannel();
      frame.onload = () => {
        frame.onload = null;
        frame.contentWindow.postMessage({ type: "studio", source }, "*", [
          port2,
        ]);
      };
      port = port1;
      connect(bridge, port);
      frame.srcdoc = shell;
      status.hidden = true;
      panel.append(frame);
    } catch (error) {
      report(error);
    } finally {
      loading = false;
    }
  }

  window.CVStudio = { open };
})();
