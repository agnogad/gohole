import { currentWindow, isMyGo, runtime } from "mygo-runtime";
import { AsciiBlackHole } from "./blackhole";
import { Gohole, events, type AnalyzeResult, type AppSettings, type DownloadItem, type MediaFormat } from "./mygo";

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;

const canvas = $<HTMLCanvasElement>("#blackhole-canvas");
const blackhole = new AsciiBlackHole(canvas);

type HomeState = "idle" | "analyzing" | "results";
let homeState: HomeState = "idle";
let currentResult: AnalyzeResult | null = null;
const downloads = new Map<string, DownloadItem>();

// ---- Window Controls ----
if (isMyGo()) {
  const plat = String(runtime().platform);
  if (plat === "android" || plat === "ios" || plat === "linux") {
    $("#window-controls").classList.add("hidden");
  } else {
    $("#btn-min").addEventListener("click", () => currentWindow.minimize());
    $("#btn-max").addEventListener("click", () => currentWindow.toggleMaximize());
    $("#btn-close").addEventListener("click", () => currentWindow.close());
  }
} else {
  $("#window-controls").classList.add("hidden");
}

// ---- Navigation ----
function switchTab(tab: string) {
  document.querySelectorAll(".nav-item").forEach((el) => {
    el.classList.toggle("active", el.getAttribute("data-tab") === tab);
  });
  document.querySelectorAll(".view").forEach((el) => {
    el.classList.toggle("active", el.id === `view-${tab}`);
  });
  blackhole.setPaused(tab !== "home");
  if (tab === "home") {
    blackhole.resize();
  }
}

document.querySelectorAll(".nav-item").forEach((btn) => {
  btn.addEventListener("click", () => {
    const tab = btn.getAttribute("data-tab");
    if (tab) switchTab(tab);
  });
});

$("#btn-view-downloads").addEventListener("click", () => switchTab("downloads"));

// ---- Home State Management ----
function setHomeState(state: HomeState) {
  homeState = state;
  $("#home-idle").classList.toggle("hidden", state !== "idle");
  $("#home-analyzing").classList.toggle("hidden", state !== "analyzing");
  $("#home-results").classList.toggle("hidden", state !== "results");
  syncBlackholeMode();
}

function syncBlackholeMode() {
  const activeCount = Array.from(downloads.values()).filter(
    (d) => d.status === "downloading" || d.status === "queued"
  ).length;

  if (activeCount > 0) {
    blackhole.setMode("downloading");
    const active = Array.from(downloads.values()).find((d) => d.status === "downloading");
    const pct = active ? `${Math.round(active.progress)}%` : "";
    const spd = active?.speed ? ` · ${active.speed}` : "";
    $("#active-spin-text").textContent =
      activeCount === 1
        ? `Pulling ${active?.filename ?? "media"} (${pct}${spd})`
        : `Pulling ${activeCount} downloads through event horizon...`;
    $("#active-spin-banner").classList.remove("hidden");
    return;
  }

  $("#active-spin-banner").classList.add("hidden");
  if (homeState === "analyzing") {
    blackhole.setMode("analyzing");
  } else {
    blackhole.setMode("idle");
  }
}

function showHomeError(msg: string) {
  const el = $("#home-error");
  el.textContent = msg;
  el.classList.remove("hidden");
}

function clearHomeError() {
  $("#home-error").classList.add("hidden");
}

function showToast(msg: string) {
  const container = $("#toast-container");
  const el = document.createElement("div");
  el.className = "toast";
  el.textContent = msg;
  container.appendChild(el);
  setTimeout(() => {
    el.remove();
  }, 2600);
}

$("#btn-paste").addEventListener("click", async () => {
  try {
    const text = await navigator.clipboard.readText();
    if (text) {
      const input = $<HTMLInputElement>("#url-input");
      input.value = text.trim();
      input.focus();
      showToast("Link pasted");
    }
  } catch {
    showHomeError("Clipboard access denied; paste with Ctrl+V.");
  }
});

// ---- URL Submission & Swallow Animation ----
$("#url-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  clearHomeError();

  const input = $<HTMLInputElement>("#url-input");
  const rawUrl = input.value.trim();
  if (!rawUrl) {
    showHomeError("Please paste a valid link.");
    return;
  }

  // Trigger swallowing animation!
  $("#url-form").classList.add("swallowing");
  blackhole.swallowText(rawUrl);

  setTimeout(() => {
    $("#url-form").classList.remove("swallowing");
    $("#analyze-logs").innerHTML = `<div class="log-line">[+] Entering event horizon...</div>`;
    $<HTMLElement>("#analyze-progress").style.width = "10%";
    setHomeState("analyzing");
  }, 340);

  try {
    const res = await Gohole.analyze(rawUrl);
    currentResult = res;
    renderResults(res);
    setHomeState("results");
    blackhole.pulseShockwave();
    input.value = "";
  } catch (err) {
    setHomeState("idle");
    const msg = err instanceof Error ? err.message : String(err);
    showHomeError(msg.replace(/^CallError:\s*/i, ""));
  }
});

