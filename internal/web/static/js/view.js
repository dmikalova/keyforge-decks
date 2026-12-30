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
    menu.addEventListener("change", () => {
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
