// The icon of a save state is a link to the sign-in when the session has
// ended: the change stays in this browser (mklvAutosave) and is sent after
// the sign-in. The hint shows at once (CSS, data-tip); a click, or Enter,
// goes to the sign-in, which comes back to this page.
window.ownSignIn = (el, on, label) => {
  el.removeAttribute("title");
  if (label) el.dataset.tip = label;
  else delete el.dataset.tip;
  if (on) {
    el.dataset.signin = "1";
    el.tabIndex = 0;
    el.dataset.role ??= el.getAttribute("role") || "-";
    el.setAttribute("role", "link");
  } else {
    delete el.dataset.signin;
    el.removeAttribute("tabindex");
    // The role that the icon had before (a live region) comes back.
    const role = el.dataset.role;
    if (role && role !== "-") el.setAttribute("role", role);
    else if (role) el.removeAttribute("role");
  }
  el.setAttribute("aria-label", label);
};
(() => {
  const go = () => {
    const url = mklvAutosave.signInURL();
    if (url) location.assign(url);
  };
  document.addEventListener("click", (e) => {
    if (e.target.closest?.(".own-state[data-signin]")) go();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && e.target.matches?.(".own-state[data-signin]")) go();
  });

  // A change of the tags, the details, the location, the star or the display
  // settings that the server refuses with 401 is kept and sent after the
  // sign-in, on whichever page of the site the reader loads first, then the page
  // loads again.
  const user = document.body.dataset.user;
  if (user) {
    mklvAutosave.watch({
      key: "own",
      user,
      match: (url) =>
        /^\/d\/[^/]+\/(own|field|manage|star)\b|^\/prefs\b/.test(
          new URL(url, location.href).pathname,
        ),
      // The page loads again to show the result, unless the reader is in the middle
      // of something: an open dialog or a field with text.
      onReplay: () => {
        const a = document.activeElement;
        const typing = a?.matches?.("input, textarea") && a.value;
        if (!document.querySelector("dialog[open]") && !typing) location.reload();
      },
    });
  }
})();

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
  note.innerHTML = '<span class="slow-spin" aria-hidden="true"></span>Still searching';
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
// 2 lines tall. A narrow house column stacks its rows by itself (the
// container queries of app.css). The check runs again after new results and
// a resize.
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
      const titles = [...p.querySelectorAll(".card-row .title")];
      p.classList.toggle("two-line", titles.some(wrapped));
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

// The note of a deck page saves as the reader types: 800 ms after the last
// key, and at once when the box loses the focus or the page goes away. One
// save is on its way at a time, so the server gets the saves in order. The
// answer only sets the save icon in the box: it never writes into the box, so
// a slow answer cannot undo the keys that the reader typed after the post.
(() => {
  const box = document.getElementById("own-note");
  if (!box) return;

  const url = box.dataset.noteUrl;
  const state = document.getElementById("own-note-state");
  const status = document.getElementById("own-note-status");
  const count = document.getElementById("own-note-count");
  const max = Number(box.getAttribute("maxlength")) || 5000;
  // The count shows near the limit only.
  const near = max - 500;

  // show sets the icon in the corner of the box: saving, saved or error,
  // or none. The label is the hint of the icon (shown at once on a hover),
  // and the hidden status line reads it out to a screen reader. A session
  // that ended shows the error icon as a sign-in link; the text stays in
  // this browser (mklvAutosave) and saves after the reader signs in.
  const show = (kind, label = "") => {
    state.hidden = !kind;
    state.dataset.state = kind === "signin" ? "error" : kind;
    window.ownSignIn(state, kind === "signin", label);
    status.textContent = label;
  };

  // grow makes the box as tall as its text. A browser with field-sizing
  // does it in CSS.
  const grows = CSS.supports?.("field-sizing", "content");
  const grow = () => {
    if (grows) return;
    box.style.height = "auto";
    box.style.height = box.scrollHeight + 2 + "px";
  };

  const counter = () => {
    const n = box.value.length;
    count.hidden = n < near;
    count.textContent = n.toLocaleString() + " / " + max.toLocaleString();
    count.classList.toggle("own-full", n >= max);
  };

  const auto = mklvAutosave({
    key: "note:" + location.pathname,
    url,
    user: box.dataset.user || "",
    // The text that the server rendered, not the text that the browser may have
    // filled in again on a reload.
    saved: box.defaultValue,
    read: () => box.value,
    write: (text) => {
      box.value = text;
      grow();
      counter();
    },
    onState: show,
  });
  // A box that the browser filled again is not the server's text: save it.
  if (box.value !== box.defaultValue) auto.touch();

  box.addEventListener("input", () => {
    grow();
    counter();
    if (state.dataset.state === "saved") show("");
    auto.touch();
  });
  box.addEventListener("blur", () => auto.flush());

  grow();
  counter();
})();

