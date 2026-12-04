import { JSDOM } from "jsdom";
const dom = new JSDOM("<!doctype html><html><body></body></html>", {
  url: "https://example.test/miniapp",
  pretendToBeVisual: true,
});
for (const key of [
  "window",
  "document",
  "navigator",
  "location",
  "Node",
  "FormData",
  "HTMLElement",
  "Element",
  "HTMLInputElement",
  "HTMLButtonElement",
  "DocumentFragment",
  "MutationObserver",
  "PointerEvent",
  "Event",
  "MouseEvent",
  "PageTransitionEvent",
  "getComputedStyle",
] as const)
  Object.defineProperty(globalThis, key, {
    value: dom.window[key],
    configurable: true,
    writable: true,
  });
Object.assign(globalThis, {
  requestAnimationFrame: dom.window.requestAnimationFrame.bind(dom.window),
  cancelAnimationFrame: dom.window.cancelAnimationFrame.bind(dom.window),
  self: dom.window,
  IS_REACT_ACT_ENVIRONMENT: true,
});
Object.defineProperty(window, "isSecureContext", { value: true });

// JSDOM has no layout engine. components observe element sizes.
class TestResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
Object.defineProperty(globalThis, "ResizeObserver", {
  value: TestResizeObserver,
  configurable: true,
  writable: true,
});
Object.defineProperty(window, "ResizeObserver", {
  value: TestResizeObserver,
  configurable: true,
  writable: true,
});
