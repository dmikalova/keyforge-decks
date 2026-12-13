// enhance-view.js shows the enhanced image of an enhanced card copy in its
// card view, on a deck page and in the peek of a deck preview. The server
// gives the image of such a view an ID of kfenh- and the spec of the copy
// as base64 JSON. The card views are templates or fragments that the peek
// clones, so the script watches for such an image to come into the page,
// then draws it once and keeps the PNG.
//
// A page with an enhanced copy also loads all the layers while the browser
// is idle, so a card view opens with its enhanced image at once.
(() => {
  const E = window.KFEnhance;
  if (!E) return;
  const PREFIX = "kfenh-";
  const urls = new Map();

  const specOf = (id) => {
    const b64 = id.slice(PREFIX.length).replace(/-/g, "+").replace(/_/g, "/");
    const bytes = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
    return JSON.parse(new TextDecoder().decode(bytes));
  };

  // pngURL draws the enhanced image of an image ID, once.
  const pngURL = (id) => {
    if (!urls.has(id)) {
      urls.set(
        id,
        E.compose({ ...specOf(id), scale: 2 }).then(
          (canvas) =>
            new Promise((resolve, reject) =>
              canvas.toBlob(
                (b) => (b ? resolve(URL.createObjectURL(b)) : reject(new Error("no blob"))),
                "image/png",
              ),
            ),
        ),
      );
    }
    return urls.get(id);
  };

  const upgrade = (img) => {
    if (img.dataset.enhanced) return;
    img.dataset.enhanced = "1";
    pngURL(img.id)
      .then((url) => {
        img.src = url;
      })
      .catch((err) => {
        // Keep the plain card image.
        console.warn("enhanced image", err);
      });
  };

  const scan = (root) => {
    if (root.nodeType !== 1) return;
    const sel = `img[id^="${PREFIX}"]`;
    if (root.matches(sel)) upgrade(root);
    for (const img of root.querySelectorAll(sel)) upgrade(img);
  };

  // enhanced reports whether the page shows an enhanced copy: a card view
  // template of a deck page, or a bonus icon in a deck preview.
  const enhanced = () =>
    [...document.querySelectorAll("template")].some((t) =>
      t.content.querySelector(`img[id^="${PREFIX}"]`),
    ) || document.querySelector(".card-row .pip") !== null;

  const start = () => {
    new MutationObserver((muts) => {
      for (const m of muts) for (const n of m.addedNodes) scan(n);
    }).observe(document.body, { childList: true, subtree: true });
    scan(document.body);
    if (enhanced()) E.preload();
  };

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();
