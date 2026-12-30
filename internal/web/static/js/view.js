// The display settings: which stats, card row parts and layout the reader
// sees, on the search page and the deck page. A setting is a class
// "v-<token>" on the root, so the CSS needs no request. The tokens are in the
// cookie kf_view, which the server writes for a signed-in reader (view.go).
// This script runs before the page paints, so the page has no flash.
(() => {
  const NAME = "kf_view";
  const root = document.documentElement;

  const read = () => {
    const m = document.cookie.match(new RegExp(`(?:^|; )${NAME}=([^;]*)`));
    return m ? decodeURIComponent(m[1]).split(".").filter(Boolean) : [];
  };

  const apply = (tokens) => {
    for (const c of [...root.classList]) {
      if (c.startsWith("v-")) root.classList.remove(c);
    }
    for (const t of tokens) root.classList.add(`v-${t}`);
    // The hover peek is a mklv-ui script: it reads this attribute.
    if (tokens.includes("no-peek")) root.dataset.mkPeekHover = "off";
    else delete root.dataset.mkPeekHover;
  };

  apply(read());

  // The menu: a box for each token, on while the setting is on.
  const wire = () => {
    const menu = document.getElementById("view-menu");
    if (!menu) return;

    const boxes = [...menu.querySelectorAll("input[data-token]")];
    const sync = () => {
      const tokens = read();
      for (const b of boxes) {
        const set = tokens.includes(b.dataset.token);
        b.checked = b.dataset.off === "true" ? !set : set;
      }
    };

    sync();
    menu.addEventListener("change", () => {
      const tokens = boxes
        .filter((b) => (b.dataset.off === "true" ? !b.checked : b.checked))
        .map((b) => b.dataset.token);
      const value = tokens.join(".");
      document.cookie =
        `${NAME}=${encodeURIComponent(value)}; path=/; max-age=31536000; samesite=lax` +
        (location.protocol === "https:" ? "; secure" : "");
      apply(tokens);
      // A signed-in reader keeps the settings in the account too.
      fetch("/view", {
        method: "POST",
        headers: { "Content-Type": "text/plain" },
        body: value,
        credentials: "same-origin",
        keepalive: true,
      }).catch(() => {});
    });
    menu.querySelector("[data-reset]")?.addEventListener("click", () => {
      for (const b of boxes) b.checked = b.dataset.off === "true";
      menu.dispatchEvent(new Event("change"));
    });
  };

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", wire, { once: true });
  } else wire();
})();