// The save state of the tags, the details and the location, as the note has
// it: an icon in the corner of the part that the change came from. A part
// with data-sync has the icon. Datastar sends datastar-fetch events when a
// request starts and ends; the element that started it can be replaced by
// the answer, so the part is kept from the start. The icon is the same as the
// note's: saving, saved (it goes after a moment), or an error.
(() => {
  const ICONS =
    '<svg class="own-icon own-icon-saving" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9"></circle></svg>' +
    '<svg class="own-icon own-icon-saved" viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"></path></svg>' +
    '<svg class="own-icon own-icon-error" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9"></circle><path d="M12 7v6M12 16.5v.5"></path></svg>';
  const parts = new WeakMap();
  const open = new WeakMap();
  const timers = new WeakMap();

  const icon = (part) => {
    // A dialog has the icon in its head, the tags after the last tag, a detail at
    // the end of its field, and any other part in its corner.
    const host =
      part.querySelector(":scope > .mk-dialog-head") ||
      part.querySelector(".own-sync-slot") ||
      part;
    let el = host.querySelector(":scope > .own-state");
    if (!el) {
      el = document.createElement("span");
      el.className = "own-state own-sync-state";
      el.setAttribute("role", "status");
      el.innerHTML = ICONS;
      const close = host.querySelector(":scope > button");
      if (close) close.before(el);
      else host.append(el);
    }
    return el;
  };

  const show = (part, kind, label = "", expired = false) => {
    const el = icon(part);
    clearTimeout(timers.get(part));
    el.hidden = !kind;
    el.dataset.state = kind;
    // An answer of 401 makes the icon a link to the sign-in: the change is
    // kept (mklvAutosave.watch).
    const out = kind === "error" && expired;
    window.ownSignIn(
      el,
      out,
      out ? "Your session ended. Changes are kept here. Click to sign in and save them." : label,
    );
    if (kind === "saved")
      timers.set(
        part,
        setTimeout(() => show(part, ""), 2000),
      );
  };

  document.addEventListener("datastar-fetch", (e) => {
    const { type, el } = e.detail || {};
    if (!el) return;
    if (type === "started") {
      const part = el.closest?.("[data-sync]");
      if (!part) return;
      const have = parts.get(el);
      parts.set(el, {
        part,
        n: (have?.n || 0) + 1,
        scope: el.parentElement?.closest("[id]")?.id || "",
        field: el.closest("li[data-sync]")?.querySelector("input")?.id || "",
      });
      open.set(part, (open.get(part) || 0) + 1);
      // The last error is out of date now.
      for (const p of (
        document.getElementById(have?.scope || el.parentElement?.closest("[id]")?.id || "") || part
      ).querySelectorAll(".own-status:has(.own-err)"))
        p.remove();
      show(part, "saving", "Saving…");
      return;
    }
    const have = parts.get(el);
    if (!have) return;
    const { part, scope, field } = have;
    if (type === "finished") {
      // Datastar ends a request that a newer one of the same element replaced
      // too, so each element counts its own open requests.
      if (have.n <= 1) parts.delete(el);
      else have.n--;
      const n = Math.max((open.get(part) || 1) - 1, 0);
      open.set(part, n);
      // A request that failed keeps its error icon. The server answers a change
      // that it refused with 200 and the reason in the page, so look for that.
      if (n === 0)
        setTimeout(() => {
          if (open.get(part)) return;
          // Only the part that the answer patched: another part can keep an old error.
          const bad = ((scope && document.getElementById(scope)) || part).querySelector(".own-err");
          if (bad) show(part, "error", bad.textContent.trim() || "The change did not save.");
          else if (icon(part).dataset.state !== "error") show(part, "saved", "Saved");
        }, 0);
    } else if (type === "error" || type === "retries-failed") {
      // The autosave of a detail tries again on the next change event.
      delete el.dataset.synced;
      show(
        part,
        "error",
        "The change did not save. Try again.",
        e.detail.argsRaw?.status === "401",
      );
    }
  });
})();