events.analyzeLog.on((ev) => {
  if (homeState !== "analyzing") return;
  $<HTMLElement>("#analyze-progress").style.width = `${Math.max(10, Math.min(100, ev.progress))}%`;
  const logs = $("#analyze-logs");
  const line = document.createElement("div");
  line.className = "log-line";
  line.textContent = ev.step;
  logs.appendChild(line);
  if (logs.children.length > 5) {
    logs.removeChild(logs.firstChild!);
  }
});

function formatIcon(kind: string): string {
  if (kind === "audio") {
    return `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"><path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/></svg>`;
  }
  if (kind === "image") {
    return `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"><rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8.5" cy="8.5" r="1.5"/><path d="m21 15-5-5L5 21"/></svg>`;
  }
  return `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"><polygon points="5 3 19 12 5 21 5 3"/></svg>`;
}

function renderResults(res: AnalyzeResult) {
  const thumb = $<HTMLImageElement>("#preview-thumb");
  if (res.thumbnail) {
    thumb.src = res.thumbnail;
    thumb.classList.remove("hidden");
  } else {
    thumb.classList.add("hidden");
  }
  $("#preview-title").textContent = res.title;
  $("#preview-tags").textContent = [res.platform, res.duration, res.engine].filter(Boolean).join(" · ");

  const list = $("#formats-list");
  list.innerHTML = "";
  res.formats.forEach((f, idx) => {
    const row = document.createElement("div");
    row.className = "format-row";
    row.style.setProperty("--i", String(idx));

    const meta = [f.quality, f.ext.toUpperCase(), f.size].filter(Boolean).join(" · ");
    row.innerHTML = `
      <div class="format-left">
        ${formatIcon(f.kind)}
        <span>${escapeHtml(f.label)}</span>
      </div>
      <div class="format-right">
        <span class="format-meta">${escapeHtml(meta)}</span>
        <button type="button" class="dl-action-btn" title="Download ${escapeHtml(f.label)}">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12m0 0-4-4m4 4 4-4M4 19h16"/></svg>
        </button>
      </div>
    `;

    const btn = row.querySelector("button")!;
    btn.addEventListener("click", () => {
      btn.textContent = "✓";
      blackhole.emitCaptureBurst();
      startFormatDownload(res, f);
    });
    list.appendChild(row);
  });
}

async function startFormatDownload(res: AnalyzeResult, f: MediaFormat) {
  try {
    const item = await Gohole.startDownload({
      url: res.url,
      title: res.title,
      thumbnail: res.thumbnail,
      kind: f.kind,
      quality: f.quality,
      ext: f.ext,
      directUrl: f.url,
      formatId: f.formatId,
      engine: f.engine,
    });
    downloads.set(item.id, item);
    renderDownloads();
    syncBlackholeMode();
    showToast(`Pulling ${f.label} (${f.quality || f.ext})`);
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    showHomeError(msg);
  }
}

$("#btn-back-home").addEventListener("click", () => {
  currentResult = null;
  setHomeState("idle");
});

$("#btn-download-all").addEventListener("click", () => {
  if (!currentResult) return;
  for (const f of currentResult.formats) {
    startFormatDownload(currentResult, f);
  }
});

$("#btn-open-browser").addEventListener("click", () => {
  if (currentResult?.url) {
    Gohole.openInBrowser(currentResult.url);
  }
});

// ---- Downloads List ----
events.downloadUpdated.on((item) => {
  const prev = downloads.get(item.id);
  downloads.set(item.id, item);
  renderDownloads();
  syncBlackholeMode();
  if (prev?.status !== "completed" && item.status === "completed") {
    blackhole.pulseShockwave();
    showToast(`Completed: ${item.filename}`);
  }
});

