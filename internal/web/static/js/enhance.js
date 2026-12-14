// enhance.js draws an enhanced card in the browser. It draws the Master
// Vault card image, then the generated layers of each place of the column:
// the enhancement plates, the bonus icons, the house badges and the printed
// Æmber ribbons.
//
// keyforge-data (kfdata enhance publish) makes the layers and a layout with
// the box of each place. The layers have their fit and the Master Vault
// tone already. The bucket sends CORS headers, and the images load with
// crossOrigin, so the canvas can export a PNG.
//
// The column order is the order of the print: the house bonus icons, then
// the printed Æmber (moved down under the house icons), then the other
// bonus icons in the Master Vault order. A card has at most 5 places.
//
// The script tag can set the layer folder (data-sprites) and the card image
// folder (data-cards). The review page of keyforge-data uses a local run.
//
// The service worker (sw.js) loads this file too: it draws the image of an
// /enhanced/ URL with no page. So the code uses no DOM outside toImage.
(function () {
  "use strict";

  const BUCKET = "https://storage.googleapis.com/mklv-keyforge-cards-public/images/";
  const inPage = typeof document !== "undefined";
  const script = inPage ? document.currentScript : null;
  const config = {
    sprites: script?.dataset.sprites || BUCKET + "enhance/v3/",
    cards: script?.dataset.cards || BUCKET + "cards/",
    gigantic: { scale: 0.69, x: -0.9, y: 3.5 },
  };
  // Elders has no Master Vault house badge: its circle comes from the
  // scanned card backs.
  const CIRCLE = BUCKET + "enhance/v2/circle/";
  const KINDS = new Set(["amber", "capture", "damage", "draw", "discard", "power"]);
  // RIBBON_OF is the house whose ribbon a house prints with.
  const RIBBON_OF = { elders: "mars" };
  const PLACES = 5;

  const images = new Map();

  // newCanvas is a canvas of w x h: a page canvas, or an OffscreenCanvas in
  // the service worker.
  function newCanvas(w, h) {
    if (!inPage) return new OffscreenCanvas(w, h);
    const c = document.createElement("canvas");
    c.width = w;
    c.height = h;
    return c;
  }

  // loadImage loads an image for a canvas. The canvas param keeps it apart
  // from a cached copy that loaded without CORS (the hover image), which
  // would taint the canvas.
  function loadImage(url) {
    if (!images.has(url)) {
      const src = url + (url.includes("?") ? "&" : "?") + "canvas=1";
      if (!inPage) {
        images.set(
          url,
          fetch(src, { mode: "cors" }).then((r) => {
            if (!r.ok) throw new Error("cannot load " + url);
            return r.blob().then((b) => createImageBitmap(b));
          }),
        );
        return images.get(url);
      }
      images.set(
        url,
        new Promise((resolve, reject) => {
          const img = new Image();
          img.crossOrigin = "anonymous";
          img.onload = () => resolve(img);
          img.onerror = () => reject(new Error("cannot load " + url));
          img.src = src;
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
      layoutPromise = fetch(config.sprites + "layout.json?m=" + minute, { mode: "cors" })
        .then((r) => {
          if (!r.ok) throw new Error("layout: " + r.status);
          return r.json();
        })
        .then((l) => ({ ...l, has: new Set(l.layers) }));
    }
    return layoutPromise;
  }

  // configure changes the folders. Call it before the first compose.
  function configure(c) {
    Object.assign(config, c);
    layoutPromise = undefined;
  }

  // layerURL is the URL of a layer. The build in the query makes each new
  // build skip the old files in the bucket cache.
  function layerURL(layout, name) {
    return config.sprites + "layers/" + name + ".webp?v=" + layout.build;
  }

  function slug(s) {
    return String(s)
      .toLowerCase()
      .replace(/[^a-z0-9]/g, "");
  }

  function isHouse(icon) {
    return !KINDS.has(String(icon).toLowerCase());
  }

  // column returns the places of the column, top to bottom: {kind, house}.
  // kind is "printed", "bonus" (a house icon) or a bonus icon kind.
  function column(amber, icons, house) {
    const houses = icons.filter(isHouse).map((h) => ({ kind: "bonus", house: slug(h) }));
    const printed = Array.from({ length: amber }, () => ({
      kind: "printed",
      house: slug(house || ""),
    }));
    const others = icons.filter((i) => !isHouse(i)).map((i) => ({ kind: i.toLowerCase() }));
    return houses.concat(printed, others).slice(0, PLACES);
  }

  // parts are the layers of the place k (from 1) of p, bottom first: a
  // layer name, or {circle: url} for a house without a badge layer.
  function parts(layout, p, k) {
    const pick = (...names) => names.find((n) => layout.has.has(n));
    switch (p.kind) {
      case "printed":
        return [
          pick(`ribbon-${RIBBON_OF[p.house] || p.house}-${k}`, `lightning-amber-${k}`),
          `gem-${k}`,
        ];
      case "amber":
        return [`lightning-amber-${k}`, `gem-${k}`];
      case "bonus":
        return [
          `lightning-${k}`,
          pick(`badge-${p.house}`) || { circle: CIRCLE + p.house + ".png" },
        ];
    }
    return [pick(`lightning-${p.kind}-${k}`, `lightning-${k}`), `icon-${p.kind}`];
  }

  // cellBox is the box of place k on the canvas: x, y, w, h. The frame f
  // is the scale (s) and the origin (x, y) of the column and the canvas
  // size (w, h), in canvas px.
  function cellBox(layout, k, f) {
    const c = layout.cell;
    return [f.x + c.x * f.s, f.y + c.y[k - 1] * f.s, c.w * f.s, c.h * f.s];
  }

  async function drawPart(ctx, layout, part, k, f) {
    const [x, y, w, h] = cellBox(layout, k, f);
    if (typeof part === "string") {
      ctx.drawImage(await loadImage(layerURL(layout, part)), x, y, w, h);
      return;
    }
    // The circle files have a 4 % margin around the circle.
    const b = layout.badge;
    const size = (2 * b.r * f.s) / 0.92;
    ctx.drawImage(
      await loadImage(part.circle),
      x + b.x * f.s - size / 2,
      y + b.y * f.s - size / 2,
      size,
      size,
    );
  }

  // stripBox is the part of the canvas that the column covers, with a
  // margin of art at the sides and the bottom, in whole canvas px: x, y, w, h.
  function stripBox(layout, f) {
    const c = layout.cell;
    const m = 8;
    const x0 = Math.max(0, Math.floor(f.x + (c.x - m) * f.s));
    // The top of the first cell is under the house logo: leave it.
    const y0 = Math.floor(f.y + c.y[0] * f.s);
    const x1 = Math.min(f.w, Math.ceil(f.x + (c.x + c.w + m) * f.s));
    const y1 = Math.min(f.h, Math.ceil(f.y + (c.y[PLACES - 1] + c.h + m) * f.s));
    return [x0, y0, x1 - x0, y1 - y0];
  }

  // coverMoved hides the printed Æmber of the base card that a house icon
  // pushed down. The mask is the printed parts at their old places. Where
  // the new layers do not cover the mask, the art around the mask bleeds
  // in, ring by ring.
  async function coverMoved(ctx, layout, col, amber, house, f) {
    await refill(
      ctx,
      stripBox(layout, f),
      f,
      async (m) => {
        for (let k = 1; k <= amber; k++) {
          for (const part of parts(layout, { kind: "printed", house }, k)) {
            await drawPart(m, layout, part, k, f);
          }
        }
      },
      async (m) => {
        for (const [i, p] of col.entries()) {
          for (const part of parts(layout, p, i + 1)) await drawPart(m, layout, part, i + 1, f);
        }
      },
    );
  }

  // logoBox is the box of the logo layers on the canvas, in whole px.
  function logoBox(layout, f) {
    const L = layout.logo;
    const x0 = Math.max(0, Math.floor(f.x + L.x * f.s));
    const y0 = Math.max(0, Math.floor(f.y + L.y * f.s));
    const x1 = Math.min(f.w, Math.ceil(f.x + (L.x + L.w) * f.s));
    const y1 = Math.min(f.h, Math.ceil(f.y + (L.y + L.h) * f.s));
    return [x0, y0, x1 - x0, y1 - y0];
  }

  async function drawLogo(ctx, layout, house, f) {
    const L = layout.logo;
    const img = await loadImage(layerURL(layout, "logo-" + house));
    ctx.drawImage(img, f.x + L.x * f.s, f.y + L.y * f.s, L.w * f.s, L.h * f.s);
  }

  // coverLogo hides the house logo of the card (was) for the logo of the
  // deck house. The corner plate of the card house covers the old logo, so
  // the new logo sits on the plate. Where the old logo reaches past the
  // plate, the art or the border around it bleeds in; the plate is no
  // source, so its dark edge does not smear out. A card with no house has
  // no logo.
  async function coverLogo(ctx, layout, was, logo, type, f) {
    if (!layout.has.has("logo-" + was)) return;
    const box = logoBox(layout, f);
    const [bx, by, bw, bh] = box;
    const printed = ctx.getImageData(bx, by, bw, bh);
    const plate = await plateCanvas(layout, was, logo, type, box, f, printed.data);
    const skip = plate ? plate.getContext("2d").getImageData(0, 0, bw, bh).data : null;
    await refill(
      ctx,
      box,
      f,
      (m) => drawLogo(m, layout, was, f),
      async (m) => {
        await drawLogo(m, layout, logo, f);
        if (plate) m.drawImage(plate, bx, by);
      },
      skip,
    );
    if (plate) ctx.drawImage(plate, bx, by);
  }

  // drawLayer draws a layer of the logo box.
  async function drawLayer(ctx, layout, name, f) {
    const L = layout.logo;
    const img = await loadImage(layerURL(layout, name));
    ctx.drawImage(img, f.x + L.x * f.s, f.y + L.y * f.s, L.w * f.s, L.h * f.s);
  }

  // boxData draws on a canvas of the box and returns its pixels.
  async function boxData([bx, by, bw, bh], draw) {
    const c = newCanvas(bw, bh);
    const m = c.getContext("2d", { willReadFrequently: true });
    m.translate(-bx, -by);
    await draw(m);
    return m.getImageData(0, 0, bw, bh);
  }

  // plateCanvas is the corner plate of house was in the box, or null: the
  // plain (creature) plate. It covers the whole corner of a creature or an
  // action. On an artifact or an upgrade the title banner starts at the
  // logo, so clipBanner keeps the printed card from the logo on.
  async function plateCanvas(layout, was, logo, type, box, f, printed) {
    const name = "plate-creature-" + was;
    if (!layout.has.has(name)) return null;
    const [, , bw, bh] = box;
    const a = await boxData(box, (m) => drawLayer(m, layout, name, f));
    if (type === "artifact" || type === "upgrade") {
      const n = await boxData(box, (m) => drawLogo(m, layout, logo, f));
      const o = await boxData(box, (m) => grownLogo(m, layout, was, f));
      clipBanner(a.data, n.data, o.data, printed, bw, bh, Math.round(f.s));
    }
    const out = newCanvas(bw, bh);
    out.getContext("2d").putImageData(a, 0, 0);
    return out;
  }

  // grownLogo draws the logo of house h grown by 1 card px: its print can
  // sit that far off.
  async function grownLogo(m, layout, h, f) {
    const g = f.s;
    for (const dy of [-g, 0, g]) {
      for (const dx of [-g, 0, g]) {
        m.save();
        m.translate(dx, dy);
        await drawLogo(m, layout, h, f);
        m.restore();
      }
    }
  }

  // clipBanner cuts the plain plate a of an artifact or upgrade in place,
  // row by row, with the new logo n, the grown old logo o and the printed
  // card p. Only the pixels of the old logo change; the printed card shows
  // everywhere else. Left of the new logo (g card px of slack) the plain
  // plate covers the old logo; under the logo the edge runs down and right
  // like the lower left edge of the banner tip, and rows above it use its
  // right edge. From there on the
  // printed card to the right runs on along the slope of the title banner,
  // so the banner and its edges continue under the new logo.
  function clipBanner(a, n, o, p, w, h, g) {
    let all = -1;
    let last = -1;
    const left = new Int32Array(h).fill(-1);
    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        if (n[4 * (y * w + x) + 3] <= 64) continue;
        if (left[y] < 0) left[y] = x;
        all = Math.max(all, x);
        last = y;
      }
    }
    for (let y = 0; y < h; y++) {
      let l = all + 1;
      if (left[y] >= 0) l = left[y] - g;
      else if (last >= 0 && y > last) l = left[last] - g + bannerRun * (y - last);
      for (let x = 0; x < w; x++) {
        const i = 4 * (y * w + x);
        if (o[i + 3] <= 64) {
          a[i + 3] = 0;
          continue;
        }
        if (x < l) continue;
        const j = cleanRight(o, w, h, x, y);
        if (j < 0) continue;
        for (let k = 0; k < 3; k++) a[i + k] = p[j + k];
        a[i + 3] = 255;
      }
    }
  }

  // bannerSlope is the rise of the title banner edges, in px a px.
  const bannerSlope = 0.25;
  // bannerRun is how far right the lower left edge of the banner tip runs
  // for each px down.
  const bannerRun = 2;

  // cleanRight is the index of the first pixel right of (x, y) along the
  // banner slope that the old logo o leaves clear, or -1.
  function cleanRight(o, w, h, x, y) {
    for (let u = x + 1; u < w; u++) {
      const v = Math.round(y - bannerSlope * (u - x));
      if (v < 0 || v >= h) return -1;
      const j = 4 * (v * w + u);
      if (o[j + 3] <= 64) return j;
    }
    return -1;
  }

  // refill fills the old mask (drawOld) in the box from the art around it,
  // where the new parts (drawNew) do not cover it. Pixels with alpha in skip
  // are no source.
  async function refill(ctx, [bx, by, bw, bh], f, drawOld, drawNew, skip) {
    const mask = newCanvas(bw, bh);
    const m = mask.getContext("2d", { willReadFrequently: true });
    m.translate(-bx, -by);
    await drawOld(m);
    const old = m.getImageData(0, 0, bw, bh).data;
    m.globalCompositeOperation = "destination-out";
    await drawNew(m);
    const left = m.getImageData(0, 0, bw, bh).data;
    let open = false;
    for (let i = 3; i < left.length; i += 4) open ||= left[i] > 64;
    if (!open) return;

    // Fill the whole old mask from the art outside it. Grow the mask by 2
    // card px first: the printed parts of a card sit up to 2 px off the
    // layers. The new layers cover the part of the fill under them.
    const n = bw * bh;
    let known = new Uint8Array(n);
    for (let i = 0; i < n; i++) known[i] = old[4 * i + 3] > 128 ? 0 : 1;
    for (let pass = 0; pass < Math.ceil(2 * f.s); pass++) known = grow(known, bw, bh);
    if (skip) for (let i = 0; i < n; i++) if (skip[4 * i + 3] > 0) known[i] = 0;
    const img = ctx.getImageData(bx, by, bw, bh);
    bleed(img.data, known, bw, bh);
    ctx.putImageData(img, bx, by);
  }

  // grow returns known with each pixel next to an unknown one unknown.
  function grow(known, w, h) {
    const out = known.slice();
    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        if (known[y * w + x]) continue;
        if (x > 0) out[y * w + x - 1] = 0;
        if (x < w - 1) out[y * w + x + 1] = 0;
        if (y > 0) out[(y - 1) * w + x] = 0;
        if (y < h - 1) out[(y + 1) * w + x] = 0;
      }
    }
    return out;
  }

  // bleed fills each pixel that is not known from the known pixels around
  // it (push-pull): it halves the image down to 1 px, averaging only the
  // known pixels, then fills each unknown pixel from the level above. The
  // fill is smooth, with no streaks.
  function bleed(px, known, w, h) {
    const levels = [];
    let c = new Float32Array(w * h * 3);
    let k = new Float32Array(w * h);
    for (let i = 0; i < w * h; i++) {
      k[i] = known[i];
      for (let j = 0; j < 3; j++) c[3 * i + j] = known[i] ? px[4 * i + j] : 0;
    }
    let lw = w;
    let lh = h;
    levels.push({ c, k, w: lw, h: lh });
    while (lw > 1 || lh > 1) {
      const nw = Math.ceil(lw / 2);
      const nh = Math.ceil(lh / 2);
      const nc = new Float32Array(nw * nh * 3);
      const nk = new Float32Array(nw * nh);
      for (let y = 0; y < lh; y++) {
        for (let x = 0; x < lw; x++) {
          const i = y * lw + x;
          const o = (y >> 1) * nw + (x >> 1);
          nk[o] += k[i];
          for (let j = 0; j < 3; j++) nc[3 * o + j] += c[3 * i + j];
        }
      }
      // Keep the sums of known pixels; a weight over 1 counts as 1 below.
      c = nc;
      k = nk;
      lw = nw;
      lh = nh;
      levels.push({ c, k, w: lw, h: lh });
    }
    for (let l = levels.length - 2; l >= 0; l--) {
      const L = levels[l];
      const U = levels[l + 1];
      for (let y = 0; y < L.h; y++) {
        for (let x = 0; x < L.w; x++) {
          const i = y * L.w + x;
          const a = Math.min(1, L.k[i]);
          const up = sample(U, (x + 0.5) / 2 - 0.5, (y + 0.5) / 2 - 0.5);
          for (let j = 0; j < 3; j++) {
            const own = L.k[i] > 0 ? L.c[3 * i + j] / L.k[i] : 0;
            L.c[3 * i + j] = a * own + (1 - a) * up[j];
          }
          L.k[i] = 1;
        }
      }
    }
    const f = levels[0].c;
    for (let i = 0; i < w * h; i++) {
      if (known[i]) continue;
      for (let j = 0; j < 3; j++) px[4 * i + j] = f[3 * i + j];
    }
  }

  // sample is the bilinear color of a level at (x, y), from the pixels of
  // the level that have a weight.
  function sample(U, x, y) {
    const x0 = Math.max(0, Math.min(U.w - 1, Math.floor(x)));
    const y0 = Math.max(0, Math.min(U.h - 1, Math.floor(y)));
    const x1 = Math.min(U.w - 1, x0 + 1);
    const y1 = Math.min(U.h - 1, y0 + 1);
    const fx = Math.max(0, Math.min(1, x - x0));
    const fy = Math.max(0, Math.min(1, y - y0));
    const out = [0, 0, 0];
    let wsum = 0;
    for (const [u, v, f] of [
      [x0, y0, (1 - fx) * (1 - fy)],
      [x1, y0, fx * (1 - fy)],
      [x0, y1, (1 - fx) * fy],
      [x1, y1, fx * fy],
    ]) {
      const o = v * U.w + u;
      if (U.k[o] <= 0 || f === 0) continue;
      for (let j = 0; j < 3; j++) out[j] += (f * U.c[3 * o + j]) / U.k[o];
      wsum += f;
    }
    return wsum > 0 ? out.map((c) => c / wsum) : out;
  }

  // compose draws a card and returns the canvas. card is the image URL, or
  // the path under the card folder (set/number.webp). house is the house of
  // the card (its printed ribbon), amber the printed Æmber, and icons the
  // bonus icons of the copy in the Master Vault order. gigantic marks a
  // gigantic card. scale is the canvas size over 300 x 420. redraw draws
  // our printed Æmber even where the base image has it. logo is the deck
  // house to show at the top left of a maverick card or a card with no
  // house, and was the house logo that the card image shows, or "". type is
  // the card type, which picks the corner plate under the logo.
  async function compose({
    card,
    house = "",
    amber = 0,
    icons = [],
    gigantic = false,
    scale = 2,
    redraw = false,
    logo = "",
    was = "",
    type = "",
  }) {
    const layout = await loadLayout();
    const url = /^(https?:|\/|\.)/.test(card) ? card : config.cards + card;
    const base = await loadImage(url);
    const canvas = newCanvas(layout.mv.w * scale, layout.mv.h * scale);
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    ctx.imageSmoothingQuality = "high";
    ctx.drawImage(base, 0, 0, canvas.width, canvas.height);

    // The image of a gigantic card shows its first half turned to read, in
    // the top part, as a smaller card frame. The column of that half is the
    // column of a card at config.gigantic.scale, moved by x, y (in 300 x 420 px).
    const g = config.gigantic;
    const f = gigantic
      ? { s: scale * g.scale, x: g.x * scale, y: g.y * scale }
      : { s: scale, x: 0, y: 0 };
    f.w = canvas.width;
    f.h = canvas.height;
    // A maverick card prints in the colors of the deck house.
    const maverick = Boolean(logo) && slug(logo) !== slug(was);
    const swap = maverick && layout.logo && layout.has.has("logo-" + slug(logo));
    // keepPrinted takes the printed Æmber from the image without the old logo.
    let printedBase = base;
    if (swap) {
      await coverLogo(ctx, layout, slug(was), slug(logo), type, f);
      printedBase = newCanvas(canvas.width, canvas.height);
      printedBase.getContext("2d").drawImage(canvas, 0, 0);
    }
    const col = column(amber, icons, house);
    if (amber > 0 && col[0]?.kind === "bonus") {
      await coverMoved(ctx, layout, col, Math.min(amber, PLACES), slug(house), f);
    }
    // Printed Æmber that no house icon moved is right on the base image:
    // keep it, unless redraw asks for our layers (the review page) or the
    // card is a maverick.
    const first = col.findIndex((p) => p.kind !== "printed");
    const keep = redraw || maverick ? 0 : first === -1 ? col.length : first;
    // Lower places go first, so each place covers the top of the place
    // below, as on a printed card.
    for (let k = col.length; k > keep; k--) {
      for (const part of parts(layout, col[k - 1], k)) {
        await drawPart(ctx, layout, part, k, f);
      }
    }
    if (keep > 0) await keepPrinted(ctx, layout, col, keep, printedBase, f);
    if (swap) await drawLogo(ctx, layout, slug(logo), f);
    return canvas;
  }

  // keepPrinted draws the base image again inside the printed parts of
  // places 1 to n, so the printed Æmber of the card covers the top of the
  // first bonus plate, as on a printed card.
  async function keepPrinted(ctx, layout, col, n, base, f) {
    const mask = newCanvas(f.w, f.h);
    const m = mask.getContext("2d");
    for (let k = 1; k <= n; k++) {
      for (const part of parts(layout, col[k - 1], k)) await drawPart(m, layout, part, k, f);
    }
    m.globalCompositeOperation = "source-in";
    m.drawImage(base, 0, 0, f.w, f.h);
    ctx.drawImage(mask, 0, 0);
  }

  let preloading = false;

  // preload loads every layer while the browser is idle, one at a time and
  // at low priority, so that a compose later finds them in the cache.
  function preload() {
    if (preloading) return;
    preloading = true;
    const idle = window.requestIdleCallback || ((f) => setTimeout(f, 200));
    loadLayout()
      .then((layout) => {
        const queue = layout.layers.map((n) => layerURL(layout, n));
        const next = () => {
          const url = queue.shift();
          if (!url) return;
          if (images.has(url)) return idle(next);
          const img = new Image();
          img.crossOrigin = "anonymous";
          img.fetchPriority = "low";
          const done = new Promise((resolve, reject) => {
            img.onload = () => resolve(img);
            img.onerror = () => reject(new Error("cannot load " + url));
          });
          images.set(url, done);
          img.src = url + "&canvas=1";
          done.then(
            () => idle(next),
            () => {
              images.delete(url);
              idle(next);
            },
          );
        };
        idle(next);
      })
      .catch(() => {});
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

  (inPage ? window : self).KFEnhance = {
    compose,
    column,
    configure,
    config,
    preload,
    toImage,
    loadLayout,
    loadImage,
  };
})();