// A value of a card view (a house, a trait, a keyword) links to the decks
// with it. On a search page the link adds its term to the query in the
// search box, so it narrows the search. On a deck page it starts a search.
(() => {
  document.addEventListener("click", (e) => {
    const a = e.target.closest?.("a[data-term]");
    if (!a || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return;
    const q = document.getElementById("q")?.value.trim();
    if (!q || location.pathname.startsWith("/d/")) return;
    e.preventDefault();
    location.assign("/?q=" + encodeURIComponent(q + " " + a.dataset.term));
  });
})();

// A click on an example query in the Help dialog adds the example to the
// query in the search bar, and the dialog stays open. An example with "or"
// goes in parentheses, so it keeps its meaning next to other terms. A click
// with a modifier key opens the link as usual.
(() => {
  document.addEventListener("click", (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey)
      return;
    const a = e.target.closest?.('#mk-help .syntax a[href^="/?q="]');
    const q = document.getElementById("q");
    if (!a || !q) return;
    e.preventDefault();
    let add = new URL(a.href).searchParams.get("q") || "";
    if (/(^|\s)or(\s|$)/i.test(add)) add = `(${add})`;
    const next = [q.value.trim(), add].filter(Boolean).join(" ");
    if (!q.hasAttribute("data-bind:q")) {
      // A page without the live search opens the results with the dialog.
      location.href = `/?q=${encodeURIComponent(next)}&dialog=mk-help`;
      return;
    }
    q.value = next;
    q.dispatchEvent(new Event("input", { bubbles: true }));
    q.form?.requestSubmit();
  });

  // An anchor on a deck page must clear the sticky deck name, whose height
  // changes when the name wraps.
  const deckTitle = document.querySelector(".deck > .deck-title");
  if (deckTitle) {
    const root = document.documentElement;
    new ResizeObserver(() => {
      root.style.setProperty("--deck-title", `${deckTitle.offsetHeight}px`);
    }).observe(deckTitle);
  }
})();

// A person puts their tags and details in their own order. A list with
// data-reorder has an item for each data-key, each with a grip button. A drag
// of the grip, or the arrow keys on it, moves the item in the page at once;
// then the list sends a reorder event with the keys, first to last, and
// Datastar posts them (data-on:reorder). The server sends the dialog again,
// so the focus is put back on the grip that moved.
(() => {
  const items = (list) => [...list.children].filter((li) => li.dataset.key);
  const keys = (list) => items(list).map((li) => li.dataset.key);
  let focusKey = null;

  // send posts the order if it changed, and tells whether it did.
  const send = (list, before) => {
    if (keys(list).join("\n") === before.join("\n")) return false;
    list.dispatchEvent(new CustomEvent("reorder", { detail: { keys: keys(list) } }));
    return true;
  };

  // Moves with the keys wait until the keys rest, so a held key is one post.
  let wait = null;
  const flush = () => {
    if (!wait) return;
    const { list, before, key } = wait;
    clearTimeout(wait.timer);
    wait = null;
    if (send(list, before)) focusKey = key;
  };

  let drag = null;

  document.addEventListener("pointerdown", (e) => {
    const grip = e.target.closest?.(".grip");
    const list = grip?.closest("[data-reorder]");
    if (!list || e.button > 0) return;
    const li = grip.closest("[data-key]");
    drag = { list, li, before: keys(list) };
    grip.setPointerCapture(e.pointerId);
    li.classList.add("dragging");
    e.preventDefault();
  });

  document.addEventListener("pointermove", (e) => {
    if (!drag) return;
    const over = items(drag.list).find((li) => {
      if (li === drag.li) return false;
      const r = li.getBoundingClientRect();
      return (
        e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom
      );
    });
    if (!over) return;
    const all = items(drag.list);
    if (all.indexOf(over) < all.indexOf(drag.li)) over.before(drag.li);
    else over.after(drag.li);
  });

  const drop = () => {
    if (!drag) return;
    const { list, li, before } = drag;
    drag = null;
    li.classList.remove("dragging");
    flush();
    if (send(list, before)) focusKey = li.dataset.key;
  };
  document.addEventListener("pointerup", drop);
  document.addEventListener("pointercancel", drop);

  document.addEventListener("keydown", (e) => {
    const grip = e.target.closest?.(".grip");
    const list = grip?.closest("[data-reorder]");
    const step = { ArrowUp: -1, ArrowLeft: -1, ArrowDown: 1, ArrowRight: 1 }[e.key];
    if (!list || !step) return;
    e.preventDefault();
    const li = grip.closest("[data-key]");
    const all = items(list);
    const at = all.indexOf(li);
    const to = all[at + step];
    if (!to) return;
    if (wait && wait.list !== list) flush();
    const before = wait ? wait.before : keys(list);
    if (step < 0) to.before(li);
    else to.after(li);
    grip.focus();
    if (wait) clearTimeout(wait.timer);
    wait = { list, before, key: li.dataset.key, timer: setTimeout(flush, 400) };
  });

  document.addEventListener("datastar-fetch", (e) => {
    if (e.detail?.type !== "finished" || focusKey === null) return;
    const key = focusKey;
    focusKey = null;
    setTimeout(() => {
      for (const li of document.querySelectorAll("[data-reorder] > [data-key]")) {
        if (li.dataset.key === key) li.querySelector(".grip")?.focus({ preventScroll: true });
      }
    }, 0);
  });
})();

