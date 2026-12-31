// What scrolls the page: #app on phones, where it is the scroller so the bottom bar stays put
// (app.css), otherwise the window.
export function pageScroller(): Element | Window {
  const app = document.getElementById("app");
  return app && getComputedStyle(app).overflowY === "auto" ? app : window;
}
