// The display settings: which stats, card row parts and layout the reader
// sees, on the search page and the deck page. A setting is a class
// "v-<token>" on the root, so the CSS needs no request. The tokens are in the
// cookie kf_view, which this script reads before the page paints, so the
// page has no flash. A signed-in reader also keeps them in the login
// service, as the setting "decks.view" (mklvAccount of mklv-ui), so they
// follow the reader to each device. "-" is the saved choice of no token, so
// a reset reaches the other devices too.
(() => {
  const NAME = "kf_view";
  const KEY = "decks.view";
  const root = document.documentElement;

  const parse = (s) => s.split(".").filter((t) => t && t !== "-");

  const read = () => {
    const m = document.cookie.match(new RegExp(`(?:^|; )${NAME}=([^;]*)`));
    return m ? parse(decodeURIComponent(m[1])) : [];
  };

  const store = (tokens) => {
    document.cookie =
      `${NAME}=${encodeURIComponent(tokens.join("."))}; path=/; max-age=31536000; samesite=lax` +
      (location.protocol === "https:" ? "; secure" : "");
  };

  const apply = (tokens) => {
    for (const c of [...root.classList]) {
      if (c.startsWith("v-")) root.classList.remove(c);
    }
    for (const t of tokens) root.classList.add(`v-${t}`);
    document.dispatchEvent(new CustomEvent("kfview", { detail: { tokens } }));
  };

  apply(read());

  // The menu: a box for each token, on while the setting is on.
  const wire = () => {
    const menu = document.getElementById("view-menu");
    if (!menu) return;

    const boxes = [...menu.querySelectorAll("input[data-token]")];
    const off = (b) => b.dataset.off === "true";
    const sync = () => {
      const tokens = read();
      for (const b of boxes) {
        const set = tokens.includes(b.dataset.token);
        b.checked = off(b) ? !set : set;
      }
    };

    sync();
    document.addEventListener("kfview", sync);
    menu.addEventListener("change", (e) => {
      if (e.target !== menu && !e.target.matches?.("[data-token]")) return;
      const tokens = boxes
        .filter((b) => (off(b) ? !b.checked : b.checked))
        .map((b) => b.dataset.token);
      store(tokens);
      apply(tokens);
      globalThis.mklvAccount?.save(KEY, tokens.join(".") || "-");
    });
    menu.querySelector("[data-reset]")?.addEventListener("click", () => {
      for (const b of boxes) b.checked = off(b);
      menu.dispatchEvent(new Event("change"));
    });
  };

  // The account of a signed-in reader wins on a new device.
  document.addEventListener("mklv:account", (e) => {
    const saved = e.detail?.settings?.[KEY];
    if (saved === undefined) return;
    const tokens = parse(saved);
    if (tokens.join(".") === read().join(".")) return;
    store(tokens);
    apply(tokens);
  });

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", wire, { once: true });
  } else wire();
})();

// The switches of the account in the Display dialog (Show Mine, tags, details
// and notes) are settings of the signed-in reader. A change posts to /prefs
// and loads the page again, so the deck page and the previews show or leave
// out the part.
(() => {
  // The switches load when the dialog opens, so a page makes no read of them.
  document.addEventListener("click", async (e) => {
    if (!e.target.closest?.("#view-btn")) return;
    const part = document.getElementById("view-prefs");
    if (!part) return;
    try {
      const r = await fetch(part.dataset.url, { credentials: "same-origin" });
      if (r.status === 200) part.innerHTML = await r.text();
      else if (r.status === 204) part.innerHTML = "";
      else part.innerHTML = '<p class="hint" role="status">Could not load your settings.</p>';
    } catch {
      part.innerHTML = '<p class="hint" role="status">Could not load your settings.</p>';
    }
  });

  const say = (box, msg) => {
    const p = box.closest("fieldset")?.querySelector("[role=status]");
    if (p) p.textContent = msg;
  };

  document.addEventListener("change", async (e) => {
    const box = e.target.closest?.("input[data-pref]");
    if (!box) return;
    const all = [...box.closest("fieldset").querySelectorAll("input[data-pref]")];
    for (const b of all) b.disabled = true;
    try {
      const r = await fetch(
        `/prefs?name=${encodeURIComponent(box.dataset.pref)}&show=${box.checked ? 1 : 0}`,
        { method: "POST", credentials: "same-origin" },
      );
      if (r.ok) {
        // The page loads again; the dialog opens again with it.
        try {
          sessionStorage.setItem("kf-reopen-view", "1");
        } catch {}
        location.reload();
        return;
      }
      box.checked = !box.checked;
      say(box, (await r.text()).trim() || "The setting did not save. Try again.");
    } catch {
      box.checked = !box.checked;
      say(box, "The setting did not save. Check the connection.");
    }
    for (const b of all) b.disabled = false;
  });
})();

// After a change of the account switches the page loaded again: open the
// Display dialog where the reader left it.
(() => {
  const reopen = () => {
    let on = false;
    try {
      on = sessionStorage.getItem("kf-reopen-view") === "1";
      sessionStorage.removeItem("kf-reopen-view");
    } catch {}
    if (on) document.getElementById("view-btn")?.click();
  };
  if (document.readyState === "loading")
    document.addEventListener("DOMContentLoaded", reopen, { once: true });
  else reopen();
})();
