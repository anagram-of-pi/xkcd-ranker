(function () {
  "use strict";

  var sides = ["left", "right"];
  var elements = new Map();
  var body = document.body;
  var grid = document.getElementById("vote-grid");
  var errorPanel = document.getElementById("error-panel");
  var errorTitle = document.getElementById("error-title");
  var errorMessage = document.getElementById("error-message");
  var retryButton = document.getElementById("retry-button");
  var liveStatus = document.getElementById("live-status");
  var reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
  var state = {
    pair: null,
    busy: false
  };

  var requestTimeout = 12000;
  var imageTimeout = 15000;
  var expiredStatuses = [401, 403, 404, 409, 410];

  function init() {
    for (var i = 0; i < sides.length; i += 1) {
      var side = sides[i];
      var item = {
        image: document.getElementById("comic-" + side + "-img"),
        link: document.getElementById("comic-" + side + "-link"),
        number: document.getElementById("comic-" + side + "-num"),
        title: document.getElementById("comic-" + side + "-title"),
        alt: document.getElementById("comic-" + side + "-alt"),
        vote: document.getElementById("comic-" + side + "-vote"),
        explain: document.getElementById("comic-" + side + "-explain")
      };
      elements.set(side, item);
      item.vote.addEventListener("click", voteHandler(side));
    }

    retryButton.addEventListener("click", function () {
      loadPair();
    });

    updateButtons();
    loadPair();
  }

  function voteHandler(side) {
    return function () {
      castVote(side);
    };
  }

  async function loadPair() {
    if (state.busy) {
      return;
    }

    state.busy = true;
    updateButtons();
    hideError();
    setWaiting(true);
    setLive("Loading comics.");

    var started = now();

    try {
      var pair = await fetchPair();
      await waitAtLeast(started, minimumWait("load"));
      commitPair(pair, "Pick your favorite comic.");
    } catch (error) {
      console.error(error);
      await waitAtLeast(started, minimumWait("load"));
      setWaiting(false);
      state.pair = null;
      showError("load", error);
    } finally {
      state.busy = false;
      updateButtons();
    }
  }

  async function castVote(side) {
    if (state.busy || !state.pair) {
      return;
    }

    var comic = state.pair[side];
    if (!comic) {
      return;
    }

    state.busy = true;
    updateButtons();
    setWaiting(true);
    setLive("Saving your vote.");

    var started = now();
    var saved = false;

    try {
      await requestJSON("/api/vote", {
        method: "POST",
        headers: {
          "Content-Type": "application/json"
        },
        body: JSON.stringify({
          matchup_id: state.pair.matchup_id,
          winner_num: comic.num
        })
      });
      saved = true;

      var pair = await fetchPair();
      await waitAtLeast(started, minimumWait("vote"));
      commitPair(pair, "Vote saved. New comics loaded.");
    } catch (error) {
      console.error(error);
      var failure = error;

      if (!saved && expiredStatuses.indexOf(error.status) !== -1) {
        try {
          var replacement = await fetchPair();
          await waitAtLeast(started, minimumWait("vote"));
          commitPair(replacement, "That matchup expired. Here is a new pair.");
          return;
        } catch (replacementError) {
          console.error(replacementError);
          failure = replacementError;
        }
      }

      await waitAtLeast(started, minimumWait("vote"));
      setWaiting(false);
      state.pair = null;
      showError(saved ? "saved" : "vote", failure);
    } finally {
      state.busy = false;
      updateButtons();
    }
  }

  async function fetchPair() {
    var pair = await requestJSON("/api/pair");
    await Promise.all([
      preloadImage(pair.left.img_url),
      preloadImage(pair.right.img_url)
    ]);
    return pair;
  }

  async function requestJSON(url, options) {
    var controller = new AbortController();
    var timer = window.setTimeout(function () {
      controller.abort();
    }, requestTimeout);

    try {
      var response = await fetch(url, {
        credentials: "same-origin",
        cache: "no-store",
        signal: controller.signal,
        method: options && options.method ? options.method : "GET",
        headers: options && options.headers ? options.headers : undefined,
        body: options && options.body ? options.body : undefined
      });

      var data = null;
      try {
        data = await response.json();
      } catch (error) {
        data = null;
      }

      if (!response.ok) {
        var requestError = new Error(
          (data && data.error) || "request_failed_" + response.status
        );
        requestError.status = response.status;
        requestError.code = data && data.error;
        throw requestError;
      }

      return data;
    } finally {
      window.clearTimeout(timer);
    }
  }

  function preloadImage(url) {
    return new Promise(function (resolve, reject) {
      var image = new Image();
      var settled = false;
      var timer = window.setTimeout(function () {
        finish(new Error("image_timeout"));
      }, imageTimeout);

      function finish(error) {
        if (settled) {
          return;
        }
        settled = true;
        window.clearTimeout(timer);
        image.onload = null;
        image.onerror = null;
        if (error) {
          reject(error);
        } else {
          resolve();
        }
      }

      image.onload = function () {
        if (typeof image.decode === "function") {
          image.decode().then(function () {
            finish();
          }).catch(function () {
            finish();
          });
          return;
        }
        finish();
      };
      image.onerror = function () {
        finish(new Error("image_failed"));
      };
      image.src = url;
    });
  }

  function commitPair(pair, message) {
    state.pair = pair;
    renderPair(pair);
    body.classList.add("is-ready");
    setWaiting(false);
    setLive(message);
  }

  function renderPair(pair) {
    renderComic("left", pair.left);
    renderComic("right", pair.right);
  }

  function renderComic(side, comic) {
    var item = elements.get(side);
    var number = "#" + comic.num;

    item.number.textContent = number;
    item.title.textContent = comic.title;
    item.alt.textContent = comic.alt;
    item.image.src = comic.img_url;
    item.image.alt = number + ": " + comic.title;
    item.image.loading = "eager";
    item.link.href = comic.comic_url || "https://xkcd.com/";
    item.link.setAttribute("aria-label", "Open " + comic.title + " on xkcd");
    item.explain.href = comic.explain_url || "https://www.explainxkcd.com/";
    item.explain.setAttribute("aria-label", "explain xkcd: " + comic.title);
    item.vote.setAttribute("aria-label", "Vote for " + comic.title);
  }

  function updateButtons() {
    for (var i = 0; i < sides.length; i += 1) {
      var item = elements.get(sides[i]);
      if (item) {
        item.vote.disabled = state.busy || !state.pair;
      }
    }
  }

  function setWaiting(waiting) {
    body.classList.toggle("is-waiting", waiting);
    if (grid) {
      grid.setAttribute("aria-busy", waiting ? "true" : "false");
    }
  }

  function showError(kind, error) {
    body.classList.remove("is-ready");
    grid.hidden = true;
    errorPanel.hidden = false;
    errorTitle.textContent =
      kind === "saved" ? "Vote saved" : kind === "vote" ? "Vote not saved" : "Something went wrong";
    errorMessage.textContent = errorText(kind, error);
    setLive(errorMessage.textContent);
  }

  function hideError() {
    errorPanel.hidden = true;
    grid.hidden = false;
  }

  function errorText(kind, error) {
    if (error && error.status === 429) {
      return "Too many requests in a short time. Wait a minute and try again.";
    }
    if (error && error.status === 503 && error.code === "not_enough_comics") {
      return "There are not enough comics available to build a matchup yet.";
    }
    if (error && error.status >= 500) {
      return "The server hit a problem. Try again in a moment.";
    }
    if (error && (error.name === "AbortError" || error.message === "image_timeout")) {
      return "Loading took too long. Try again.";
    }
    if (error && error.message === "image_failed") {
      return "One of the comic images could not load. Try again.";
    }
    if (kind === "saved") {
      return "Your vote was recorded, but the next pair could not load. Try again.";
    }
    if (kind === "vote") {
      return "Your vote could not be saved. Try again.";
    }
    return "The next pair could not be loaded. Try again.";
  }

  function setLive(message) {
    if (!liveStatus) {
      return;
    }
    liveStatus.textContent = "";
    window.setTimeout(function () {
      liveStatus.textContent = message;
    }, 30);
  }

  function minimumWait(kind) {
    if (reducedMotion.matches) {
      return 0;
    }
    return kind === "vote" ? 260 : 220;
  }

  function waitAtLeast(started, minimum) {
    var remaining = minimum - (now() - started);
    if (remaining <= 0) {
      return Promise.resolve();
    }
    return new Promise(function (resolve) {
      window.setTimeout(resolve, remaining);
    });
  }

  function now() {
    return window.performance && window.performance.now
      ? window.performance.now()
      : Date.now();
  }

  init();
})();