// A detail saves as the reader types, as the note does: 800 ms after the last
// key. A change event that the browser sends on blur or Enter is skipped when
// that value is already saved.
(() => {
  const field = (el) => el?.matches?.("#own-fields .field-list input") && el;
  const timers = new WeakMap();

  document.addEventListener("input", (e) => {
    const el = field(e.target);
    if (!el) return;
    clearTimeout(timers.get(el));
    timers.set(
      el,
      setTimeout(() => {
        el.dataset.synced = el.value;
        el.defaultValue = el.value;
        el.dispatchEvent(new Event("change", { bubbles: true }));
      }, 800),
    );
  });

  // In the capture phase, so it runs before the post of Datastar.
  document.addEventListener(
    "change",
    (e) => {
      const el = field(e.target);
      if (!el) return;
      clearTimeout(timers.get(el));
      if (e.isTrusted && el.dataset.synced === el.value) {
        delete el.dataset.synced;
        e.stopPropagation();
      } else {
        el.dataset.synced = el.value;
        // A patch of the box then finds the value that the reader typed.
        el.defaultValue = el.value;
      }
    },
    true,
  );
})();

// A deck preview has its own Decklist button. The results have one popover
// for all of them: the button sets the image of its deck, and the popover
// opens with the popovertarget of the button.
(() => {
  document.addEventListener(
    "click",
    (e) => {
      const b = e.target.closest?.(".decklist-toggle[data-decklist]");
      const img = document.querySelector("#decklist img");
      if (!b || !img) return;
      const name = b.dataset.deckName || "";
      img.alt = name ? `Deck list of ${name}: the cards of each house` : "";
      img.loading = "eager";
      img.src = b.dataset.decklist;
      document
        .getElementById("decklist")
        ?.setAttribute("aria-label", name ? `Deck list of ${name}` : "Deck list");
    },
    true,
  );
})();

