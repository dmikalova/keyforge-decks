// enhance-deck.js shows the enhanced image of each enhanced card copy of a
// deck page in its card view. The page lists the copies in the
// enhanced-cards JSON, by the element ID of the view image. The card views
// are templates that the peek clones, so the script watches for the image
// to come into the page, then draws it once and keeps the PNG.
(() => {
  const data = document.getElementById("enhanced-cards");
  if (!data || !window.KFEnhance) return;
  const specs = JSON.parse(data.textContent);
  const urls = new Map();

  // pngURL draws the enhanced image of the view image id, once.
  const pngURL = (id) => {
    if (!urls.has(id)) {
      urls.set(
        id,
        window.KFEnhance.compose({ ...specs[id], scale: 2 }).then(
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
    if (!specs[img.id] || img.dataset.enhanced) return;
    img.dataset.enhanced = "1";
    pngURL(img.id)
      .then((url) => {
        img.src = url;
      })
      .catch((err) => {
        // Keep the plain card image.
        console.warn("enhanced image", img.id, err);
      });
  };

  const scan = (root) => {
    if (root.nodeType !== 1) return;
    if (root.matches("img[id]")) upgrade(root);
    for (const img of root.querySelectorAll("img[id]")) upgrade(img);
  };

  new MutationObserver((muts) => {
    for (const m of muts) for (const n of m.addedNodes) scan(n);
  }).observe(document.body, { childList: true, subtree: true });
  scan(document.body);
})();
