// cardart-overlay-view.js shows the overlay image of an enhanced card copy in its
// card view, on a deck page and in the peek of a deck preview. The server
// gives the image of such a view an ID of kfcao- and the spec of the copy
// as base64 JSON. The card views are templates or fragments that the peek
// clones, so the script watches for such an image to come into the page,
// then draws it once and keeps the image.
//
// The script installs the service worker (sw.js). When the worker controls
// the page, the image is its /cardart-overlay/<spec>.png URL, so it opens in a new
// tab and works as a link. Before that, the image is a PNG blob.
//
// On a deck page the script draws the image of each card view template
// while the browser is idle, and puts it in the template, so a hover shows
// the overlay image at once. A page with only previews loads the layers.
(() => {
  const E = window.KFCardartOverlay;
  if (!E) return;
  const PREFIX = "kfcao-";
  const SEL = `img[id^="${PREFIX}"]`;
  const urls = new Map();
  const sw = navigator.serviceWorker;

  sw?.register("/sw.js", { scope: "/", updateViaCache: "none" }).catch(() => {});

  const specOf = (id) => {
    const b64 = id.slice(PREFIX.length).replace(/-/g, "+").replace(/_/g, "/");
    const bytes = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
    return JSON.parse(new TextDecoder().decode(bytes));
  };

  const blobURL = (id) =>
    E.compose({ ...specOf(id), scale: 2 }).then(
      (canvas) =>
        new Promise((resolve, reject) =>
          canvas.toBlob(
            (b) => (b ? resolve(URL.createObjectURL(b)) : reject(new Error("no blob"))),
            "image/png",
          ),
        ),
    );

  // decoded loads url into the image cache of the page, so an <img> with it
  // shows at once.
  const decoded = (url) => {
    const img = new Image();
    img.src = url;
    return img.decode().then(() => url);
  };

  // fromWorker is the worker URL of an image ID, if the worker draws it. An
  // old worker sends the request to the server, which answers an image
  // request with the plain card: that is not an overlay image.
  const fromWorker = (id) => {
    const url = "/cardart-overlay/" + id.slice(PREFIX.length) + ".png";
    return fetch(url, { redirect: "manual" }).then((r) =>
      r.ok && r.headers.get("X-KF-Overlay") ? decoded(url) : Promise.reject(new Error("no worker")),
    );
  };

  // imageURL draws the overlay image of an image ID, once: the worker URL
  // when the worker controls the page and draws it, else a PNG blob.
  const imageURL = (id) => {
    if (!urls.has(id)) {
      const url = sw?.controller
        ? fromWorker(id).catch(() => blobURL(id).then(decoded))
        : blobURL(id).then(decoded);
      urls.set(id, url);
      url.catch(() => urls.delete(id));
    }
    return urls.get(id);
  };

  // The reader can turn the overlays off in the display menu (view.js): the
  // views then show the plain card image.
  const off = () => document.documentElement.classList.contains("v-no-overlay");

  const upgrade = (img) => {
    if (img.dataset.overlay || off()) return;
    img.dataset.overlay = "1";
    img.dataset.plain ||= img.src;
    imageURL(img.id)
      .then((url) => {
        if (!off()) img.src = url;
      })
      .catch((err) => {
        // Keep the plain card image.
        console.warn("overlay image", err);
      });
  };

  const scan = (root) => {
    if (root.nodeType !== 1) return;
    if (root.matches(SEL)) upgrade(root);
    for (const img of root.querySelectorAll(SEL)) upgrade(img);
  };

  const templateImages = () =>
    [...document.querySelectorAll("template")].flatMap((t) => [...t.content.querySelectorAll(SEL)]);

  // ahead draws the images of the templates one at a time while the
  // browser is idle. A clone of a template then has the overlay image.
  const ahead = (imgs) => {
    const idle = window.requestIdleCallback || ((f) => setTimeout(f, 50));
    const next = () => {
      const img = imgs.shift();
      if (!img || off()) return;
      img.dataset.plain ||= img.src;
      imageURL(img.id)
        .then((url) => {
          if (off()) return;
          img.src = url;
          img.dataset.overlay = "1";
        })
        .catch(() => {})
        .finally(() => idle(next));
    };
    idle(next);
  };

  // A change of the setting (view.js) puts the plain images back, or draws
  // the overlays of the views that the page has.
  const every = () => [...document.querySelectorAll(SEL), ...templateImages()];
  document.addEventListener("kfview", () => {
    if (off()) {
      for (const img of every()) {
        if (img.dataset.plain) img.src = img.dataset.plain;
        delete img.dataset.overlay;
      }
      return;
    }
    const imgs = every().filter((i) => !i.dataset.overlay);
    for (const img of imgs) img.dataset.plain ||= img.src;
    if (imgs.length > 0) ahead(imgs);
  });

  const start = () => {
    new MutationObserver((muts) => {
      for (const m of muts) for (const n of m.addedNodes) scan(n);
    }).observe(document.body, { childList: true, subtree: true });
    scan(document.body);
    const imgs = templateImages();
    if (imgs.length > 0) ahead(imgs);
    else if (document.querySelector(".card-row .pip")) E.preload();
  };

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();
