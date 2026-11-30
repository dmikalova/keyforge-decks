// decks.keyforge.cards: the URL of the live search, the card image peek of
// the deck list, and the feedback form. Datastar does the rest.
(() => {
  // The live search sends the new URL and title after each operation.
  globalThis.kfdecks = {
    update({ url, title, push }) {
      if (location.pathname + location.search !== url) {
        if (push) {
          history.pushState(null, "", url);
        } else {
          history.replaceState(null, "", url);
        }
      }
      document.title = title;
    },
  };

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
  addEventListener("scroll", () => {
    if (!touch.matches) hide();
  }, { passive: true });

  document.addEventListener("click", (e) => {
    if (e.target.closest?.("#feedback-open")) {
      document.getElementById("feedback-status").textContent = "";
      document.getElementById("feedback")?.showModal();
      return;
    }
    if (e.target.closest?.("[data-close]")) {
      e.target.closest("dialog")?.close();
      return;
    }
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

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") hide();
  });

  // The feedback form posts the message and the page.
  document.addEventListener("submit", async (e) => {
    if (e.target.id !== "feedback-form") return;
    e.preventDefault();
    const form = e.target;
    const text = document.getElementById("feedback-text");
    const status = document.getElementById("feedback-status");
    const send = form.querySelector("button[type=submit]");
    const message = text.value.trim();
    if (!message) return;
    send.disabled = true;
    status.textContent = "Sending…";
    try {
      const r = await fetch("/api/feedback", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ message, page: location.href }),
      });
      if (!r.ok) {
        let msg = r.statusText;
        try {
          msg = (await r.json()).error || msg;
        } catch {
          // Not JSON: keep the status text.
        }
        throw new Error(msg);
      }
      text.value = "";
      status.textContent = "Thank you! The feedback is sent.";
      setTimeout(() => form.closest("dialog")?.close(), 1500);
    } catch (err) {
      status.textContent = `Not sent: ${err.message}`;
    } finally {
      send.disabled = false;
    }
  });
})();
