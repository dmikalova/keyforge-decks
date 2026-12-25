// cardart-overlay-sw.js is the service worker part of the overlay images. sw.js
// loads cardart-overlay.js, then this file. The worker answers each
// /cardart-overlay/<spec>.png request with the image that cardart-overlay.js draws, so an
// overlay image opens in a new tab, reloads and works as a bookmark.
(() => {
  const E = self.KFCardartOverlay;
  const PREFIX = "/cardart-overlay/";
  // The images that the worker drew, by URL, while it runs.
  const drawn = new Map();

  const specOf = (name) => {
    const b64 = name
      .replace(/\.png$/, "")
      .replace(/-/g, "+")
      .replace(/_/g, "/");
    const bytes = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
    return JSON.parse(new TextDecoder().decode(bytes));
  };

  const draw = (url) => {
    if (!drawn.has(url)) {
      const name = new URL(url).pathname.slice(PREFIX.length);
      drawn.set(
        url,
        E.compose({ ...specOf(name), scale: 2 })
          .then((canvas) => canvas.convertToBlob({ type: "image/png" }))
          .catch((err) => {
            drawn.delete(url);
            throw err;
          }),
      );
    }
    return drawn.get(url);
  };

  self.addEventListener("install", (e) => {
    self.skipWaiting();
    // Send only the overlay images to the worker where the browser can:
    // every other request goes to the network with no worker start.
    if (e.addRoutes) {
      e.waitUntil(
        e
          .addRoutes([
            {
              condition: { urlPattern: new URLPattern({ pathname: PREFIX + "*" }) },
              source: "fetch-event",
            },
            { condition: { urlPattern: new URLPattern({ pathname: "/*" }) }, source: "network" },
          ])
          .catch(() => {}),
      );
    }
  });
  self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

  self.addEventListener("fetch", (e) => {
    const url = new URL(e.request.url);
    if (url.origin !== self.location.origin || !url.pathname.startsWith(PREFIX)) return;
    e.respondWith(
      draw(url.href).then(
        (blob) =>
          new Response(blob, {
            headers: {
              "Content-Type": "image/png",
              "Cache-Control": "no-store",
              "X-KF-Overlay": "1",
            },
          }),
        // The server page draws the image in the page instead.
        () => fetch(e.request),
      ),
    );
  });
})();