// A tag chip of the deck page flips at once when it is clicked, so many clicks
// follow the finger. The post waits until the clicks rest (500 ms) and sends
// the last state, as a toggle event that Datastar posts (data-on:toggle). One
// post of a tag is open at a time, so the answers cannot arrive in the wrong
// order. A chip that changes meanwhile (a patch of the chips) is set again.
(() => {
  const tags = new Map();
  const chip = (name) =>
    [...document.querySelectorAll(".own-tag[data-tag]")].find((b) => b.dataset.tag === name);
  const show = (b, on) => {
    b.setAttribute("aria-pressed", String(on));
    b.title = `${on ? "Remove" : "Add"} the tag ${b.dataset.tag} ${on ? "from" : "to"} this deck`;
  };
  const flush = (name) => {
    const t = tags.get(name);
    if (!t) return;
    t.timer = 0;
    if (t.flying) return;
    const b = chip(name);
    if (!b || t.on === t.saved) {
      tags.delete(name);
      return;
    }
    t.flying = true;
    t.retrying = false;
    t.prev = t.saved;
    t.saved = t.on;
    b.dispatchEvent(new CustomEvent("toggle", { detail: { on: t.on } }));
  };

  document.addEventListener("click", (e) => {
    const b = e.target.closest?.(".own-tag[data-tag]");
    if (!b) return;
    const name = b.dataset.tag;
    const on = b.getAttribute("aria-pressed") !== "true";
    const t = tags.get(name) || { saved: !on, flying: false, timer: 0 };
    t.on = on;
    clearTimeout(t.timer);
    t.timer = setTimeout(() => flush(name), 500);
    tags.set(name, t);
    show(b, on);
  });

  document.addEventListener("datastar-fetch", (e) => {
    const { type, el } = e.detail || {};
    if (type === "retrying" && el?.dataset?.tag) {
      const t = tags.get(el.dataset.tag);
      if (t) t.retrying = true;
      return;
    }
    if ((type === "error" || type === "retries-failed") && el?.dataset?.tag) {
      // The post failed: the chip goes back to the state of the server, unless
      // a click since then asks for another one.
      const t = tags.get(el.dataset.tag);
      // An error that follows a retry is not the end: retries-failed is.
      if (t?.retrying && type === "error") return;
      // A 401 keeps the change (mklvAutosave.watch sends it after the sign-in), so
      // the chip keeps its state.
      if (e.detail.argsRaw?.status === "401") {
        if (t) t.flying = false;
        return;
      }
      if (t?.flying && t.on === t.saved) {
        t.on = t.saved = t.prev;
        const b = chip(el.dataset.tag);
        if (b) show(b, t.on);
      }
      return;
    }
    if (type !== "finished" || !el?.dataset?.tag) return;
    const t = tags.get(el.dataset.tag);
    if (t) {
      t.flying = false;
      if (!t.timer) flush(el.dataset.tag);
    }
    // The answer of a post sets the chips from the server: a tag that was
    // clicked since keeps the state of the last click.
    setTimeout(() => {
      for (const [name, s] of tags) {
        const b = chip(name);
        if (b && (s.timer || s.flying)) show(b, s.on);
      }
    }, 0);
  });
})();

// The Mine icon of a deck preview marks the deck as the reader's, or removes the
// mark. It flips at once and posts the state; a failed post flips it back.
(() => {
  const set = (b, on) => {
    b.setAttribute("aria-pressed", String(on));
    b.classList.toggle("preview-unmarked", !on);
    b.title = on
      ? "Yours: click to remove this deck from your decks"
      : "Click to mark this deck as yours";
  };

  document.addEventListener("click", async (e) => {
    const b = e.target.closest?.("button[data-mine-deck]");
    if (!b || b.dataset.busy) return;
    const on = b.getAttribute("aria-pressed") !== "true";
    set(b, on);
    b.dataset.busy = "1";
    try {
      const r = await fetch(`/d/${b.dataset.mineDeck}/star?op=${on ? "mark" : "unmark"}`, {
        method: "POST",
        credentials: "same-origin",
      });
      if (!r.ok && r.status !== 401) {
        set(b, !on);
        b.title = (await r.text()).trim() || "The mark did not save. Try again.";
      }
    } catch {
      set(b, !on);
      b.title = "The mark did not save. Check the connection.";
    } finally {
      delete b.dataset.busy;
    }
  });
})();

// A "Same as" link of a ruling jumps to the ruling it names. The sticky deck
// name and the header must not cover the ruling when the jump ends, so the
// script moves the page up by what the bars cover (the CSS scroll margin
// alone is not enough when the layout changes while the page scrolls).
(() => {
  document.addEventListener("click", (e) => {
    const a = e.target.closest?.(".deck-rulings a[href^='#']");
    if (!a) return;
    const target = document.getElementById(decodeURIComponent(a.hash.slice(1)));
    if (!target) return;
    let done = false;
    const fix = () => {
      if (done) return;
      done = true;
      const bar = document.querySelector(".deck > .deck-title");
      const header = document.getElementById("mk-header");
      const covered = Math.max(
        bar ? bar.getBoundingClientRect().bottom : 0,
        header ? header.getBoundingClientRect().bottom : 0,
      );
      const gap = target.getBoundingClientRect().top - covered - 12;
      if (gap < 0) window.scrollBy({ top: gap, behavior: "instant" });
    };
    window.addEventListener("scrollend", fix, { once: true });
    setTimeout(fix, 700);
  });
})();

