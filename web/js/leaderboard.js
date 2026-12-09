(function () {
  "use strict";

  var content = document.getElementById("leaderboard-content");
  var summary = document.getElementById("leaderboard-summary");
  var liveStatus = document.getElementById("leaderboard-live");
  var limit = 100;
  var requestTimeout = 12000;
  var busy = false;

  function init() {
    load();
  }

  async function load() {
    if (busy) {
      return;
    }

    busy = true;
    content.setAttribute("aria-busy", "true");
    summary.textContent = "Loading rankings…";
    showStatus("Loading rankings…");

    try {
      var data = await requestJSON(
        "/api/leaderboard?method=elo&limit=" + limit + "&min_games=1"
      );
      render(Array.isArray(data.rows) ? data.rows : []);
    } catch (error) {
      console.error(error);
      showError(error);
    } finally {
      busy = false;
      content.setAttribute("aria-busy", "false");
    }
  }

  function requestJSON(url) {
    var controller = new AbortController();
    var timer = window.setTimeout(function () {
      controller.abort();
    }, requestTimeout);

    return fetch(url, {
      credentials: "same-origin",
      cache: "no-store",
      signal: controller.signal
    })
      .then(function (response) {
        return response.json().catch(function () {
          return null;
        }).then(function (data) {
          if (!response.ok) {
            var error = new Error(
              (data && data.error) || "request_failed_" + response.status
            );
            error.status = response.status;
            throw error;
          }
          return data;
        });
      })
      .finally(function () {
        window.clearTimeout(timer);
      });
  }

  function render(rows) {
    var list = document.createElement("ol");
    var count = Array.isArray(rows) ? rows.length : 0;

    list.className = "leaderboard-list";

    for (var i = 0; i < count; i += 1) {
      list.appendChild(renderRow(rows[i]));
    }

    if (count === 0) {
      showEmpty();
      return;
    }

    content.replaceChildren(list);
    summary.textContent =
      (count >= limit ? "Top " + limit : count) +
      (count === 1 ? " comic" : " comics") +
      " ranked by Elo from community votes.";
    setLive("Leaderboard loaded with " + count + (count === 1 ? " comic." : " comics."));
  }

  function renderRow(row) {
    var item = document.createElement("li");
    item.className = "rank-row";

    if (row.rank <= 3) {
      item.classList.add("rank-row--top");
    }

    var rank = create("span", "rank-number", String(row.rank));
    rank.setAttribute("aria-hidden", "true");

    var thumbLink = create("a", "rank-thumb");
    thumbLink.href = row.comic_url || "https://xkcd.com/" + row.num + "/";
    thumbLink.target = "_blank";
    thumbLink.rel = "noopener";
    thumbLink.setAttribute("aria-label", "Open " + row.title + " on xkcd");

    var image = document.createElement("img");
    image.src = row.img_url;
    image.alt = "";
    image.width = 96;
    image.height = 72;
    image.loading = row.rank <= 6 ? "eager" : "lazy";
    image.decoding = "async";
    image.addEventListener("error", function () {
      image.hidden = true;
    }, { once: true });
    thumbLink.appendChild(image);

    var main = create("div", "rank-main");
    var title = create("a", "rank-title", row.title);
    title.href = thumbLink.href;
    title.target = "_blank";
    title.rel = "noopener";

    var games = row.games === 1 ? "1 game" : row.games + " games";
    var winRate = Math.round(row.win_rate * 100);
    var meta = create(
      "p",
      "rank-meta",
      "#" + row.num + " · " + games + " · " + winRate + "% win rate"
    );

    main.appendChild(title);
    main.appendChild(meta);

    var score = create("div", "rank-score");
    var value = create("span", "rank-value", String(Math.round(row.elo)));
    var label = create("span", "rank-label", "ELO");
    score.appendChild(value);
    score.appendChild(label);

    item.appendChild(rank);
    item.appendChild(thumbLink);
    item.appendChild(main);
    item.appendChild(score);
    return item;
  }

  function showStatus(message) {
    var status = create("p", "leaderboard-status", message);
    content.replaceChildren(status);
  }

  function showEmpty() {
    summary.textContent = "No comics ranked yet.";
    var empty = create("section", "leaderboard-empty");
    var title = create("h3", null, "No rankings yet");
    var copy = create(
      "p",
      null,
      "Vote on a few comics and the leaderboard will start filling in."
    );
    var link = create("a", "button button--compact", "START VOTING");
    link.href = "/vote/";

    empty.appendChild(title);
    empty.appendChild(copy);
    empty.appendChild(link);
    content.replaceChildren(empty);
    setLive("No comics ranked yet.");
  }

  function showError(error) {
    summary.textContent = "Rankings could not be loaded.";
    var panel = create("section", "error-panel leaderboard-error");
    var title = create("h2", null, "Could not load rankings");
    var copy = create("p", null, errorText(error));
    var retry = create("button", "button", "TRY AGAIN");
    retry.type = "button";
    retry.addEventListener("click", load);

    panel.appendChild(title);
    panel.appendChild(copy);
    panel.appendChild(retry);
    content.replaceChildren(panel);
    setLive("Rankings could not be loaded.");
  }

  function errorText(error) {
    if (error && error.status === 429) {
      return "Too many requests in a short time. Wait a minute and try again.";
    }
    if (error && error.status >= 500) {
      return "The server hit a problem. Try again in a moment.";
    }
    if (error && error.name === "AbortError") {
      return "Loading took too long. Try again.";
    }
    return "The rankings could not be loaded. Try again.";
  }

  function create(tag, className, text) {
    var node = document.createElement(tag);
    if (className) {
      node.className = className;
    }
    if (text != null) {
      node.textContent = text;
    }
    return node;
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

  init();
})();
