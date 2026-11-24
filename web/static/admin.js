// Sahand's Projects — admin.
(function () {
  "use strict";
  var el = document.getElementById("adm");
  if (!el) return;
  var BASE = el.getAttribute("data-base"), LANG = el.getAttribute("data-lang") || "fa";
  var S = { site: null, apps: [], sel: null, view: "app", dirty: false };

  var TX = {
    apps: ["آثار", "Apps"], newApp: ["+ اثر تازه", "+ New app"], siteSettings: ["تنظیمات سایت", "Site settings"], account: ["حساب مدیر", "Admin account"],
    save: ["ذخیره", "Save"], saved: ["ذخیره شد", "Saved"], del: ["حذف", "Delete"], view: ["دیدن", "View"], hidden: ["پنهان از صفحه‌ی اصلی", "Hidden from home"],
    basics: ["مشخصات", "Basics"], text: ["متن‌ها", "Texts"], files: ["فایل‌های دانلود", "Downloads"], shots: ["تصاویر", "Screenshots"], installer: ["اسکریپت نصب", "Installer script"],
    version: ["نسخه", "Version"], kind: ["نوع", "Kind"], updated: ["تاریخ به‌روزرسانی", "Updated"], source: ["کد منبع (فقط نمایش)", "Source (shown as text)"],
    requires: ["قبل از این، نصب شود", "Install these first"], name: ["نام", "Name"], short: ["توضیح یک‌خطی", "One-line description"],
    desc: ["توضیح کامل (Markdown)", "Full description (Markdown)"], changelog: ["تغییرات (Markdown)", "Changelog (Markdown)"], installNote: ["یادداشت نصب", "Install note"],
    fa: ["فارسی", "Persian"], en: ["انگلیسی", "English"], upload: ["آپلود فایل…", "Upload files…"], uploadShots: ["افزودن تصویر…", "Add images…"], icon: ["آیکن", "Icon"],
    label: ["برچسب", "Label"], platform: ["پلتفرم", "Platform"], arch: ["معماری", "Arch"], onCard: ["دکمه روی کارت", "Button on card"],
    installerHelp: ["{{BASE}} = آدرس همین سایت، {{FILES}} = آدرس فایل‌های این اثر. دستور نصب روی صفحه‌ی اثر خودکار ساخته می‌شود.", "{{BASE}} = this site's address, {{FILES}} = this app's files. The install command on the app page is generated automatically."],
    confirmDel: ["این اثر و همه‌ی فایل‌هایش پاک شوند؟", "Delete this app and all its files?"], confirmFile: ["این فایل پاک شود؟", "Delete this file?"],
    slug: ["شناسه (در آدرس)", "Slug (in URLs)"], create: ["ساختن", "Create"], siteName: ["نام سایت", "Site name"], tagline: ["شعار", "Tagline"], owner: ["صاحب اثر", "Owner"], intro: ["معرفی کوتاه", "Short intro"],
    links: ["پیوندها", "Links"], addLink: ["+ پیوند", "+ Link"], url: ["آدرس", "URL"], oldPass: ["رمز فعلی", "Current password"], newPass: ["رمز تازه (حداقل ۸ نویسه)", "New password (min 8)"],
    user: ["نام کاربری", "Username"], change: ["تغییر", "Change"], unsaved: ["تغییرات ذخیره‌نشده دارید.", "You have unsaved changes."], noApps: ["هنوز اثری نیست.", "No apps yet."],
    up: ["بالا", "Up"], down: ["پایین", "Down"], dropHere: ["فایل‌ها را این‌جا رها کنید", "Drop files here"], none: ["—", "—"], installCmd: ["دستور نصب", "Install command"],
    kindApp: ["برنامه", "App"], kindServer: ["سرور", "Server"], kindTool: ["ابزار", "Tool"], removeIcon: ["حذف آیکن", "Remove icon"], passChanged: ["رمز عوض شد. دوباره وارد شوید.", "Password changed. Please sign in again."]
  };
  var t = function (k) { var v = TX[k]; return v ? v[LANG === "en" ? 1 : 0] : k; };
  document.querySelectorAll("[data-t]").forEach(function (n) { n.textContent = t(n.getAttribute("data-t")); });

  // ---------- helpers ----------
  function h(tag, attrs) {
    var n = document.createElement(tag);
    if (attrs) for (var k in attrs) {
      var v = attrs[k];
      if (v == null || v === false) continue;
      if (k === "text") n.textContent = v;
      else if (k.slice(0, 2) === "on") n.addEventListener(k.slice(2), v);
      else if (k === "value") n.value = v;
      else if (k === "checked") n.checked = !!v;
      else n.setAttribute(k, v === true ? "" : v);
    }
    for (var i = 2; i < arguments.length; i++) {
      var c = arguments[i];
      if (c == null || c === false) continue;
      if (Array.isArray(c)) c.forEach(function (x) { if (x) n.appendChild(typeof x === "string" ? document.createTextNode(x) : x); });
      else n.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
    }
    return n;
  }
  function api(method, path, body) {
    return fetch(BASE + "api/" + path, {
      method: method, credentials: "same-origin",
      headers: { "X-SP": "1", "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body)
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (r.status === 401) { location.reload(); throw new Error("unauthorized"); }
        if (!r.ok) throw new Error(j.error || r.statusText);
        return j;
      });
    });
  }
  var toastT;
  function toast(msg, bad) {
    var n = document.getElementById("toast");
    n.textContent = msg; n.hidden = false; n.className = "toast" + (bad ? " bad" : "");
    clearTimeout(toastT); toastT = setTimeout(function () { n.hidden = true; }, 2600);
  }
  function load(state) { S.site = state.site; S.apps = state.apps || []; renderList(); }
  function fmtSize(n) {
    if (n >= 1 << 30) return (n / (1 << 30)).toFixed(1) + " GB";
    if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1) + " MB";
    if (n >= 1024) return Math.round(n / 1024) + " KB";
    return n + " B";
  }
  function L(o) { o = o || {}; return { fa: o.fa || "", en: o.en || "" }; }
  function lget(o) { o = o || {}; return (LANG === "en" ? (o.en || o.fa) : (o.fa || o.en)) || ""; }
  function markDirty() { S.dirty = true; var b = document.getElementById("saveBar"); if (b) b.classList.add("on"); }
  function guard() { return !S.dirty || confirm(t("unsaved")); }
  window.addEventListener("beforeunload", function (e) { if (S.dirty) { e.preventDefault(); e.returnValue = ""; } });

  // ---------- sidebar ----------
  function renderList() {
    var ul = document.getElementById("appList");
    ul.textContent = "";
    if (!S.apps.length) ul.appendChild(h("li", { class: "muted small" }, t("noApps")));
    S.apps.forEach(function (a, i) {
      var icon = a.icon ? h("img", { src: "/m/" + a.slug + "/" + encodeURIComponent(a.icon), alt: "", class: "li-icon" }) : h("span", { class: "li-icon mono" }, (lget(a.name) || a.slug).charAt(0).toUpperCase());
      ul.appendChild(h("li", { class: "adm-li" + (S.view === "app" && S.sel === a.slug ? " on" : "") },
        h("button", { class: "li-main", type: "button", onclick: function () { if (guard()) { S.dirty = false; S.view = "app"; S.sel = a.slug; renderList(); renderEditor(); } } },
          icon, h("span", { class: "li-name" }, lget(a.name) || a.slug), a.hidden ? h("span", { class: "tag" }, "hidden") : null),
        h("span", { class: "li-ord" },
          h("button", { type: "button", class: "ord", title: t("up"), "aria-label": t("up"), disabled: i === 0, onclick: function () { move(i, -1); } }, "↑"),
          h("button", { type: "button", class: "ord", title: t("down"), "aria-label": t("down"), disabled: i === S.apps.length - 1, onclick: function () { move(i, 1); } }, "↓"))
      ));
    });
  }
  function move(i, d) {
    var order = S.apps.map(function (a) { return a.slug; });
    var j = i + d; var tmp = order[i]; order[i] = order[j]; order[j] = tmp;
    api("POST", "order", order).then(function (st) { load(st); }).catch(function (e) { toast(e.message, true); });
  }
  document.getElementById("newApp").addEventListener("click", function () { if (guard()) { S.dirty = false; S.view = "new"; S.sel = null; renderList(); renderEditor(); } });
  document.getElementById("openSite").addEventListener("click", function () { if (guard()) { S.dirty = false; S.view = "site"; S.sel = null; renderList(); renderEditor(); } });
  document.getElementById("openAccount").addEventListener("click", function () { if (guard()) { S.dirty = false; S.view = "account"; S.sel = null; renderList(); renderEditor(); } });

  // ---------- form bits ----------
  function fld(label, input, wide) { return h("label", { class: "fld" + (wide ? " wide" : "") }, h("span", null, label), input); }
  function inp(val, opts) {
    opts = opts || {};
    var n = h(opts.area ? "textarea" : "input", { value: val || "", dir: opts.dir || "auto", rows: opts.rows, placeholder: opts.ph, type: opts.type, class: opts.cls, spellcheck: opts.area ? "false" : null });
    n.addEventListener("input", markDirty);
    return n;
  }
  // a fa/en pair; returns {node, get}
  function pair(label, val, opts) {
    opts = opts || {}; val = L(val);
    var fa = inp(val.fa, { area: opts.area, rows: opts.rows, dir: "rtl", cls: opts.mono ? "mono" : null });
    var en = inp(val.en, { area: opts.area, rows: opts.rows, dir: "ltr", cls: opts.mono ? "mono" : null });
    return {
      node: h("div", { class: "pair" }, h("p", { class: "pair-label" }, label),
        h("div", { class: "pair-row" }, h("label", { class: "fld" }, h("span", { class: "sub" }, t("fa")), fa), h("label", { class: "fld" }, h("span", { class: "sub" }, t("en")), en))),
      get: function () { return { fa: fa.value.trim(), en: en.value.trim() }; }
    };
  }
  function section(title, body, extra) { return h("section", { class: "box" }, h("div", { class: "box-head" }, h("h2", null, title), extra || null), body); }
  function progressRow(name) {
    var bar = h("span", { class: "bar" }), pct = h("span", { class: "pct" }, "0%");
    var row = h("div", { class: "up-row" }, h("span", { class: "up-name", dir: "ltr" }, name), h("span", { class: "track" }, bar), pct);
    return { row: row, set: function (p) { bar.style.width = p + "%"; pct.textContent = p + "%"; } };
  }
  function upload(slug, kind, files, holder) {
    files = Array.prototype.slice.call(files);
    var next = function () {
      if (!files.length) return;
      var f = files.shift(), pr = progressRow(f.name);
      holder.appendChild(pr.row);
      var x = new XMLHttpRequest();
      x.open("PUT", BASE + "api/apps/" + slug + "/upload?kind=" + kind + "&name=" + encodeURIComponent(f.name));
      x.setRequestHeader("X-SP", "1");
      x.setRequestHeader("Content-Type", "application/octet-stream");
      x.upload.onprogress = function (e) { if (e.lengthComputable) pr.set(Math.floor(e.loaded / e.total * 100)); };
      x.onload = function () {
        var j = {}; try { j = JSON.parse(x.responseText); } catch (e) {}
        if (x.status !== 200) { pr.row.classList.add("bad"); toast(j.error || x.statusText, true); return next(); }
        pr.set(100); pr.row.classList.add("ok");
        load(j);
        if (!files.length) { S.dirty = false; renderEditor(); toast(t("saved")); } else next();
      };
      x.onerror = function () { pr.row.classList.add("bad"); toast("upload failed", true); next(); };
      x.send(f);
    };
    next();
  }
  function dropzone(label, accept, multiple, onFiles) {
    var input = h("input", { type: "file", accept: accept, multiple: multiple, class: "sr", onchange: function () { onFiles(input.files); } });
    var z = h("label", { class: "drop" }, input, h("span", { class: "drop-t" }, label), h("span", { class: "muted small" }, t("dropHere")));
    z.addEventListener("dragover", function (e) { e.preventDefault(); z.classList.add("over"); });
    z.addEventListener("dragleave", function () { z.classList.remove("over"); });
    z.addEventListener("drop", function (e) { e.preventDefault(); z.classList.remove("over"); if (e.dataTransfer.files.length) onFiles(e.dataTransfer.files); });
    return z;
  }

  // ---------- views ----------
  function renderEditor() {
    var ed = document.getElementById("editor");
    ed.textContent = "";
    if (S.view === "site") return siteView(ed);
    if (S.view === "account") return accountView(ed);
    if (S.view === "new") return newView(ed);
    var a = S.apps.filter(function (x) { return x.slug === S.sel; })[0];
    if (!a) { if (S.apps.length) { S.sel = S.apps[0].slug; renderList(); return renderEditor(); } return newView(ed); }
    appView(ed, a);
  }

  function appView(ed, a) {
    upHolder2.textContent = "";
    var name = pair(t("name"), a.name), short = pair(t("short"), a.short), desc = pair(t("desc"), a.description, { area: true, rows: 12 }),
      cl = pair(t("changelog"), a.changelog, { area: true, rows: 8 }), note = pair(t("installNote"), a.installNote);
    var version = inp(a.version, { dir: "ltr", cls: "mono" }), updated = inp(a.updated, { dir: "ltr", type: "date" }), source = inp(a.source, { dir: "ltr" });
    var kind = h("select", { onchange: markDirty }, ["app", "server", "tool"].map(function (k) { return h("option", { value: k, selected: (a.kind || "app") === k }, t("kind" + k.charAt(0).toUpperCase() + k.slice(1))); }));
    var hidden = h("input", { type: "checkbox", checked: a.hidden, onchange: markDirty });
    var reqs = S.apps.filter(function (x) { return x.slug !== a.slug; }).map(function (x) {
      var c = h("input", { type: "checkbox", value: x.slug, checked: (a.requires || []).indexOf(x.slug) >= 0, onchange: markDirty });
      return h("label", { class: "chk" }, c, " ", lget(x.name) || x.slug);
    });
    var installer = inp(a.installer, { area: true, rows: 14, dir: "ltr", cls: "mono code" });

    // files table (metadata editable)
    var fileRows = (a.files || []).map(function (f) {
      var lab = pair("", f.label);
      var plat = h("select", { onchange: markDirty }, ["windows", "android", "linux", "macos", "ios", "web", "other"].map(function (p) { return h("option", { value: p, selected: f.platform === p }, p); }));
      var arch = inp(f.arch, { dir: "ltr", ph: "x64 / arm64", cls: "mono" });
      var card = h("input", { type: "checkbox", checked: f.onCard, onchange: markDirty });
      var row = h("div", { class: "file" },
        h("div", { class: "file-head" },
          h("a", { class: "file-name", dir: "ltr", href: "/f/" + a.slug + "/" + encodeURIComponent(f.name), download: true }, f.name),
          h("span", { class: "muted small", dir: "ltr" }, fmtSize(f.size)),
          h("button", { type: "button", class: "btn danger sm", onclick: function () { if (confirm(t("confirmFile"))) api("DELETE", "apps/" + a.slug + "/file?kind=file&name=" + encodeURIComponent(f.name)).then(function (st) { load(st); S.dirty = false; renderEditor(); }).catch(function (e) { toast(e.message, true); }); } }, t("del"))),
        h("code", { class: "file-sha", dir: "ltr" }, f.sha256),
        h("div", { class: "file-meta" }, lab.node, fld(t("platform"), plat), fld(t("arch"), arch), h("label", { class: "chk" }, card, " ", t("onCard"))));
      row._get = function () { return { name: f.name, label: lab.get(), platform: plat.value, arch: arch.value.trim(), onCard: card.checked }; };
      return row;
    });
    var upHolder = h("div", { class: "uploads" });
    var shotsHolder = h("div", { class: "uploads" });
    var shotOrder = (a.screenshots || []).slice();
    var shotGrid = h("div", { class: "shots" });
    var drawShots = function () {
      shotGrid.textContent = "";
      shotOrder.forEach(function (s, i) {
        shotGrid.appendChild(h("figure", { class: "shot" }, h("img", { src: "/m/" + a.slug + "/" + encodeURIComponent(s), alt: "" }),
          h("figcaption", null,
            h("button", { type: "button", class: "ord", disabled: i === 0, "aria-label": t("up"), onclick: function () { shotOrder.splice(i - 1, 0, shotOrder.splice(i, 1)[0]); markDirty(); drawShots(); } }, "‹"),
            h("button", { type: "button", class: "ord", disabled: i === shotOrder.length - 1, "aria-label": t("down"), onclick: function () { shotOrder.splice(i + 1, 0, shotOrder.splice(i, 1)[0]); markDirty(); drawShots(); } }, "›"),
            h("button", { type: "button", class: "btn danger sm", onclick: function () { api("DELETE", "apps/" + a.slug + "/file?kind=shot&name=" + encodeURIComponent(s)).then(function (st) { load(st); S.dirty = false; renderEditor(); }).catch(function (e) { toast(e.message, true); }); } }, t("del")))));
      });
    };
    drawShots();

    var iconBox = h("div", { class: "icon-edit" },
      a.icon ? h("img", { src: "/m/" + a.slug + "/" + encodeURIComponent(a.icon) + "?" + Date.now(), alt: "", class: "big-icon" }) : h("span", { class: "big-icon mono" }, (lget(a.name) || a.slug).charAt(0).toUpperCase()),
      h("div", { class: "icon-actions" },
        dropzone(t("icon"), "image/*", false, function (fs) { upload(a.slug, "icon", fs, upHolder); }),
        a.icon ? h("button", { type: "button", class: "link", onclick: function () { api("DELETE", "apps/" + a.slug + "/file?kind=icon&name=icon").then(function (st) { load(st); renderEditor(); }); } }, t("removeIcon")) : null));

    var save = function () {
      var body = {
        name: name.get(), short: short.get(), description: desc.get(), changelog: cl.get(), installNote: note.get(),
        version: version.value, updated: updated.value, source: source.value, kind: kind.value, hidden: hidden.checked, installer: installer.value,
        requires: reqs.map(function (l) { return l.querySelector("input"); }).filter(function (c) { return c.checked; }).map(function (c) { return c.value; }),
        files: fileRows.map(function (r) { return r._get(); }), screenshots: shotOrder
      };
      api("PUT", "apps/" + a.slug, body).then(function (st) { load(st); S.dirty = false; renderEditor(); toast(t("saved")); }).catch(function (e) { toast(e.message, true); });
    };
    var cmd = location.protocol + "//" + location.host + "/i/" + a.slug;

    ed.appendChild(h("div", { class: "ed-head" },
      h("div", null, h("p", { class: "eyebrow", dir: "ltr" }, "/" + a.slug), h("h1", null, lget(a.name) || a.slug)),
      h("div", { class: "ed-actions" },
        h("a", { class: "btn", href: "/app/" + a.slug, target: "_blank", rel: "noopener" }, t("view")),
        h("button", { class: "btn danger", type: "button", onclick: function () { if (confirm(t("confirmDel"))) api("DELETE", "apps/" + a.slug).then(function (st) { S.sel = null; S.dirty = false; load(st); renderEditor(); }).catch(function (e) { toast(e.message, true); }); } }, t("del")))));
    ed.appendChild(section(t("basics"), h("div", null, iconBox, upHolder,
      h("div", { class: "grid3" }, fld(t("version"), version), fld(t("kind"), kind), fld(t("updated"), updated)),
      fld(t("source"), source, true),
      h("label", { class: "chk lone" }, hidden, " ", t("hidden")),
      reqs.length ? h("div", { class: "fld wide" }, h("span", null, t("requires")), h("div", { class: "chks" }, reqs)) : null)));
    ed.appendChild(section(t("text"), h("div", null, name.node, short.node, desc.node, cl.node)));
    ed.appendChild(section(t("files"), h("div", null, dropzone(t("upload"), null, true, function (fs) { upload(a.slug, "file", fs, upHolder2); }), (function () { return upHolder2; })(), fileRows)));
    ed.appendChild(section(t("shots"), h("div", null, dropzone(t("uploadShots"), "image/*", true, function (fs) { upload(a.slug, "shot", fs, shotsHolder); }), shotsHolder, shotGrid)));
    ed.appendChild(section(t("installer"), h("div", null, h("p", { class: "muted small" }, t("installerHelp")), installer, note.node,
      a.installer ? h("p", { class: "muted small" }, t("installCmd") + ": ", h("code", { dir: "ltr" }, "bash <(curl -fsSL " + cmd + ")")) : null)));
    ed.appendChild(h("div", { class: "save-bar", id: "saveBar" }, h("span", { class: "muted small" }, t("unsaved")), h("button", { class: "btn primary", type: "button", onclick: save }, t("save"))));
  }
  var upHolder2 = h("div", { class: "uploads" });

  function newView(ed) {
    var slug = inp("", { dir: "ltr", ph: "my-app", cls: "mono" }), name = pair(t("name"), {}), short = pair(t("short"), {});
    var kind = h("select", null, ["app", "server", "tool"].map(function (k) { return h("option", { value: k }, t("kind" + k.charAt(0).toUpperCase() + k.slice(1))); }));
    ed.appendChild(h("div", { class: "ed-head" }, h("div", null, h("h1", null, t("newApp").replace("+ ", "")))));
    ed.appendChild(section(t("basics"), h("div", null, h("div", { class: "grid3" }, fld(t("slug"), slug), fld(t("kind"), kind)), name.node, short.node,
      h("div", { class: "row-end" }, h("button", { class: "btn primary", type: "button", onclick: function () {
        var s = slug.value.trim().toLowerCase();
        api("POST", "apps", { slug: s, name: name.get(), short: short.get(), kind: kind.value }).then(function (st) { S.dirty = false; S.view = "app"; S.sel = s; load(st); renderEditor(); toast(t("saved")); }).catch(function (e) { toast(e.message, true); });
      } }, t("create"))))));
  }

  function siteView(ed) {
    var s = S.site || {};
    var name = pair(t("siteName"), s.name), tag = pair(t("tagline"), s.tagline), owner = pair(t("owner"), s.owner), intro = pair(t("intro"), s.intro, { area: true, rows: 3 });
    var links = (s.links || []).slice();
    var linkBox = h("div", { class: "links" });
    var rows = [];
    var draw = function () {
      linkBox.textContent = ""; rows = [];
      links.forEach(function (l, i) {
        var lab = pair(t("label"), l.label), url = inp(l.url, { dir: "ltr", ph: "https://…" });
        rows.push(function () { return { label: lab.get(), url: url.value.trim() }; });
        linkBox.appendChild(h("div", { class: "link-row" }, lab.node, fld(t("url"), url), h("button", { class: "btn danger sm", type: "button", onclick: function () { links = rows.map(function (g) { return g(); }); links.splice(i, 1); markDirty(); draw(); } }, t("del"))));
      });
    };
    draw();
    ed.appendChild(h("div", { class: "ed-head" }, h("div", null, h("h1", null, t("siteSettings")))));
    ed.appendChild(section(t("text"), h("div", null, name.node, tag.node, owner.node, intro.node)));
    ed.appendChild(section(t("links"), h("div", null, linkBox, h("button", { class: "btn", type: "button", onclick: function () { links = rows.map(function (g) { return g(); }); links.push({ label: {}, url: "" }); markDirty(); draw(); } }, t("addLink")))));
    ed.appendChild(h("div", { class: "save-bar", id: "saveBar" }, h("span", { class: "muted small" }, t("unsaved")), h("button", { class: "btn primary", type: "button", onclick: function () {
      var body = { name: name.get(), tagline: tag.get(), owner: owner.get(), intro: intro.get(), links: rows.map(function (g) { return g(); }).filter(function (l) { return l.url; }) };
      api("PUT", "site", body).then(function (st) { load(st); S.dirty = false; renderEditor(); toast(t("saved")); }).catch(function (e) { toast(e.message, true); });
    } }, t("save"))));
  }

  function accountView(ed) {
    var user = inp("", { dir: "ltr", ph: "admin" }), old = inp("", { dir: "ltr", type: "password" }), nw = inp("", { dir: "ltr", type: "password" });
    ed.appendChild(h("div", { class: "ed-head" }, h("div", null, h("h1", null, t("account")))));
    ed.appendChild(section(t("account"), h("div", null, fld(t("user"), user, true), fld(t("oldPass"), old, true), fld(t("newPass"), nw, true),
      h("div", { class: "row-end" }, h("button", { class: "btn primary", type: "button", onclick: function () {
        api("POST", "password", { old: old.value, new: nw.value, user: user.value.trim() }).then(function () { S.dirty = false; toast(t("passChanged")); setTimeout(function () { location.reload(); }, 1200); }).catch(function (e) { toast(e.message, true); });
      } }, t("change"))))));
    S.dirty = false;
  }

  api("GET", "state").then(function (st) { load(st); if (S.apps.length) S.sel = S.apps[0].slug; renderList(); renderEditor(); }).catch(function (e) { toast(e.message, true); });
})();
