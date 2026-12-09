(function () {
  "use strict";

  var storageKey = "xkcd-theme";
  var root = document.documentElement;
  var button = document.querySelector("[data-theme-toggle]");
  var themeColor = document.getElementById("theme-color");

  function getTheme() {
    return root.dataset.theme === "light" ? "light" : "dark";
  }

  function applyTheme(theme) {
    if (theme === "light") {
      root.dataset.theme = "light";
    } else {
      delete root.dataset.theme;
    }

    if (themeColor) {
      themeColor.setAttribute("content", theme === "light" ? "#f7f3e6" : "#121212");
    }

    if (button) {
      button.textContent = theme === "light" ? "DARK" : "LIGHT";
      button.setAttribute(
        "aria-label",
        theme === "light" ? "Switch to dark theme" : "Switch to light theme"
      );
    }
  }

  function storeTheme(theme) {
    try {
      localStorage.setItem(storageKey, theme);
    } catch (error) {
      // Storage can be unavailable in private browsing modes.
    }
  }

  applyTheme(getTheme());

  if (button) {
    button.addEventListener("click", function () {
      var next = getTheme() === "light" ? "dark" : "light";
      applyTheme(next);
      storeTheme(next);
    });
  }
})();
