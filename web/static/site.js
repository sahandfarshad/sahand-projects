// Sahand's Projects — small progressive enhancements. The site works without it.
(function () {
  "use strict";
  var root = document.documentElement;

  // theme: explicit choice in a cookie (read by the server to avoid a flash)
  var tt = document.getElementById("themeToggle");
  if (tt) tt.addEventListener("click", function () {
    var cur = root.getAttribute("data-theme") ||
      (window.matchMedia && matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
    var next = cur === "dark" ? "light" : "dark";
    root.setAttribute("data-theme", next);
    document.cookie = "theme=" + next + "; path=/; max-age=31536000; samesite=lax";
  });

  // language picker: the server keeps the choice in a cookie; mirror it in localStorage
  // so a cleared cookie still comes back to the visitor's language.
  var lp = document.getElementById("langPick"), cur = root.getAttribute("lang");
  try {
    var saved = localStorage.getItem("sp-lang");
    if (!/(^|; )lang=/.test(document.cookie) && saved && saved !== cur && document.querySelector('.lp-opt[data-lang="' + saved + '"]')) {
      location.replace("?lang=" + encodeURIComponent(saved) + location.hash);
    } else localStorage.setItem("sp-lang", cur);
  } catch (e) {}
  if (lp) {
    lp.addEventListener("click", function (e) {
      var a = e.target.closest && e.target.closest(".lp-opt");
      if (a) try { localStorage.setItem("sp-lang", a.getAttribute("data-lang")); } catch (x) {}
    });
    document.addEventListener("click", function (e) { if (lp.open && !lp.contains(e.target)) lp.open = false; });
    document.addEventListener("keydown", function (e) { if (e.key === "Escape" && lp.open) { lp.open = false; lp.querySelector("summary").focus(); } });
    lp.addEventListener("toggle", function () { if (lp.open) { var on = lp.querySelector(".lp-opt.on"); if (on) on.focus({ preventScroll: true }); } });
  }

  // dates: Persian (Solar Hijri) and English come from the server; other languages use Intl
  if (cur !== "fa" && cur !== "en" && window.Intl && Intl.DateTimeFormat) {
    document.querySelectorAll("time.dt[datetime]").forEach(function (t) {
      var p = t.getAttribute("datetime").split("-");
      if (p.length !== 3) return;
      try { t.textContent = new Intl.DateTimeFormat(cur, { year: "numeric", month: "long", day: "numeric", timeZone: "UTC" }).format(new Date(Date.UTC(+p[0], +p[1] - 1, +p[2]))); } catch (e) {}
    });
  }

  // seal: spread the ring text so it closes the circle exactly
  var ring = document.querySelector(".seal-text");
  if (ring && ring.getComputedTextLength) {
    var fit = function () {
      var txt = ring.textContent, n = txt.length;
      ring.style.letterSpacing = "0px";
      var len = ring.getComputedTextLength(), circ = 2 * Math.PI * 92 - 2;
      if (len > 0 && n > 1) ring.style.letterSpacing = ((circ - len) / n) + "px";
    };
    if (document.fonts && document.fonts.ready) document.fonts.ready.then(fit); else fit();
  }

  // copy: Clipboard API needs https, so fall back to a hidden textarea on http
  function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(text);
    return new Promise(function (ok, fail) {
      var ta = document.createElement("textarea");
      ta.value = text; ta.setAttribute("readonly", "");
      ta.style.position = "fixed"; ta.style.top = "-1000px"; ta.style.opacity = "0";
      document.body.appendChild(ta); ta.select(); ta.setSelectionRange(0, text.length);
      var done = false;
      try { done = document.execCommand("copy"); } catch (e) {}
      document.body.removeChild(ta);
      done ? ok() : fail();
    });
  }
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest(".copy");
    if (!b) return;
    var label = b.getAttribute("data-label") || b.textContent;
    b.setAttribute("data-label", label);
    copyText(b.getAttribute("data-copy") || "").then(function () {
      b.textContent = b.getAttribute("data-done") || "✓";
      b.classList.add("done");
      setTimeout(function () { b.textContent = label; b.classList.remove("done"); }, 1600);
    }, function () {
      var code = b.parentNode.querySelector("code");
      if (code) { var r = document.createRange(); r.selectNodeContents(code); var s = getSelection(); s.removeAllRanges(); s.addRange(r); }
    });
  });

  // lightbox
  var lb = document.getElementById("lightbox");
  if (lb) {
    var shots = Array.prototype.map.call(document.querySelectorAll(".shot"), function (b) { return b.getAttribute("data-src"); });
    var img = lb.querySelector("img"), count = lb.querySelector(".lb-count");
    var idx = 0, opener = null;
    var show = function (i) {
      idx = (i + shots.length) % shots.length;
      img.src = shots[idx];
      count.textContent = (idx + 1) + " / " + shots.length;
    };
    var open = function (i, from) { opener = from; show(i); lb.hidden = false; document.body.style.overflow = "hidden"; lb.querySelector(".lb-close").focus(); };
    var close = function () { lb.hidden = true; document.body.style.overflow = ""; if (opener) opener.focus(); };
    var rtl = root.dir === "rtl";
    document.querySelectorAll(".shot").forEach(function (b) {
      b.addEventListener("click", function () { open(+b.getAttribute("data-index"), b); });
    });
    lb.querySelector(".lb-close").addEventListener("click", close);
    lb.querySelector(".lb-prev").addEventListener("click", function () { show(idx - 1); });
    lb.querySelector(".lb-next").addEventListener("click", function () { show(idx + 1); });
    lb.addEventListener("click", function (e) { if (e.target === lb || e.target.classList.contains("lb-fig")) close(); });
    document.addEventListener("keydown", function (e) {
      if (lb.hidden) return;
      if (e.key === "Escape") close();
      else if (e.key === "ArrowRight") show(idx + (rtl ? -1 : 1));
      else if (e.key === "ArrowLeft") show(idx + (rtl ? 1 : -1));
      else if (e.key === "Tab") { // keep focus inside
        var f = lb.querySelectorAll("button"), first = f[0], last = f[f.length - 1];
        if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
        else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
      }
    });
    var x0 = null;
    lb.addEventListener("touchstart", function (e) { x0 = e.touches[0].clientX; }, { passive: true });
    lb.addEventListener("touchend", function (e) {
      if (x0 === null) return;
      var dx = e.changedTouches[0].clientX - x0; x0 = null;
      if (Math.abs(dx) > 40) show(idx + ((dx < 0) !== rtl ? 1 : -1));
    });
  }
})();
