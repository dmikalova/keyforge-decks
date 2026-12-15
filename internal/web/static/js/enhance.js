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

  // plateVariant is the corner plate of a card type.
  function plateVariant(type) {
    return type === "artifact" || type === "upgrade" ? type : "creature";
  }

  // coverLogo swaps the house logo of the card (was) for the logo of the
  // deck house, in this order:
  //   1. delete the old logo area: the polygon layout.cuts["logo-" + was],
  //      else the old logo grown by 2 card px;
  //   2. fill the deleted border from the border of a houseless print: every
  //      card prints the same border;
  //   3. lay the empty plate of the card house over the corner, inside the
  //      plate area of the card type (layout.cuts["plate-" + type]), if any;
  //   4. fill the deleted pixels that are still open outside the art window
  //      of the card type (layout.cuts["art-" + type]) from the plate, the
  //      banner and the printed frame around them;
  //   5. smudge the deleted art that is still open from the art to its
  //      south-east, toward the north-west.
  // compose draws the new logo last. A card with no house has no logo.
  // under draws the printed parts of place 1 that cover the plate tip, or
  // is null.
  async function coverLogo(ctx, layout, was, logo, type, f, under) {
    const variant = plateVariant(type);
    const box = logoBox(layout, f);
    const [bx, by, bw, bh] = box;
    const gone = (await boxData(box, (m) => logoArea(m, layout, was, f))).data;
    const border = await layerData(layout, "border-" + variant, box, f);
    const img = ctx.getImageData(bx, by, bw, bh);
    const px = img.data;
    const empty = await emptyPlate(layout, was, logo, type, box, f, gone, px);
    const plate = empty?.plate;
    const area = await cutMask(layout, "plate-" + type, box, f);
    if (plate && area) {
      for (let j = 0; j < area.length; j++) if (!area[j]) plate.data[4 * j + 3] = 0;
    }
    if (plate && under) {
      const u = (await boxData(box, under)).data;
      const d = plate.data;
      for (let i = 3; i < d.length; i += 4) d[i] = (d[i] * (255 - u[i])) / 255;
    }
    const cut = empty?.cut;
    const banner = empty?.banner;
    const win = await cutMask(layout, "art-" + type, box, f);
    const n = bw * bh;
    const tone = border ? borderTone(px, border, gone, n) : [0, 0, 0];
    const open = new Uint8Array(n);
    const source = new Uint8Array(n);
    const frameOpen = new Uint8Array(n);
    const frameSource = new Uint8Array(n);
    const stop = new Uint8Array(n);
    const pd = plate?.data;
    for (let i = 0; i < n; i++) {
      const del = gone[4 * i + 3] > 64 || (cut && cut[i] === 1);
      const inBorder = border && border[4 * i + 3] > 0;
      const pa = pd ? pd[4 * i + 3] : 0;
      const inArt = !win || win[i] === 1;
      if (del && inBorder) for (let k = 0; k < 3; k++) px[4 * i + k] = border[4 * i + k] + tone[k];
      // A deleted pixel under a soft plate edge still needs a fill, or the
      // old logo shows through the edge.
      const isOpen = del && !inBorder && pa < 255;
      open[i] = isOpen && inArt ? 1 : 0;
      frameOpen[i] = isOpen && !inArt ? 1 : 0;
      // The printed banner is no art: the smudge reaches past it.
      source[i] = !del && !inBorder && pa === 0 && inArt && !(banner && banner[i]) ? 1 : 0;
      // The outline along a plate cut is no frame to fill from.
      frameSource[i] = (!del && !inBorder && !inArt) || pa > 127 ? 1 : 0;
      stop[i] = (win && inArt) || (inBorder && pa === 0) ? 1 : 0;
    }
    const lit = px.slice();
    if (pd) composite(lit, pd);
    frameFill(px, frameOpen, frameSource, stop, bw, bh, 12 * f.s, open, lit);
    // The print edge next to the hole carries the old logo shadow: skip it.
    let pure = source;
    for (let k = Math.max(1, Math.round(f.s)); k > 0; k--) pure = shrink(pure, bw, bh);
    smudge(px, open, pure, bw, bh);
    if (pd) composite(px, pd);
    ctx.putImageData(img, bx, by);
  }

  // composite draws the plate pixels d over the pixels px (source-over).
  function composite(px, d) {
    for (let i = 0; i < px.length; i += 4) {
      const a = d[i + 3];
      if (a === 0) continue;
      for (let k = 0; k < 3; k++) px[i + k] = (d[i + k] * a + px[i + k] * (255 - a)) / 255;
    }
  }

  // cutMask is the polygon layout.cuts[name] (Master Vault px of the logo
  // box) in the box: 1 inside, 0 outside; or null if there is none.
  async function cutMask(layout, name, box, f) {
    const poly = layout.cuts?.[name];
    if (!poly) return null;
    const L = layout.logo;
    const d = (
      await boxData(box, (m) => {
        m.fillStyle = "#000";
        m.beginPath();
        for (const p of poly) m.lineTo(f.x + (L.x + p.X) * f.s, f.y + (L.y + p.Y) * f.s);
        m.closePath();
        m.fill();
      })
    ).data;
    const out = new Uint8Array(d.length / 4);
    for (let i = 0; i < out.length; i++) out[i] = d[4 * i + 3] > 127 ? 1 : 0;
    return out;
  }

  // frameFill fills the open pixels from the frame sources around them
  // (the plate, the banner, the printed strip), along the frame: for each
  // axis it finds the first source both ways, up to max px, and takes the
  // axis whose two ends match best (by less than frameMatch), blended by
  // distance. So a banner edge
  // runs on along the banner and a strip runs on down the strip. A ray ends
  // at a stop pixel (the art window, the border). fill holds the source
  // colors, with the plate on. With no axis that has two ends, the nearest
  // end fills the pixel; with none at all, the pixel goes to rest, for the
  // art smudge.
  function frameFill(px, open, src, stop, w, h, max, rest, fill) {
    const end = (x, y, dx, dy) => {
      for (let t = 1; t <= max; t++) {
        const u = Math.round(x + dx * t);
        const v = Math.round(y + dy * t);
        if (u < 0 || v < 0 || u >= w || v >= h) return null;
        const j = v * w + u;
        if (src[j]) return { j, d: t * Math.hypot(dx, dy) };
        if (stop[j]) return null;
      }
      return null;
    };
    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        const i = y * w + x;
        if (!open[i]) continue;
        let best = null;
        let near = null;
        for (const [dx, dy] of frameAxes) {
          const a = end(x, y, dx, dy);
          const b = end(x, y, -dx, -dy);
          for (const e of [a, b]) if (e && (!near || e.d < near.d)) near = e;
          if (!a || !b) continue;
          let diff = 0;
          for (let k = 0; k < 3; k++) diff += Math.abs(fill[4 * a.j + k] - fill[4 * b.j + k]);
          if (diff < frameMatch && (!best || diff < best.diff)) best = { a, b, diff };
        }
        if (best) {
          const { a, b } = best;
          for (let k = 0; k < 3; k++) {
            px[4 * i + k] = (fill[4 * a.j + k] * b.d + fill[4 * b.j + k] * a.d) / (a.d + b.d);
          }
        } else if (near) {
          for (let k = 0; k < 3; k++) px[4 * i + k] = fill[4 * near.j + k];
        } else {
          rest[i] = 1;
        }
      }
    }
  }

  // frameMatch is the most color difference (summed over R, G and B) of
  // the two ends of an axis that frameFill blends: ends across an edge of
  // the frame do not match.
  const frameMatch = 60;

  // frameAxes are the axes of frameFill: across, down, the diagonals, and
  // the slopes of the title banner.
  const frameAxes = [
    [1, 0],
    [0, 1],
    [1, 1],
    [1, -1],
    [1, -0.18],
    [1, -0.5],
    [1, 0.5],
  ];

  // borderTone is the mean color of the card border minus the houseless
  // border, over the border pixels that the old logo leaves clear: prints
  // differ a little in tone.
  function borderTone(px, border, gone, n) {
    const sum = [0, 0, 0];
    let m = 0;
    for (let i = 0; i < n; i++) {
      if (border[4 * i + 3] === 0 || gone[4 * i + 3] > 0) continue;
      for (let k = 0; k < 3; k++) sum[k] += px[4 * i + k] - border[4 * i + k];
      m++;
    }
    return m ? sum.map((v) => v / m) : sum;
  }

  // drawLayer draws a layer of the logo box.
  async function drawLayer(ctx, layout, name, f) {
    const L = layout.logo;
    const img = await loadImage(layerURL(layout, name));
    ctx.drawImage(img, f.x + L.x * f.s, f.y + L.y * f.s, L.w * f.s, L.h * f.s);
  }

  // layerData is the pixels of a layer in the box, or null if there is none.
  async function layerData(layout, name, box, f) {
    if (!layout.has.has(name)) return null;
    return (await boxData(box, (m) => drawLayer(m, layout, name, f))).data;
  }

  // boxData draws on a canvas of the box and returns its pixels.
  async function boxData([bx, by, bw, bh], draw) {
    const c = newCanvas(bw, bh);
    const m = c.getContext("2d", { willReadFrequently: true });
    m.translate(-bx, -by);
    await draw(m);
    return m.getImageData(0, 0, bw, bh);
  }

  // emptyPlate is the empty plate of house was in the box, or null. On an
  // artifact it is the artifact plate with its title banner, on an upgrade
  // the upgrade plate: the left strip that turns into the banner. Inside the
  // banner clip of the new logo the plain (creature) plate shows; an upgrade
  // keeps its strip there and has no plain plate.
  // banner marks the pixels of its title banner.
  // Outside the clip, right of the new logo, the printed banner shows,
  // except where the old logo was. Inside the clip, where the plain plate
  // does not reach, the printed banner goes: cut marks those pixels. The
  // banner of the plate takes the tone and the grain of the printed banner
  // (px, the card in the box).
  async function emptyPlate(layout, was, logo, type, box, f, gone, px) {
    const variant = plateVariant(type);
    const name = "plate-" + variant + "-" + was;
    if (!layout.has.has(name)) return null;
    const a = await boxData(box, (m) => drawLayer(m, layout, name, f));
    if (variant === "creature") return { plate: a, cut: null, banner: null };
    const [, , bw, bh] = box;
    const c = (await layerData(layout, "plate-creature-" + was, box, f)) ?? a.data;
    // The upgrade banner is the artifact banner: the strip is no banner.
    const ref =
      variant === "upgrade"
        ? ((await layerData(layout, "plate-artifact-" + was, box, f)) ?? a.data)
        : a.data;
    const isBanner = (i) => ref[i + 3] > 127 && c[i + 3] < 128;
    raiseBanner(a.data, isBanner, c, bw, bh, Math.round(f.s));
    const n = (await boxData(box, (m) => drawLogo(m, layout, logo, f))).data;
    const clip = await boxData(box, (m) => {
      m.fillStyle = "#000";
      m.beginPath();
      for (const p of bannerClip(layout, logo, n, box, f)) m.lineTo(p.x, p.y);
      m.closePath();
      m.fill();
    });
    const right = new Int32Array(bh).fill(-1);
    let all = -1;
    for (let y = 0; y < bh; y++) {
      for (let x = 0; x < bw; x++) if (n[4 * (y * bw + x) + 3] > 64) right[y] = x;
      all = Math.max(all, right[y]);
    }
    const d = a.data;
    const cut = new Uint8Array(bw * bh);
    const banner = new Uint8Array(bw * bh);
    const diffs = [[], [], []];
    const slack = 2 * f.s;
    for (let y = 0; y < bh; y++) {
      const r = right[y] >= 0 ? right[y] : all;
      for (let x = 0; x < bw; x++) {
        const j = y * bw + x;
        const i = 4 * j;
        const inBanner = d[i + 3] > 127 && isBanner(i);
        if (clip.data[i + 3] > 127) {
          if (inBanner) cut[j] = banner[j] = 1;
          // An upgrade has no corner plate: its strip turns into the banner.
          if (variant === "upgrade") {
            if (inBanner) d[i + 3] = 0;
          } else {
            for (let k = 0; k < 4; k++) d[i + k] = c[i + k];
          }
          continue;
        }
        if (!inBanner) {
          // A tall logo (the Unfathomable tentacle) passes the plate top: keep
          // the plate edge until the logo ends.
          if (x > all && gone[i + 3] <= 64) d[i + 3] = 0;
          continue;
        }
        banner[j] = 1;
        if (x > r + slack && gone[i + 3] <= 64) {
          for (let k = 0; k < 3; k++) diffs[k].push(px[i + k] - d[i + k]);
          d[i + 3] = 0;
        } else if (x > r && gone[i + 3] <= 64) {
          d[i + 3] = 0;
        }
      }
    }
    if (diffs[0].length >= 20 * f.s * f.s) {
      const tone = diffs.map(median);
      // Full grain reads as fuzz next to the soft print: keep a hint of it.
      const amp = Math.min(6, 0.4 * bannerGrain(px, banner, d, bw, bh, f.s));
      for (let j = 0; j < bw * bh; j++) {
        if (!banner[j] || d[4 * j + 3] === 0) continue;
        const g = amp * smoothGrain((j % bw) / f.s, Math.floor(j / bw) / f.s);
        for (let k = 0; k < 3; k++) d[4 * j + k] += tone[k] + g;
      }
      blurShown(d, banner, bw, bh, Math.max(1, Math.round(f.s)));
    }
    return { plate: a, cut, banner };
  }

  // raiseBanner moves the title banner of the plate d (the pixels that
  // banner(i) marks) up by s px, outside the plain plate c: the plate draws
  // it a card px lower than the print.
  function raiseBanner(d, banner, c, w, h, s) {
    const src = d.slice();
    const at = (x, y) => {
      const i = 4 * (y * w + x);
      return src[i + 3] > 127 && banner(i);
    };
    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        const i = 4 * (y * w + x);
        if (c[i + 3] >= 128) continue;
        if (y + s < h && at(x, y + s)) {
          const j = 4 * ((y + s) * w + x);
          for (let k = 0; k < 4; k++) d[i + k] = src[j + k];
        } else if (at(x, y)) {
          d[i + 3] = 0;
        }
      }
    }
  }

  // blurShown blurs the banner pixels that the plate shows (alpha over 0 in
  // d) by the mean of the shown banner pixels within r px (a card px): the
  // plate is sharper and grainier than the print.
  function blurShown(d, banner, w, h, r) {
    const src = d.slice();
    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        const j = y * w + x;
        if (!banner[j] || src[4 * j + 3] === 0) continue;
        const sum = [0, 0, 0];
        let n = 0;
        for (let v = Math.max(0, y - r); v <= Math.min(h - 1, y + r); v++) {
          for (let u = Math.max(0, x - r); u <= Math.min(w - 1, x + r); u++) {
            const q = v * w + u;
            if (!banner[q] || src[4 * q + 3] === 0) continue;
            for (let k = 0; k < 3; k++) sum[k] += src[4 * q + k];
            n++;
          }
        }
        for (let k = 0; k < 3; k++) d[4 * j + k] = sum[k] / n;
      }
    }
  }

  // bannerGrain is the spread of the printed banner around its local mean,
  // in steps of one card px (s canvas px), over the banner pixels that the
  // plate leaves clear (alpha 0 in d). The median spread keeps the title
  // letters out.
  function bannerGrain(px, banner, d, w, h, s) {
    const at = (x, y) => {
      const i = 4 * (Math.min(h - 1, Math.round(y)) * w + Math.min(w - 1, Math.round(x)));
      return (px[i] + px[i + 1] + px[i + 2]) / 3;
    };
    const vs = [];
    for (let y = s; y < h - s; y += s) {
      for (let x = s; x < w - s; x += s) {
        const j = Math.round(y) * w + Math.round(x);
        if (!banner[j] || d[4 * j + 3] !== 0) continue;
        const ring = (at(x - s, y) + at(x + s, y) + at(x, y - s) + at(x, y + s)) / 4;
        vs.push(Math.abs(at(x, y) - ring));
      }
    }
    return vs.length ? 1.4826 * median(vs) : 0;
  }

  // median is the middle value of v; it sorts v.
  function median(v) {
    v.sort((a, b) => a - b);
    return v[v.length >> 1];
  }

  // smoothGrain is grain between the card px, as a scaled card image
  // blends its px. The blend lowers the spread to about 2/3: 1.5 makes up
  // for it.
  function smoothGrain(x, y) {
    const x0 = Math.floor(x);
    const y0 = Math.floor(y);
    const u = x - x0;
    const v = y - y0;
    const top = grain(x0, y0) * (1 - u) + grain(x0 + 1, y0) * u;
    const low = grain(x0, y0 + 1) * (1 - u) + grain(x0 + 1, y0 + 1) * u;
    return 1.5 * (top * (1 - v) + low * v);
  }

  // grain is a fixed noise of mean 0 and spread 1 for a card px.
  function grain(x, y) {
    let h = (Math.imul(x, 374761393) + Math.imul(y, 668265263)) | 0;
    h = Math.imul(h ^ (h >>> 13), 1274126177);
    h ^= h >>> 16;
    return ((h >>> 0) / 4294967296 - 0.5) * Math.sqrt(12);
  }

  // bannerClip is the banner clip of the logo of house h, as canvas points:
  // layout.banners[h] in Master Vault px of the logo box, else the area left
  // of the logo (n, its pixels in the box) and under it, down and right
  // like the lower edge of the banner tip.
  function bannerClip(layout, h, n, [bx, by, bw, bh], f) {
    const L = layout.logo;
    const poly =
      layout.banners?.[h] ??
      defaultBanner(n, bw, bh, f.s).map(([x, y]) => ({
        X: (x + bx - f.x) / f.s - L.x,
        Y: (y + by - f.y) / f.s - L.y,
      }));
    banners.set(
      h,
      poly.map((p) => [Math.round(p.X * 4) / 4, Math.round(p.Y * 4) / 4]),
    );
    return poly.map((p) => ({ x: f.x + (L.x + p.X) * f.s, y: f.y + (L.y + p.Y) * f.s }));
  }

  // banners are the banner clips that compose last used, for the editor.
  const banners = new Map();

  // defaultBanner is the default banner clip in box px: left of the logo
  // with 1 card px (s) of slack, and under it a line 2 px right for each px
  // down.
  function defaultBanner(n, w, h, s) {
    const left = [];
    for (let y = 0; y < h; y += Math.max(1, Math.round(2 * s))) {
      for (let x = 0; x < w; x++) {
        if (n[4 * (y * w + x) + 3] > 64) {
          left.push([x - s, y]);
          break;
        }
      }
    }
    if (left.length === 0) return [];
    const [lx, ly] = left[left.length - 1];
    const out = [[-s, -s], [left[0][0], -s], ...left];
    out.push([lx + 2 * (h + s - ly), h + s], [-s, h + s]);
    return out;
  }

  // grownLogo draws the logo of house h grown by 2 card px: its print can
  // sit 1 px off, and it has a soft shadow.
  // logoArea draws the area of the old logo of house h to delete: the
  // polygon layout.cuts["logo-" + h] if there is one, else the logo grown by
  // 2 card px.
  async function logoArea(m, layout, h, f) {
    const poly = layout.cuts?.["logo-" + h];
    if (!poly) return grownLogo(m, layout, h, f);
    const L = layout.logo;
    m.fillStyle = "#000";
    m.beginPath();
    for (const p of poly) m.lineTo(f.x + (L.x + p.X) * f.s, f.y + (L.y + p.Y) * f.s);
    m.closePath();
    m.fill();
  }

  async function grownLogo(m, layout, h, f) {
    const g = f.s;
    const steps = [-2 * g, -g, 0, g, 2 * g];
    for (const dy of steps) {
      for (const dx of steps) {
        m.save();
        m.translate(dx, dy);
        await drawLogo(m, layout, h, f);
        m.restore();
      }
    }
  }

  // shrink drops the sources next to a non-source: the printed edge of a
  // plate or a logo can sit there.
  function shrink(src, w, h) {
    const out = src.slice();
    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        if (src[y * w + x]) continue;
        for (let dy = -1; dy <= 1; dy++) {
          for (let dx = -1; dx <= 1; dx++) {
            const u = x + dx;
            const v = y + dy;
            if (u >= 0 && v >= 0 && u < w && v < h) out[v * w + u] = 0;
          }
        }
      }
    }
    return out;
  }

  // smudgeRays are the directions to the art that an open pixel takes its
  // color from: south-east, so the art smudges north-west into the hole.
  const smudgeRays = [
    [1, 1],
    [1, 0.5],
    [0.5, 1],
  ];

  // smudge fills each open pixel from the first source pixel along each
  // ray, weighted by the inverse distance. A pixel no ray reaches takes the
  // push-pull fill of the sources.
  function smudge(px, open, src, w, h) {
    let any = false;
    for (let i = 0; i < w * h; i++) any ||= open[i] === 1;
    if (!any) return;
    const fill = px.slice();
    bleed(fill, src, w, h);
    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        const i = y * w + x;
        if (!open[i]) continue;
        const acc = [0, 0, 0];
        let sum = 0;
        for (const [dx, dy] of smudgeRays) {
          for (let t = 1; ; t++) {
            const u = Math.round(x + dx * t);
            const v = Math.round(y + dy * t);
            if (u >= w || v >= h) break;
            const j = v * w + u;
            if (!src[j]) continue;
            const wt = 1 / Math.hypot(dx * t, dy * t);
            for (let k = 0; k < 3; k++) acc[k] += px[4 * j + k] * wt;
            sum += wt;
            break;
          }
        }
        for (let k = 0; k < 3; k++) px[4 * i + k] = sum > 0 ? acc[k] / sum : fill[4 * i + k];
      }
    }
  }

  // refill fills the old mask (drawOld) in the box from the art around it,
  // where the new parts (drawNew) do not cover it.
  async function refill(ctx, [bx, by, bw, bh], f, drawOld, drawNew) {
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
    // A maverick card shows the logo of the deck house on the plate of its own.
    const maverick = Boolean(logo) && slug(logo) !== slug(was);
    // A printed logo with no fitted layer cannot be deleted: keep it.
    const swap =
      maverick &&
      layout.logo &&
      layout.has.has("logo-" + slug(logo)) &&
      layout.has.has("logo-" + slug(was));
    // keepPrinted takes the printed Æmber from the image without the old logo.
    let printedBase = base;
    const col = column(amber, icons, house);
    if (swap) {
      // Printed Æmber at place 1 covers the plate tip, as on a print.
      const under =
        col[0]?.kind === "printed"
          ? async (m) => {
              for (const part of parts(layout, col[0], 1)) await drawPart(m, layout, part, 1, f);
            }
          : null;
      await coverLogo(ctx, layout, slug(was), slug(logo), type, f, under);
      printedBase = newCanvas(canvas.width, canvas.height);
      printedBase.getContext("2d").drawImage(canvas, 0, 0);
    }
    if (amber > 0 && col[0]?.kind === "bonus") {
      await coverMoved(ctx, layout, col, Math.min(amber, PLACES), slug(house), f);
    }
    // Printed Æmber that no house icon moved is right on the base image:
    // keep it, unless redraw asks for our layers (the review page).
    const first = col.findIndex((p) => p.kind !== "printed");
    const keep = redraw ? 0 : first === -1 ? col.length : first;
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
    banners,
    config,
    preload,
    toImage,
    loadLayout,
    loadImage,
  };
})();
