// enhance-lab.js fills the lab page of the enhanced card composer: the
// generated parts zoomed in, the combinations that matter, the house
// circles of the card backs, and each scanned enhanced card, generated.
// The scan strips stay local: the user can choose them to compare.
(function () {
  "use strict";

  const E = window.KFEnhance;
  const ZOOM = 6;
  const BIG = 4;
  const HOUSES = [
    "brobnar",
    "dis",
    "ekwidon",
    "elders",
    "geistoid",
    "ironyxrebels",
    "keyraken",
    "logos",
    "mars",
    "ouboros",
    "redemption",
    "sanctum",
    "saurian",
    "shadows",
    "skyborn",
    "staralliance",
    "unfathomable",
    "untamed",
  ];
  const KINDS = ["amber", "capture", "damage", "draw", "discard", "power"];

  function el(tag, attrs, ...kids) {
    const n = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (k === "class") n.className = v;
      else n.setAttribute(k, v);
    }
    n.append(...kids);
    return n;
  }

  function section(id) {
    return document.getElementById(id);
  }

  function fail(where, err) {
    where.append(el("p", { class: "enh-error" }, String(err && err.message ? err.message : err)));
  }

  // tile shows a part drawn by draw(ctx, scale) on a box of the card, in
  // reference pixels: at card size zoomed ZOOM times with no smoothing,
  // then drawn at BIG times the card size.
  async function tile(title, box, draw) {
    const [x0, y0, x1, y1] = box;
    const out = [];
    for (const s of [1, BIG]) {
      const c = el("canvas", { width: (x1 - x0) * s, height: (y1 - y0) * s });
      const ctx = c.getContext("2d");
      ctx.translate(-x0 * s, -y0 * s);
      await draw(ctx, s);
      if (s === 1) {
        c.className = "enh-pixel";
        c.style.width = (x1 - x0) * ZOOM + "px";
      } else {
        c.style.width = ((x1 - x0) * ZOOM) / 2 + "px";
      }
      out.push(c);
    }
    return el("figure", { class: "enh-tile" }, ...out, el("figcaption", {}, title));
  }

  // place is the column of the places on a Master Vault card image.
  function place(layout) {
    return layout.place || layout.column;
  }

  function slotY(layout, k) {
    return place(layout).y0 + place(layout).step * k;
  }

  async function showParts(layout) {
    const root = section("enh-sprites");
    const p = layout.plate;
    root.append(
      el(
        "p",
        {},
        `Plate from x ${p.x0} to ${p.x1}; fill ${p.fill}, outline ${p.dark}, lightning ${p.light} ` +
          `(print-and-play cards; on the scans ${p.scan_fill}, ${p.scan_dark}, ${p.scan_light}); ` +
          `icon ${p.icon} px, house circle radius ${p.house_r} px; ` +
          `places from y ${place(layout).y0}, step ${place(layout).step} (card pixels of 300 × 420).`,
      ),
    );
    const plates = el("div", { class: "enh-grid" });
    root.append(el("h3", {}, "plates"), plates);
    for (let n = 1; n <= 5; n++) {
      const box = [0, slotY(layout, 0) - 26, 64, slotY(layout, n - 1) + 26];
      plates.append(
        await tile(`plate of ${n}`, box, (ctx, s) => E.drawPlate(ctx, layout, 0, n - 1, s)),
      );
    }
    const icons = el("div", { class: "enh-grid" });
    root.append(el("h3", {}, "bonus icons on the plate"), icons);
    for (const k of KINDS) {
      const box = [0, slotY(layout, 0) - 26, 64, slotY(layout, 0) + 26];
      icons.append(
        await tile(k, box, async (ctx, s) => {
          E.drawPlate(ctx, layout, 0, 0, s);
          await E.drawIcon(ctx, layout, { kind: "bonus", key: k }, 0, s);
        }),
      );
    }
    const houses = el("div", { class: "enh-grid" });
    root.append(el("h3", {}, "house icons on the plate"), houses);
    for (const h of HOUSES) {
      const box = [0, slotY(layout, 0) - 26, 64, slotY(layout, 0) + 26];
      try {
        houses.append(
          await tile(h, box, async (ctx, s) => {
            E.drawPlate(ctx, layout, 0, 0, s);
            await E.drawIcon(ctx, layout, { kind: "house", key: h }, 0, s);
          }),
        );
      } catch (err) {
        fail(houses, err);
      }
    }
  }

  // composed draws one case and adds it with its caption and Download link.
  async function composed(where, title, opts) {
    try {
      const canvas = await E.compose(opts);
      const { fig } = await E.toImage(canvas, title);
      fig.insertBefore(el("p", { class: "enh-title" }, title), fig.firstChild);
      where.append(fig);
      return canvas;
    } catch (err) {
      fail(where, title + ": " + err);
      return null;
    }
  }

  function cases(layout) {
    const cards = layout.cards;
    const plain = (c) =>
      c.icons.length === 0 && !c.maverick && !c.anomaly && !c.special_border && !c.gigantic;
    const clean = (a) => cards.find((c) => c.amber === a && plain(c));
    const out = [];
    for (let a = 0; a <= 4; a++) {
      const c = clean(a);
      if (!c) continue;
      out.push({
        group: "house first, printed Æmber pushed down",
        title: `${c.card}: Untamed over ${a} printed Æmber`,
        card: c,
        icons: ["Untamed"],
      });
      out.push({
        group: "house first, printed Æmber pushed down",
        title: `${c.card}: Star Alliance and draw, ${a} printed Æmber`,
        card: c,
        icons: ["Star Alliance", "draw"],
      });
      out.push({
        group: "house first, printed Æmber pushed down",
        title: `${c.card}: 2 houses and capture, ${a} printed Æmber`,
        card: c,
        icons: ["Logos", "Mars", "capture"],
      });
    }
    const zero = clean(0) || clean(1) || cards[0];
    for (let n = 1; n <= 5; n++) {
      const kinds = ["draw", "capture", "damage", "discard", "amber"].slice(0, n);
      out.push({
        group: "stacks",
        title: `${zero.card} (${zero.amber} Æ): stack of ${n}`,
        card: zero,
        icons: kinds,
      });
    }
    const one = clean(1) || cards[0];
    for (const k of KINDS) {
      out.push({ group: "each kind", title: `${one.card}: ${k}`, card: one, icons: [k] });
    }
    for (const h of HOUSES) {
      out.push({
        group: "each house",
        title: `${one.card}: house ${h}, printed Æmber pushed down`,
        card: one,
        icons: [h],
      });
    }
    const special = [
      ["maverick", (c) => c.maverick],
      ["anomaly", (c) => c.anomaly],
      ["evil twin", (c) => /Hobnobber/.test(c.card)],
      ["gigantic", (c) => c.gigantic],
      ["special border", (c) => c.special_border],
    ];
    for (const [name, pred] of special) {
      for (const c of cards.filter(pred)) {
        out.push({
          group: "frames",
          title: `${c.card} (${name}): Untamed, capture, draw`,
          card: c,
          icons: ["Untamed", "capture", "draw"],
        });
      }
    }
    return out;
  }

  async function showCases(layout) {
    const root = section("enh-cases");
    const groups = new Map();
    for (const c of cases(layout)) {
      if (!groups.has(c.group)) {
        const grid = el("div", { class: "enh-grid" });
        root.append(el("h3", {}, c.group), grid);
        groups.set(c.group, grid);
      }
      await composed(groups.get(c.group), c.title, {
        card: c.card.image,
        amber: c.card.amber,
        icons: c.icons,
      });
    }
  }

  async function showCircles(layout) {
    const root = section("enh-backs");
    const grid = el("div", { class: "enh-grid" });
    root.append(grid);
    const keys = Object.keys(layout.sprites)
      .filter((k) => k.startsWith("circle/"))
      .sort();
    for (const key of keys) {
      try {
        const s = layout.sprites[key];
        const img = await E.loadImage(E.spriteURL(layout, s.file));
        const c = el("canvas", { width: 64, height: 64, class: "enh-pixel" });
        c.style.width = 64 * 3 + "px";
        c.getContext("2d").drawImage(img, 0, 0, 64, 64);
        grid.append(
          el(
            "figure",
            { class: "enh-tile" },
            c,
            el("figcaption", {}, `${key} · ${s.samples} scan${s.samples === 1 ? "" : "s"}`),
          ),
        );
      } catch (err) {
        fail(grid, err);
      }
    }
  }

  // diffCanvas shows the difference of two images of one size, 3 times
  // brighter.
  function diffCanvas(a, b) {
    const w = a.width;
    const h = a.height;
    const out = el("canvas", { width: w, height: h, class: "enh-diff" });
    const da = a.getContext("2d").getImageData(0, 0, w, h).data;
    const db = b.getContext("2d").getImageData(0, 0, w, h).data;
    const ctx = out.getContext("2d");
    const img = ctx.createImageData(w, h);
    let sum = 0;
    for (let i = 0; i < da.length; i += 4) {
      for (let c = 0; c < 3; c++) {
        const d = Math.abs(da[i + c] - db[i + c]);
        sum += d;
        img.data[i + c] = Math.min(255, d * 3);
      }
      img.data[i + 3] = 255;
    }
    ctx.putImageData(img, 0, 0);
    out.dataset.mean = (sum / ((da.length / 4) * 3 * 255)).toFixed(3);
    return out;
  }

  // strips holds the local scan strips that the user chose, by file name.
  const strips = new Map();

  // compareRow fills the row of one scanned card: the generated column,
  // and the scan and the difference if the user chose the scan strip.
  async function compareRow(layout, c, row, full) {
    const strip = layout.strip;
    const s = strip.scale;
    const w = (strip.x1 - strip.x0) * s;
    const h = (strip.y1 - strip.y0) * s;
    // The scan crops are aligned to the Master Vault images, so the strip
    // box is the same box on the generated card.
    const mx = (x) => x;
    const my = (y) => y;
    const comp = el("canvas", { width: w, height: h });
    comp
      .getContext("2d")
      .drawImage(
        full,
        mx(strip.x0) * s,
        my(strip.y0) * s,
        (mx(strip.x1) - mx(strip.x0)) * s,
        (my(strip.y1) - my(strip.y0)) * s,
        0,
        0,
        w,
        h,
      );
    const parts = [["generated", comp]];
    const file = strips.get(c.strip.split("/").pop());
    if (file) {
      const img = await createImageBitmap(file);
      const scan = el("canvas", { width: w, height: h });
      scan.getContext("2d").drawImage(img, 0, 0, w, h);
      const diff = diffCanvas(comp, scan);
      parts.unshift(["scan (local file)", scan]);
      parts.push(["difference ×3, mean " + diff.dataset.mean, diff]);
    }
    row.replaceChildren();
    for (const [name, cv] of parts) {
      cv.classList.add("enh-pixel");
      cv.style.width = w * 1.5 + "px";
      row.append(el("figure", { class: "enh-tile" }, cv, el("figcaption", {}, name)));
    }
  }

  async function showCompare(layout) {
    const root = section("enh-compare");
    const rows = [];
    for (const c of layout.cards.filter((c) => c.strip)) {
      const title = `${c.bed}/${c.slot} ${c.card} · ${c.amber} Æ · ${c.icons.join(", ")}`;
      const row = el("div", { class: "enh-row" });
      const wrap = el("div", { class: "enh-grid" }, row);
      root.append(el("h3", {}, title), wrap);
      try {
        const full = await E.compose({
          card: c.image,
          amber: c.amber,
          icons: c.icons,
          scale: layout.strip.scale,
        });
        await compareRow(layout, c, row, full);
        const { fig } = await E.toImage(full, c.card + " enhanced");
        wrap.append(fig);
        rows.push([c, row, full]);
      } catch (err) {
        fail(row, err);
      }
    }
    section("enh-strips").addEventListener("change", async (ev) => {
      strips.clear();
      for (const f of ev.target.files) strips.set(f.name, f);
      for (const [c, row, full] of rows) {
        try {
          await compareRow(layout, c, row, full);
        } catch (err) {
          fail(row, err);
        }
      }
    });
  }

  async function main() {
    const status = section("enh-status");
    try {
      const layout = await E.loadLayout();
      status.textContent = `Layout v${layout.version}: ${layout.cards.length} scanned cards.`;
      await showParts(layout);
      await showCases(layout);
      await showCircles(layout);
      await showCompare(layout);
      status.textContent += " Done.";
      document.body.dataset.enhDone = "1";
    } catch (err) {
      fail(status, err);
      document.body.dataset.enhDone = "error";
    }
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", main);
  else main();
})();
