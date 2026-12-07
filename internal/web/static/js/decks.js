// decks.keyforge.cards: the URL of the live search and the sidebar controls.
// Datastar does the rest. The card peek is peek.js of mklv-ui, and the
// mklv-ui frame (ui.js) has the menu, the dialogs and the keys / ? t Esc.
(() => {
  // A page without the site markup, such as the 404 page, needs nothing.
  if (!document.getElementById("decks-js")) return;

  // The live search sends the new URL and title after each operation.
  globalThis.kfdecks = {
    update({ url, title, push }) {
      if (location.pathname + location.search !== url) {
        // The h1 of a browse page names its query. A new query makes it
        // the hidden h1 of the search page, with the new title.
        const head = document.getElementById("browse-head");
        if (head) {
          head.querySelector(".intro")?.remove();
          const h1 = head.querySelector("h1");
          h1.className = "mk-sr";
          h1.textContent = title;
          head.removeAttribute("id");
          head.removeAttribute("class");
        }
        if (push) {
          history.pushState(null, "", url);
        } else {
          history.replaceState(null, "", url);
        }
      }
      document.title = title;
    },
    // rangeURL returns the live search URL of a number range row.
    rangeURL(el) {
      const row = el.closest(".range");
      return (
        "/results?" +
        new URLSearchParams({
          op: "range",
          field: row.dataset.field,
          key: row.dataset.key || "",
          min: row.querySelector("[data-min]").value,
          max: row.querySelector("[data-max]").value,
        })
      );
    },
    // cardURL returns the live search URL that adds a card subquery.
    // It empties the boxes for the next card.
    cardURL(el) {
      const box = el.closest(".card-picker");
      const name = box.querySelector("[data-card-name]");
      const copies = box.querySelector("[data-card-copies]");
      const url =
        "/results?" +
        new URLSearchParams({
          op: "card",
          name: name.value,
          copies: copies.value,
        });
      name.value = "";
      copies.value = "1";
      return url;
    },
  };

  // Enter in the card name box adds the card.
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Enter") return;
    const box = e.target.closest?.(".card-picker");
    if (!box) return;
    e.preventDefault();
    box.querySelector("button")?.click();
  });

  // A back or forward step loads the page of that query.
  addEventListener("popstate", () => location.reload());
})();

// The Decklist button of a deck page opens the deck list popover with its
// popovertarget. Esc or a click on the backdrop closes it, and so does a
// click or a tap on the image. The image is lazy: a hover, a focus or a
// touch on the button starts its download, so it is often there when the
// popover opens.
(() => {
  const pop = document.getElementById("decklist");
  if (!pop?.hidePopover) return;
  pop.addEventListener("click", () => pop.hidePopover());
  const img = pop.querySelector("img");
  const toggle = document.querySelector(".decklist-toggle");
  if (!img || !toggle) return;
  const load = () => {
    img.loading = "eager";
  };
  for (const ev of ["pointerenter", "focus", "touchstart"]) {
    toggle.addEventListener(ev, load, { once: true, passive: true });
  }
})();

// A search that takes more than slowAfter shows a notice with a spinner, so
// the reader knows that the site still works on the query. Datastar sends
// a datastar-fetch event when a request starts and when it ends. Only the
// requests of the search bar and of the sidebar count.
(() => {
  if (!document.getElementById("results")) return;
  const slowAfter = 1500;
  const note = document.createElement("p");
  note.className = "slow-note";
  note.setAttribute("role", "status");
  note.hidden = true;
  note.innerHTML =
    '<span class="slow-spin" aria-hidden="true"></span>Still searching. This query takes longer than usual.';
  document.body.append(note);
  let open = 0;
  let timer = 0;
  const fromSearch = (el) => el?.closest?.("#bar, #controls, #results");
  document.addEventListener("datastar-fetch", (e) => {
    const { type, el } = e.detail || {};
    if (!fromSearch(el)) return;
    if (type === "started") {
      open++;
      clearTimeout(timer);
      timer = setTimeout(() => {
        note.hidden = open === 0;
      }, slowAfter);
    } else if (type === "finished") {
      open = Math.max(open - 1, 0);
      if (open === 0) {
        clearTimeout(timer);
        note.hidden = true;
      }
    }
  });
})();

// On a phone a card name of a deck preview can wrap to a second line. A
// preview with a wrapped name gets the two-line class, so all its rows are
// 2 lines tall. The check runs again after new results and a resize.
(() => {
  const phone = matchMedia("(width <= 720px)");
  const wrapped = (t) => {
    const lh = Number.parseFloat(getComputedStyle(t).lineHeight) || 16;
    return t.scrollHeight > lh * 1.5;
  };
  const mark = () => {
    for (const p of document.querySelectorAll(".preview")) {
      p.classList.remove("two-line");
      if (!phone.matches) continue;
      const two = [...p.querySelectorAll(".card-row .title")].some(wrapped);
      p.classList.toggle("two-line", two);
    }
  };
  let queued = false;
  const queue = () => {
    if (queued) return;
    queued = true;
    requestAnimationFrame(() => {
      queued = false;
      mark();
    });
  };
  const start = () => {
    mark();
    const list = document.getElementById("results");
    if (list) new MutationObserver(queue).observe(list, { childList: true, subtree: true });
    phone.addEventListener("change", queue);
    addEventListener("resize", queue, { passive: true });
  };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
})();

// The deck name box searches as the reader types. A patch of the sidebar
// skips an element that has data-ignore-morph in the page and in the
// patch. The server always sends it, and the box keeps it only while it
// has the focus: a slow answer does not undo the newest keys, and a box
// without the focus takes the text of each patch.
(() => {
  const id = "c-name";
  const attr = "data-ignore-morph";
  const sync = () => {
    const box = document.getElementById(id);
    if (box && document.activeElement !== box) box.removeAttribute(attr);
  };

  document.addEventListener("focusin", (e) => {
    if (e.target.id === id) e.target.setAttribute(attr, "");
  });
  document.addEventListener("focusout", (e) => {
    if (e.target.id === id) e.target.removeAttribute(attr);
  });
  document.addEventListener("datastar-fetch", (e) => {
    if (e.detail?.type === "finished") sync();
  });

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", sync);
  } else {
    sync();
  }
})();
