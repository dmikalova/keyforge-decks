// decks.keyforge.cards: the URL of the live search, the sidebar controls,
// and the card image peek of the deck list. Datastar does the rest. The
// mklv-ui frame (ui.js) has the menu, the dialogs and the keys / ? t Esc.
(() => {
  // A page without the site markup, such as the 404 page, needs nothing.
  if (!document.getElementById("peek")) return;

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
    // facetURL returns the live search URL of a sidebar value: its term,
    // negated for an Alt-click or a long press, as in the card gallery.
    facetURL(el, evt) {
      const exclude = evt.altKey || pressed === el;
      pressed = null;
      const term = (exclude ? "-" : "") + el.dataset.term;
      return "/results?" + new URLSearchParams({ op: "toggle", term });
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

  // A long press on a sidebar value excludes it: its click then sends the
  // negated term. A long press opens no context menu there.
  let pressed = null;
  let pressTimer = 0;
  const pressable = ".facet a[data-term]";
  document.addEventListener("pointerdown", (e) => {
    const b = e.target.closest?.(pressable);
    clearTimeout(pressTimer);
    pressed = null;
    if (!b || e.pointerType === "mouse") return;
    pressTimer = setTimeout(() => {
      pressed = b;
    }, 500);
  });
  for (const t of ["pointerup", "pointercancel"]) {
    document.addEventListener(t, () => clearTimeout(pressTimer));
  }
  document.addEventListener("contextmenu", (e) => {
    if (e.target.closest?.(pressable)) e.preventDefault();
  });

  // A sidebar value is a link with the button role, so it works without
  // JavaScript. Space presses it, as it presses a button. Enter follows it,
  // as it follows a link and presses a button.
  document.addEventListener("keydown", (e) => {
    if (e.key !== " " || e.metaKey || e.ctrlKey || e.altKey) return;
    const b = e.target.closest?.('a[role="button"]');
    if (!b) return;
    e.preventDefault();
    b.click();
  });

  // The search bar shows the long hint when it has room for it, and the
  // short one of the page on a phone.
  const bar = document.getElementById("q");
  const short = bar?.placeholder;
  const fitHint = () => {
    const long = bar?.dataset.placeholderLong;
    if (!bar || !long) return;
    const s = getComputedStyle(bar);
    const ctx = document.createElement("canvas").getContext("2d");
    if (!ctx) return;
    ctx.font = s.font;
    const room = bar.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight);
    bar.placeholder = ctx.measureText(long).width <= room ? long : short;
  };
  fitHint();
  addEventListener("resize", fitHint);

  // Enter in the card name box adds the card.
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Enter") return;
    const box = e.target.closest?.(".card-picker");
    if (!box) return;
    e.preventDefault();
    box.querySelector("button")?.click();
  });

  // The filters button shows the sidebar on a phone. The class is on the
  // body, so a new result keeps it.
  document.addEventListener("click", (e) => {
    const b = e.target.closest?.("#filters-toggle");
    if (!b) return;
    const open = document.body.classList.toggle("filters-open");
    b.setAttribute("aria-expanded", String(open));
  });

  // A back or forward step loads the page of that query.
  addEventListener("popstate", () => location.reload());

  // The peek shows the image of a card row: on a hover with a mouse, and on
  // a tap of the title on a touch screen. A tap on the peek's link opens
  // the card in the gallery.
  const peek = document.getElementById("peek");
  const touch = matchMedia("(hover: none)");
  let current = null;

  const hide = () => {
    if (!peek) return;
    peek.hidden = true;
    peek.replaceChildren();
    current = null;
  };

  const show = (row, tapped) => {
    const src = row.dataset.img;
    if (!peek || !src) return;
    current = row;
    const img = new Image();
    img.src = src;
    img.alt = row.dataset.title || "";
    img.width = 300;
    img.height = 420;
    peek.replaceChildren(img);
    peek.classList.toggle("tapped", tapped);
    if (tapped) {
      const link = row.querySelector("a.title");
      if (link) {
        const open = document.createElement("a");
        open.href = link.href;
        open.className = "button primary";
        open.textContent = "Open in the card gallery";
        peek.append(open);
      }
    }
    peek.hidden = false;
    if (tapped) {
      peek.style.left = "";
      peek.style.top = "";
      return;
    }
    const r = row.getBoundingClientRect();
    const w = peek.offsetWidth;
    const h = peek.offsetHeight;
    const left = r.right + 12 + w < innerWidth ? r.right + 12 : Math.max(8, r.left - 12 - w);
    const top = Math.min(Math.max(8, r.top - h / 3), Math.max(8, innerHeight - h - 8));
    peek.style.left = left + "px";
    peek.style.top = top + "px";
  };

  document.addEventListener("mouseover", (e) => {
    if (touch.matches) return;
    const row = e.target.closest?.(".card-row");
    if (row && row !== current) show(row, false);
    if (!row && current) hide();
  });
  addEventListener(
    "scroll",
    () => {
      if (!touch.matches) hide();
    },
    { passive: true },
  );

  document.addEventListener("click", (e) => {
    if (!touch.matches) return;
    if (e.target.closest?.("#peek a")) return;
    const row = e.target.closest?.(".card-row");
    if (row && row.dataset.img) {
      e.preventDefault();
      if (row === current) hide();
      else show(row, true);
      return;
    }
    if (current) hide();
  });

  // Esc hides the peek. ui.js of mklv-ui handles the other keys. A dialog
  // of the frame hides the peek before it opens.
  document.addEventListener("keydown", (e) => {
    if (e.defaultPrevented) return;
    if (e.key === "Escape" && current) hide();
  });
  document.addEventListener("mklv:open", hide);
})();

// The deck list popover of a deck page opens on a hover with a mouse, after
// a short pause, and closes when the pointer leaves the button and the
// popover. A click pins a popover that a hover opened. A click, a tap or
// the keyboard opens it with the popovertarget of the button.
(() => {
  const toggle = document.querySelector(".decklist-toggle");
  const pop = document.getElementById("decklist");
  if (!toggle || !pop?.showPopover) return;

  const openDelay = 300;
  const closeDelay = 250;
  let timer = 0;
  let byHover = false;

  const later = (fn, ms) => {
    clearTimeout(timer);
    timer = setTimeout(fn, ms);
  };
  const isOpen = () => pop.matches(":popover-open");

  toggle.addEventListener("pointerenter", (e) => {
    if (e.pointerType !== "mouse") return;
    if (isOpen()) {
      clearTimeout(timer);
      return;
    }
    later(() => {
      byHover = true;
      pop.showPopover();
    }, openDelay);
  });

  for (const el of [toggle, pop]) {
    el.addEventListener("pointerleave", (e) => {
      if (e.pointerType !== "mouse") return;
      if (!isOpen()) {
        clearTimeout(timer);
        return;
      }
      if (byHover) later(() => pop.hidePopover(), closeDelay);
    });
  }

  pop.addEventListener("pointerenter", () => clearTimeout(timer));

  // A click on the button of a popover that a hover opened keeps it open.
  toggle.addEventListener("click", (e) => {
    clearTimeout(timer);
    if (isOpen() && byHover) {
      e.preventDefault();
      byHover = false;
    }
  });

  pop.addEventListener("toggle", (e) => {
    if (e.newState === "closed") byHover = false;
  });
})();