// The registration time of a deck is in UTC in the page ("2019-06-15 08h UTC").
// Show the year, the month, the day and the hour with the display settings:
// "2019-06-15 10h" in the time zone of the person, "2019-06-15 10am" with
// v-clock12, and the UTC hour with " UTC" added with v-utc. A zone with a
// half-hour or 45-minute offset shows the local hour that the time falls in
// (the floor: 08:00 UTC is 13:30 in India, so 13h). A morph of the results
// puts the UTC text back, so an observer writes the stamp again, and the
// event kfview does it after a change of a setting.
(() => {
  const root = document.documentElement;
  const mk = (timeZone) =>
    new Intl.DateTimeFormat("en-CA", {
      timeZone,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      hourCycle: "h23",
    });
  const zones = { local: mk(undefined), utc: mk("UTC") };
  const show = (el) => {
    const t = new Date(el.getAttribute("datetime"));
    if (Number.isNaN(t.getTime())) return;
    const utc = root.classList.contains("v-utc");
    const p = Object.fromEntries(
      zones[utc ? "utc" : "local"].formatToParts(t).map((x) => [x.type, x.value]),
    );
    const h = Number(p.hour) % 24;
    const hour = root.classList.contains("v-clock12")
      ? `${h % 12 || 12}${h < 12 ? "am" : "pm"}`
      : `${String(h).padStart(2, "0")}h`;
    const text = `${p.year}-${p.month}-${p.day} ${hour}${utc ? " UTC" : ""}`;
    if (el.textContent !== text) el.textContent = text;
  };
  const all = (from) => {
    if (from.matches?.("time[data-local-hour]")) show(from);
    from.querySelectorAll?.("time[data-local-hour]").forEach(show);
  };
  all(document);
  document.addEventListener("kfview", () => all(document));
  new MutationObserver((ms) => {
    for (const m of ms) {
      const n = m.type === "characterData" ? m.target.parentElement : m.target;
      if (n) all(n);
    }
  }).observe(document.documentElement, { childList: true, characterData: true, subtree: true });
})();

// The next batch of decks loads when the sentinel at the end of the list is
// near the screen. The sentinel reaches --ahead up over the last decks (see
// .sentinel). --ahead is 0 until the reader scrolls, then one screen, and grows with the speed of the
// scroll: a fast reader covers more distance while a batch loads, so the
// batch must start earlier. The distance is the speed times the time a batch
// takes, with a limit of six screens.
(() => {
  const LOAD_MS = 1200;
  const MAX_SCREENS = 6;
  const root = document.documentElement;
  let lastY = window.scrollY;
  let lastT = performance.now();
  let speed = 0; // px per ms, smoothed
  let ahead = 0;
  window.addEventListener(
    "scroll",
    () => {
      const now = performance.now();
      const dt = now - lastT;
      if (dt < 16) return;
      const dy = Math.abs(window.scrollY - lastY);
      // A jump of the page itself (a new result list is shorter) is not a
      // fast reader: ignore a step of more than two screens. After a pause,
      // the old speed is stale.
      if (dy > window.innerHeight * 2) {
        lastY = window.scrollY;
        lastT = now;
        return;
      }
      const v = dy / dt;
      speed = dt > 250 ? v : speed * 0.6 + v * 0.4;
      lastY = window.scrollY;
      lastT = now;
      const vh = window.innerHeight;
      const screens = Math.min(Math.max(1, Math.ceil((speed * LOAD_MS) / vh)), MAX_SCREENS);
      const next = screens * vh;
      // Whole screens: at most six values, so few style passes.
      if (next !== ahead) {
        ahead = next;
        root.style.setProperty("--ahead", `${ahead}px`);
      }
    },
    { passive: true },
  );
})();
