(() => {
  const REPO = "https://github.com/saral-gupta7/ytzap/releases/latest/download/";

  // ---- copy buttons ---------------------------------------------------------
  const flash = (btn) => {
    btn.classList.add("done");
    setTimeout(() => btn.classList.remove("done"), 1200);
  };
  const copy = async (text, btn) => {
    try { await navigator.clipboard.writeText(text); flash(btn); } catch { /* clipboard blocked */ }
  };
  const cmd = document.getElementById("cmd");
  document.getElementById("copy").addEventListener("click", (e) => copy(cmd.textContent, e.currentTarget));
  document.querySelectorAll("[data-copy]").forEach((b) => b.addEventListener("click", () => copy(b.dataset.copy, b)));

  // ---- install tabs -----------------------------------------------------------
  document.querySelectorAll(".tabs button").forEach((tab) => {
    tab.addEventListener("click", () => {
      document.querySelectorAll(".tabs button").forEach((t) => t.setAttribute("aria-selected", t === tab));
      cmd.textContent = tab.dataset.cmd;
    });
  });

  // ---- download button: best guess for this OS, others in the menu -------------
  const platforms = [
    { os: "macOS", arch: "Apple Silicon", file: "ytzap_darwin_arm64.tar.gz" },
    { os: "macOS", arch: "Intel", file: "ytzap_darwin_amd64.tar.gz" },
    { os: "Linux", arch: "x86_64", file: "ytzap_linux_amd64.tar.gz" },
    { os: "Linux", arch: "arm64", file: "ytzap_linux_arm64.tar.gz" },
    { os: "Windows", arch: "x64", file: "ytzap_windows_amd64.zip" },
    { os: "Windows", arch: "arm64", file: "ytzap_windows_arm64.zip" },
  ];
  const ua = navigator.userAgent;
  const guess = /Windows/.test(ua) ? platforms[4] : /Linux|X11/.test(ua) && !/Android/.test(ua) ? platforms[2] : /Mac/.test(ua) ? platforms[0] : null;
  if (guess) {
    document.getElementById("download").href = REPO + guess.file;
    document.getElementById("download-label").textContent = `Download for ${guess.os}`;
  }
  const menu = document.getElementById("platforms");
  menu.innerHTML = platforms.map((p) => `<a href="${REPO}${p.file}"><span>${p.os}</span><span>${p.arch}</span></a>`).join("") +
    `<a href="https://github.com/saral-gupta7/ytzap/releases"><span>All releases</span><span>↗</span></a>`;

  // ---- terminal showcase ---------------------------------------------------------
  const captions = {
    info: "Every metadata field gets its own copy button. The full description and raw JSON sit alongside.",
    thumbnail: "Each thumbnail size, previewed in the terminal. Full resolution on kitty and Ghostty.",
    "transcript-search": "Search transcripts live, then export to TXT, SRT, VTT or JSON, or copy everything.",
    download: "Cut by time or by chapter. Only the clip is downloaded, as MP4, MP3 or M4A.",
    themes: "Nine themes with live preview. Your pick is saved for next time.",
    home: "Paste a link, or jump back to anything you opened this session.",
  };
  const stage = document.getElementById("stage");
  const viewport = document.getElementById("viewport");
  const caption = document.getElementById("caption");
  const cache = {};

  const fit = () => {
    const term = stage.firstElementChild;
    if (!term) return;
    stage.style.transform = "none";
    const scale = Math.min(1, viewport.clientWidth / term.scrollWidth);
    stage.style.transform = `scale(${scale})`;
    viewport.style.height = `${term.scrollHeight * scale}px`;
  };

  const show = async (name) => {
    document.querySelectorAll(".screens button").forEach((b) => b.classList.toggle("on", b.dataset.shot === name));
    caption.textContent = captions[name] || "";
    stage.classList.add("fade");
    try {
      cache[name] ??= await fetch(`/shots/${name}.html`).then((r) => r.text());
      stage.innerHTML = cache[name];
    } finally {
      requestAnimationFrame(() => { fit(); stage.classList.remove("fade"); });
    }
  };
  document.querySelectorAll(".screens button").forEach((b) => b.addEventListener("click", () => show(b.dataset.shot)));
  addEventListener("resize", fit);
  document.fonts?.ready.then(fit);
  show("info");

  // ---- theme chips ---------------------------------------------------------------
  const themes = [
    ["ember", "#FF4D6D", "#FF9F45", "#A78BFA"],
    ["tokyo-night", "#7AA2F7", "#BB9AF7", "#7DCFFF"],
    ["catppuccin", "#CBA6F7", "#F5C2E7", "#89B4FA"],
    ["rose-pine", "#EBBCBA", "#C4A7E7", "#9CCFD8"],
    ["gruvbox", "#FE8019", "#FABD2F", "#83A598"],
    ["nord", "#88C0D0", "#81A1C1", "#B48EAD"],
    ["dracula", "#FF79C6", "#BD93F9", "#8BE9FD"],
    ["matrix", "#39FF14", "#B6FF3B", "#00E5A0"],
    ["mono", "#FFFFFF", "#9E9E9E", "#D6D6D6"],
  ];
  document.getElementById("themes").innerHTML = themes.map(([n, a, b, c]) =>
    `<div class="chip"><span class="sw"><i style="background:${a}"></i><i style="background:${b}"></i><i style="background:${c}"></i></span>` +
    `<span style="background:linear-gradient(90deg,${a},${b});-webkit-background-clip:text;background-clip:text;color:transparent">${n}</span></div>`).join("");
})();
