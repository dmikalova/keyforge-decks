// enhance.js draws an enhanced card in the browser. It draws the Master
// Vault card image, then generated parts: the enhancement plate and the
// printed Æmber ribbon. Then it draws the bonus icons (our SVG icons) and
// the house icons (the Master Vault house badges) on the plate.
//
// The sizes and the plate colors come from a layout that keyforge-data
// scan-sprites measures on the card scans. The page uses no scan pixels.
// The bucket sends CORS headers, and the images load with crossOrigin, so
// the canvas can export a PNG.
//
// The column order is the order of the print: the house bonus icons, then
// the printed Æmber (moved down under the house icons), then the other
// bonus icons in the Master Vault order. A card has at most 5 places.
(function () {
  "use strict";

  const BUCKET = "https://storage.googleapis.com/mklv-keyforge-cards-public/images/";
  const SPRITES = BUCKET + "enhance/v2/";
  const CARDS = BUCKET + "cards/";
  const ICONS = BUCKET + "icons/";
  const KINDS = new Set(["amber", "capture", "damage", "draw", "discard", "power"]);
  // NO_BADGE is the houses without a Master Vault house badge.
  const NO_BADGE = new Set(["elders"]);

  const images = new Map();

  // loadImage loads an image for a canvas. The canvas param keeps it apart
  // from a cached copy that loaded without CORS (the hover image), which
  // would taint the canvas.
  function loadImage(url) {
    if (!images.has(url)) {
      images.set(
        url,
        new Promise((resolve, reject) => {
          const img = new Image();
          img.crossOrigin = "anonymous";
          img.onload = () => resolve(img);
          img.onerror = () => reject(new Error("cannot load " + url));
          img.src = url + (url.includes("?") ? "&" : "?") + "canvas=1";
        }),
      );
    }
    return images.get(url);
  }

  let layoutPromise;

  // loadLayout loads the layout once.
  function loadLayout() {
    if (!layoutPromise) {
      // The minute in the query keeps an old layout out of the bucket cache.
      const minute = Math.floor(Date.now() / 60000);
      layoutPromise = fetch(SPRITES + "layout.json?m=" + minute, { mode: "cors" }).then((r) => {
        if (!r.ok) throw new Error("layout: " + r.status);
        return r.json();
      });
    }
    return layoutPromise;
  }

  // spriteURL is the URL of a file of the layout. The build in the query
  // makes each new build skip the old files in the bucket cache.
  function spriteURL(layout, file) {
    return SPRITES + file + "?v=" + (layout.build || 0);
  }

  function slug(s) {
    return String(s)
      .toLowerCase()
      .replace(/[^a-z0-9]/g, "");
  }

  function isHouse(icon) {
    return !KINDS.has(String(icon).toLowerCase());
  }

  // column returns the places of the column, top to bottom: {kind, key}.
  function column(layout, amber, icons) {
    const houses = icons.filter(isHouse).map((h) => ({ kind: "house", key: slug(h) }));
    const printed = Array.from({ length: amber }, () => ({ kind: "printed" }));
    const others = icons
      .filter((i) => !isHouse(i))
      .map((i) => ({ kind: "bonus", key: i.toLowerCase() }));
    return houses.concat(printed, others).slice(0, place(layout).max);
  }

  // place is the column of the places on a Master Vault card image.
  function place(layout) {
    return layout.place || layout.column;
  }

  function slotY(layout, k) {
    return place(layout).y0 + place(layout).step * k;
  }

  // iconURL is the URL of the icon of a bonus kind or of a house.
  function iconURL(p) {
    if (p.kind === "house") return ICONS + "house-circle/" + p.key + ".webp";
    return ICONS + "bonus/" + (p.key === "amber" ? "aember" : p.key) + ".svg";
  }

  // hash is a small seeded number in 0..1, so the lightning of a place
  // is the same on each draw.
  function hash(n) {
    const x = Math.sin(n * 12.9898 + 78.233) * 43758.5453;
    return x - Math.floor(x);
  }

  // platePath adds the outline of a plate from place a to place b, as on
  // the print-and-play cards: a cut corner at the top left, a notch in the
  // left edge between two places, and a point at the bottom left.
  function platePath(ctx, layout, a, b, x0, x1, s) {
    const h = layout.cell.half;
    const top = slotY(layout, a) - h;
    const bottom = slotY(layout, b) + h;
    ctx.beginPath();
    ctx.moveTo(x0 * s, (top + 4) * s);
    ctx.lineTo((x0 + 4) * s, top * s);
    ctx.lineTo(x1 * s, top * s);
    ctx.lineTo(x1 * s, (bottom - 8) * s);
    ctx.lineTo((x0 + 3) * s, (bottom + 4) * s);
    ctx.lineTo(x0 * s, (bottom + 1) * s);
    for (let k = b; k > a; k--) {
      const y = slotY(layout, k) - place(layout).step / 2;
      ctx.lineTo(x0 * s, (y + 3) * s);
      ctx.lineTo((x0 + 3) * s, y * s);
      ctx.lineTo(x0 * s, (y - 3) * s);
    }
    ctx.closePath();
  }

  // drawPlate draws the enhancement plate from place a to place b: a dark
  // blue band with lightning, in the colors measured on the scans.
  function drawPlate(ctx, layout, a, b, s) {
    const p = layout.plate;
    ctx.save();
    platePath(ctx, layout, a, b, p.x0, p.x1, s);
    const g = ctx.createLinearGradient(p.x0 * s, 0, p.x1 * s, 0);
    g.addColorStop(0, p.dark);
    g.addColorStop(0.35, p.fill);
    g.addColorStop(1, p.dark);
    ctx.fillStyle = g;
    ctx.fill();
    ctx.clip();
    ctx.strokeStyle = p.light;
    ctx.shadowColor = p.light;
    ctx.shadowBlur = 2 * s;
    ctx.lineWidth = 0.6 * s;
    for (let k = a; k <= b; k++) {
      const y0 = slotY(layout, k) - layout.cell.half;
      for (let n = 0; n < 2; n++) {
        ctx.beginPath();
        let x = p.x0 + 2 + 5 * hash(k * 7 + n);
        let y = y0 + 2 + 6 * hash(k * 11 + n);
        ctx.moveTo(x * s, y * s);
        for (let i = 0; i < 4; i++) {
          x = p.x0 + 2 + 9 * hash(k * 13 + n * 5 + i);
          y += 4 + 3 * hash(k * 17 + n * 3 + i);
          ctx.lineTo(x * s, y * s);
        }
        ctx.stroke();
      }
    }
    ctx.restore();
    ctx.save();
    platePath(ctx, layout, a, b, p.x0, p.x1, s);
    ctx.strokeStyle = p.dark;
    ctx.lineWidth = 1 * s;
    ctx.stroke();
    ctx.restore();
  }

  // ribbonColor reads the color of the printed Æmber ribbon of the base
  // card, left of the first Æmber at place 0. It returns the mean color of
  // the lighter half of the pixels, and a dark copy for the outline.
  function ribbonColor(ctx, layout, s) {
    const p = layout.plate;
    const y = slotY(layout, 0);
    const x0 = Math.round((p.x0 + 2) * s);
    const w = Math.max(1, Math.round(5 * s));
    const y0 = Math.round((y - 8) * s);
    const h = Math.max(1, Math.round(16 * s));
    const d = ctx.getImageData(x0, y0, w, h).data;
    const px = [];
    for (let i = 0; i < d.length; i += 4) px.push([d[i], d[i + 1], d[i + 2]]);
    px.sort((a, b) => a[0] + a[1] + a[2] - (b[0] + b[1] + b[2]));
    const mid = px.slice(Math.floor(px.length * 0.4), Math.ceil(px.length * 0.9));
    const m = [0, 1, 2].map((c) => Math.round(mid.reduce((t, q) => t + q[c], 0) / mid.length));
    return {
      fill: `rgb(${m[0]},${m[1]},${m[2]})`,
      dark: `rgb(${m[0] >> 1},${m[1] >> 1},${m[2] >> 1})`,
      light: `rgb(${Math.min(255, m[0] + 60)},${Math.min(255, m[1] + 60)},${Math.min(255, m[2] + 60)})`,
    };
  }

  // drawRibbon draws one printed Æmber ribbon part at place k: a band in
  // the ribbon color of the base card, with a point at the bottom.
  function drawRibbon(ctx, layout, k, color, s) {
    const p = layout.plate;
    const y = slotY(layout, k);
    const h = layout.cell.half;
    const x0 = p.x0 + 1;
    const x1 = place(layout).x;
    ctx.save();
    ctx.beginPath();
    ctx.moveTo(x0 * s, (y - h) * s);
    ctx.lineTo((x0 + 6) * s, (y - h + 5) * s);
    ctx.lineTo(x1 * s, (y - h + 5) * s);
    ctx.lineTo(x1 * s, (y + h) * s);
    ctx.lineTo((x0 + 6) * s, (y + h) * s);
    ctx.lineTo(x0 * s, (y + h + 5) * s);
    ctx.closePath();
    ctx.fillStyle = color.fill;
    ctx.fill();
    ctx.strokeStyle = color.dark;
    ctx.lineWidth = 0.8 * s;
    ctx.stroke();
    // The lighter chevron inside the ribbon.
    ctx.beginPath();
    ctx.moveTo((x0 + 3) * s, (y - h + 6) * s);
    ctx.lineTo((x0 + 9) * s, y * s);
    ctx.lineTo((x0 + 3) * s, (y + h - 2) * s);
    ctx.strokeStyle = color.light;
    ctx.lineWidth = 0.7 * s;
    ctx.stroke();
    ctx.restore();
  }

  // drawIcon draws a bonus icon or a house badge, centered on place k.
  // A house without a Master Vault badge (Elders) gets its circle from
  // the scanned card backs.
  async function drawIcon(ctx, layout, p, k, s) {
    const c = p.kind === "house" && NO_BADGE.has(p.key) && layout.sprites["circle/" + p.key];
    const img = await loadImage(c ? spriteURL(layout, c.file) : iconURL(p));
    const pl = layout.plate;
    // The icon files have a 4 % margin around the icon.
    const size = (p.kind === "house" ? 2 * pl.house_r : pl.icon) / 0.92;
    const x = place(layout).x - size / 2;
    const y = slotY(layout, k) - size / 2;
    ctx.drawImage(img, x * s, y * s, size * s, size * s);
  }

  // compose draws a card and returns the canvas. card is the image path
  // under images/cards/ (set/number.webp), amber the printed Æmber, and
  // icons the bonus icons of the copy in the Master Vault order. scale is
  // the canvas size over 300 x 420.
  async function compose({ card, amber = 0, icons = [], scale = 2 }) {
    const layout = await loadLayout();
    const base = await loadImage(card.startsWith("http") ? card : CARDS + card);
    const [w, h] = layout.card;
    const canvas = document.createElement("canvas");
    canvas.width = w * scale;
    canvas.height = h * scale;
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    ctx.imageSmoothingQuality = "high";
    ctx.drawImage(base, 0, 0, canvas.width, canvas.height);
    const col = column(layout, amber, icons);
    const nHouse = col.filter((p) => p.kind === "house").length;
    const moved = nHouse > 0 && amber > 0;
    const ribbon = moved ? ribbonColor(ctx, layout, scale) : null;

    // The plate: one for each run of enhancement places.
    let start = -1;
    col.forEach((p, k) => {
      const on = p.kind !== "printed";
      if (on && start < 0) start = k;
      const next = col[k + 1];
      if (on && (!next || next.kind === "printed")) {
        drawPlate(ctx, layout, start, k, scale);
        start = -1;
      }
    });

    // The printed Æmber moves down under the house icons. Without a house
    // icon, it stays as printed on the base card.
    for (const [k, p] of col.entries()) {
      if (p.kind === "printed" && moved) {
        drawRibbon(ctx, layout, k, ribbon, scale);
        await drawIcon(ctx, layout, { kind: "bonus", key: "amber" }, k, scale);
      }
      if (p.kind === "house" || p.kind === "bonus") await drawIcon(ctx, layout, p, k, scale);
    }
    return canvas;
  }

  // toImage turns a canvas into a PNG blob in an <img>, with a Download
  // link and, on phones, a Share button.
  async function toImage(canvas, name) {
    const blob = await new Promise((resolve, reject) =>
      canvas.toBlob((b) => (b ? resolve(b) : reject(new Error("no blob"))), "image/png"),
    );
    const url = URL.createObjectURL(blob);
    const fig = document.createElement("figure");
    fig.className = "enh-fig";
    const img = document.createElement("img");
    img.src = url;
    img.alt = name;
    img.width = canvas.width / 2;
    img.height = canvas.height / 2;
    const bar = document.createElement("figcaption");
    const a = document.createElement("a");
    a.href = url;
    a.download = slug(name) + ".png";
    a.textContent = "Download";
    a.className = "enh-download";
    bar.append(a);
    const file = new File([blob], a.download, { type: "image/png" });
    if (navigator.canShare && navigator.canShare({ files: [file] })) {
      const b = document.createElement("button");
      b.type = "button";
      b.textContent = "Share";
      b.addEventListener("click", () =>
        navigator.share({ files: [file], title: name }).catch(() => {}),
      );
      bar.append(" ", b);
    }
    fig.append(img, bar);
    return { fig, img, blob };
  }

  window.KFEnhance = {
    compose,
    drawPlate,
    drawIcon,
    toImage,
    loadLayout,
    loadImage,
    spriteURL,
    column,
    SPRITES,
    CARDS,
    ICONS,
  };
})();
