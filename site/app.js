(() => {
  const $ = (s) => document.querySelector(s);
  const $$ = (s) => document.querySelectorAll(s);
  const DL = "https://github.com/saral-gupta7/vidlet/releases/latest/download/";

  // copy buttons
  $$(".copy").forEach((btn) => btn.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(document.getElementById(btn.dataset.target).textContent);
      btn.classList.add("done");
      btn.firstElementChild.textContent = "copied";
      setTimeout(() => { btn.classList.remove("done"); btn.firstElementChild.textContent = "copy"; }, 1300);
    } catch { /* clipboard unavailable */ }
  }));

  // install method switch
  $$(".seg button").forEach((b) => b.addEventListener("click", () => {
    $$(".seg button").forEach((x) => x.setAttribute("aria-selected", x === b));
    $("#cmd").textContent = b.dataset.cmd;
  }));

  // download: best guess for this OS
  const ua = navigator.userAgent;
  const pick = /Windows/.test(ua) ? ["Windows", "vidlet_windows_amd64.zip"]
    : /Mac/.test(ua) ? ["macOS", "vidlet_darwin_arm64.tar.gz"]
    : /Linux|X11/.test(ua) && !/Android/.test(ua) ? ["Linux", "vidlet_linux_amd64.tar.gz"] : null;
  if (pick) {
    $("#download").href = DL + pick[1];
    $("#download-label").textContent = `Download for ${pick[0]}`;
  }

  // theme swatches
  const sw = ["#FF4D6D", "#7AA2F7", "#CBA6F7", "#EBBCBA", "#FE8019", "#88C0D0", "#FF79C6", "#39FF14", "#E4E4E7"];
  $("#swatches").innerHTML = sw.map((c) => `<i style="background:${c}"></i>`).join("");

  // terminal demo
  const shots = {
    info: "Every metadata field has its own copy button.",
    thumbnail: "Thumbnails in every size, previewed inline.",
    "transcript-search": "Live transcript search, exportable as TXT, SRT, VTT or JSON.",
    download: "Clip by time or chapter. Only the range is downloaded.",
    themes: "Nine themes with live preview. Press ctrl+t.",
  };
  const names = Object.keys(shots);
  const stage = $("#stage"), viewport = $("#viewport"), cache = {};

  const fit = () => {
    const term = stage.firstElementChild;
    if (!term) return;
    stage.style.transform = "none";
    const s = Math.min(1, viewport.clientWidth / term.scrollWidth);
    stage.style.transform = `scale(${s})`;
    viewport.style.height = `${Math.ceil(term.scrollHeight * s)}px`;
  };

  const show = async (name) => {
    $$(".tabs button").forEach((b) => b.classList.toggle("on", b.dataset.shot === name));
    $("#caption").textContent = shots[name];
    $("#cap-n").textContent = String(names.indexOf(name) + 1).padStart(2, "0");
    stage.classList.add("fade");
    try {
      cache[name] ??= await fetch(`/shots/${name}`).then((r) => r.text());
      stage.innerHTML = cache[name];
    } finally {
      requestAnimationFrame(() => { fit(); stage.classList.remove("fade"); });
    }
  };
  $$(".tabs button").forEach((b) => b.addEventListener("click", () => show(b.dataset.shot)));
  addEventListener("resize", fit);
  document.fonts?.ready.then(fit);
  show("info");
  // warm the cache so tab switches are instant
  setTimeout(() => names.slice(1).forEach((n) => fetch(`/shots/${n}`).then((r) => r.text()).then((t) => (cache[n] ??= t))), 1200);
})();
