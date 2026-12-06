(() => {
  const sides = [1, 2];
  const elements = new Map();
  const state = {
    pair: null,
    busy: false,
  };

  document.addEventListener("DOMContentLoaded", () => {
    for (const side of sides) {
      elements.set(side, {
        figure: document.getElementById(`comic${side}`),
        image: document.getElementById(`comic${side}-img`),
        link: document.getElementById(`comic${side}-link`),
        title: document.getElementById(`comic${side}-title`),
        alt: document.getElementById(`comic${side}-alt`),
        vote: document.getElementById(`comic${side}-vote`),
        explain: document.getElementById(`comic${side}-explain`),
      });
      elements.get(side).vote.addEventListener("click", () => vote(side));
    }
    loadPair();
  });

  async function loadPair() {
    if (state.busy) {
      return;
    }
    state.busy = true;
    setButtonsDisabled(true);
    setStatus("Loading...");

    try {
      const response = await fetch("/api/pair", {
        credentials: "same-origin",
        cache: "no-store",
      });
      if (!response.ok) {
        throw new Error("pair request failed");
      }
      const pair = await response.json();
      state.pair = pair;
      renderComic(1, pair.left);
      renderComic(2, pair.right);
      setStatus("");
    } catch (error) {
      console.error(error);
      state.pair = null;
      setStatus("Could not load comics. Refresh to try again.");
    } finally {
      state.busy = false;
      setButtonsDisabled(false);
    }
  }

  async function vote(side) {
    if (state.busy || !state.pair) {
      return;
    }
    const comic = side === 1 ? state.pair.left : state.pair.right;
    if (!comic) {
      return;
    }

    state.busy = true;
    setButtonsDisabled(true);
    setStatus("Saving...");

    try {
      const response = await fetch("/api/vote", {
        method: "POST",
        credentials: "same-origin",
        headers: {
          "Content-Type": "application/json",
        },
        body: JSON.stringify({
          matchup_id: state.pair.matchup_id,
          winner_num: comic.num,
        }),
      });

      if ([401, 403, 404, 409, 410].includes(response.status)) {
        state.busy = false;
        await loadPair();
        return;
      }
      if (!response.ok) {
        throw new Error("vote request failed");
      }

      state.busy = false;
      await loadPair();
    } catch (error) {
      console.error(error);
      setStatus("Could not save your vote. Try again.");
      state.busy = false;
      setButtonsDisabled(false);
    }
  }

  function renderComic(side, comic) {
    const el = elements.get(side);
    el.figure.dataset.comicId = String(comic.num);
    el.image.src = comic.img_url;
    el.image.alt = comic.title;
    el.image.decoding = "async";
    el.link.href = comic.comic_url;
    el.title.textContent = comic.title;
    el.alt.textContent = comic.alt;
    el.explain.href = comic.explain_url;
  }

  function setButtonsDisabled(disabled) {
    for (const side of sides) {
      elements.get(side).vote.disabled = disabled;
    }
  }

  function setStatus(message) {
    document.getElementById("status").textContent = message;
  }
})();
