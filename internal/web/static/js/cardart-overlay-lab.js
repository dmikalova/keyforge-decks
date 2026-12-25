// cardart-overlay-lab.js fills the lab page of the card art overlay composer: the
// combinations that matter, and each scanned enhanced card, generated. The
// list of the scanned cards is in the v2 layout of scan-sprites.
// The scan strips stay local: the user can choose them to compare.
(function () {
  "use strict";

  const E = window.KFCardartOverlay;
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
  const CATALOG =
    "https://storage.googleapis.com/mklv-keyforge-cards-public/images/cardart-overlay/v2/layout.json";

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
        house: c.card.house,
        amber: c.card.amber,
        icons: c.icons,
      });
    }
  }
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
          house: c.house,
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
      const r = await fetch(CATALOG, { mode: "cors" });
      if (!r.ok) throw new Error("catalog: " + r.status);
      const layout = await r.json();
      const v3 = await E.loadLayout();
      status.textContent = `Layers build ${v3.build}: ${layout.cards.length} scanned cards.`;
      await showCases(layout);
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