function formatBytes(b: number): string {
  if (!b || b <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  let i = 0;
  let val = b;
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024;
    i++;
  }
  return `${val.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

function renderDownloads() {
  const items = Array.from(downloads.values()).sort((a, b) => b.createdAt - a.createdAt);
  const activeCount = items.filter((d) => d.status === "downloading" || d.status === "queued").length;

  const badge = $("#dl-badge");
  if (activeCount > 0) {
    badge.textContent = String(activeCount);
    badge.classList.remove("hidden");
  } else {
    badge.classList.add("hidden");
  }

  const list = $("#downloads-list");
  if (items.length === 0) {
    list.innerHTML = `<div class="empty-state">No downloads yet. Feed a link to the black hole on Home.</div>`;
    return;
  }

  list.innerHTML = "";
  for (const item of items) {
    const card = document.createElement("div");
    card.className = "dl-card";

    let sub = "";
    if (item.status === "downloading") {
      const dl = formatBytes(item.downloadedBytes);
      const tot = item.totalBytes > 0 ? ` / ${formatBytes(item.totalBytes)}` : "";
      const pct = `${Math.round(item.progress)}%`;
      const spd = item.speed ? ` · ${item.speed}` : "";
      sub = `${dl}${tot} · ${pct}${spd}`;
    } else if (item.status === "completed") {
      sub = `Completed · ${formatBytes(item.totalBytes || item.downloadedBytes)}`;
    } else if (item.status === "failed") {
      sub = `Failed · ${item.error || "Error"}`;
    } else {
      sub = item.status;
    }

    const thumbHtml = item.thumbnail
      ? `<img src="${escapeHtml(item.thumbnail)}" alt="" />`
      : formatIcon(item.kind);

    const actionsHtml =
      item.status === "downloading"
        ? `<button type="button" class="win-btn" data-act="cancel" title="Cancel">✕</button>`
        : item.status === "completed"
        ? `<button type="button" class="win-btn" data-act="open" title="Open File">↗</button>
           <button type="button" class="win-btn" data-act="folder" title="Show in Folder">📁</button>
           <button type="button" class="win-btn" data-act="remove" title="Remove">✕</button>`
        : `<button type="button" class="win-btn" data-act="remove" title="Remove">✕</button>`;

    card.innerHTML = `
      <div class="dl-thumb">${thumbHtml}</div>
      <div class="dl-info">
        <div class="dl-name">${escapeHtml(item.filename)}</div>
        <div class="dl-sub">${escapeHtml(sub)}</div>
        ${
          item.status === "downloading"
            ? `<div class="dl-bar"><div class="dl-bar-fill" style="width:${Math.min(100, item.progress)}%"></div></div>`
            : ""
        }
      </div>
      <div class="dl-controls">${actionsHtml}</div>
    `;

    card.querySelectorAll("button").forEach((btn) => {
      const act = btn.getAttribute("data-act");
      btn.addEventListener("click", async () => {
        if (act === "cancel") {
          await Gohole.cancelDownload(item.id);
        } else if (act === "open") {
          await Gohole.openFile(item.filePath);
        } else if (act === "folder") {
          await Gohole.showInFolder(item.filePath);
        } else if (act === "remove") {
          await Gohole.removeDownload(item.id);
          downloads.delete(item.id);
          renderDownloads();
          syncBlackholeMode();
        }
      });
    });

    list.appendChild(card);
  }
}

$("#btn-open-folder").addEventListener("click", () => Gohole.openDownloadFolder());
$("#btn-clear-completed").addEventListener("click", async () => {
  await Gohole.clearCompleted();
  for (const [id, d] of downloads.entries()) {
    if (d.status !== "downloading" && d.status !== "queued") {
      downloads.delete(id);
    }
  }
  renderDownloads();
});

// ---- Settings ----
function applySettingsToUI(s: AppSettings) {
  $<HTMLInputElement>("#set-download-dir").value = s.downloadDir;
  $<HTMLInputElement>("#set-ytdlp-path").value = s.ytDlpPath;
  $<HTMLInputElement>("#set-cobalt-api").value = s.cobaltApi;
  $<HTMLSelectElement>("#set-quality").value = s.defaultQuality;
  $("#about-platform").textContent = s.platform;

  const badge = $("#ytdlp-status");
  if (s.hasYtDlp) {
    badge.textContent = `Installed (${s.ytDlpVersion || "ready"})`;
  } else {
    badge.textContent = "Not installed (using Pure-Go fallback)";
  }
}

$("#btn-browse-dir").addEventListener("click", async () => {
  const dir = await Gohole.pickDownloadDir();
  if (dir) {
    $<HTMLInputElement>("#set-download-dir").value = dir;
  }
});

$("#btn-install-ytdlp").addEventListener("click", async () => {
  const btn = $<HTMLButtonElement>("#btn-install-ytdlp");
  btn.disabled = true;
  btn.textContent = "Installing...";
  try {
    const s = await Gohole.installYtDlp();
    applySettingsToUI(s);
  } catch (err) {
    alert(err instanceof Error ? err.message : String(err));
  } finally {
    btn.disabled = false;
    btn.textContent = "Install / Update yt-dlp";
  }
});

$("#settings-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const current = await Gohole.getSettings();
  const updated = await Gohole.saveSettings({
    ...current,
    downloadDir: $<HTMLInputElement>("#set-download-dir").value,
    ytDlpPath: $<HTMLInputElement>("#set-ytdlp-path").value,
    cobaltApi: $<HTMLInputElement>("#set-cobalt-api").value,
    defaultQuality: $<HTMLSelectElement>("#set-quality").value,
  });
  applySettingsToUI(updated);
  const msg = $("#settings-saved-msg");
  msg.textContent = "Saved!";
  setTimeout(() => {
    msg.textContent = "";
  }, 2000);
});

function escapeHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

// ---- Boot ----
async function init() {
  if (!isMyGo()) {
    renderDownloads();
    return;
  }
  const [settings, existingDownloads] = await Promise.all([
    Gohole.getSettings(),
    Gohole.getDownloads(),
  ]);
  applySettingsToUI(settings);
  for (const d of existingDownloads) {
    downloads.set(d.id, d);
  }
  renderDownloads();
  syncBlackholeMode();
}

init();
