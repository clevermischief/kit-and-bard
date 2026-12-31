import { describe, expect, it, vi } from "vitest";
import { nearView, type NearEnvironment } from "./near-view";

class FakeObserver {
  observed = new Set<Element>();
  disconnected = false;
  constructor(
    public callback: IntersectionObserverCallback,
    public options: IntersectionObserverInit,
  ) {}
  observe(element: Element) {
    this.observed.add(element);
  }
  unobserve(element: Element) {
    this.observed.delete(element);
  }
  disconnect() {
    this.disconnected = true;
    this.observed.clear();
  }
  report(element: Element, isIntersecting: boolean) {
    this.callback(
      [{ target: element, isIntersecting } as IntersectionObserverEntry],
      this as unknown as IntersectionObserver,
    );
  }
}

function fakeEnvironment(scroller: Element | null) {
  const observers: FakeObserver[] = [];
  let resize = () => {};
  const env: NearEnvironment & { scroller: () => Element | null } = {
    scroller: () => scroller,
    observer: (callback, options) => {
      const observer = new FakeObserver(callback, options);
      observers.push(observer);
      return observer;
    },
    onResize: (listener) => {
      resize = listener;
      return () => {
        resize = () => {};
      };
    },
  };
  return {
    env,
    observers,
    resize: () => resize(),
    setScroller: (next: Element | null) => {
      scroller = next;
    },
  };
}

const element = (name: string) => ({ name }) as unknown as Element;

describe("nearView", () => {
  it("measures whole screens in the page's scroller and reports only approaches", () => {
    const app = element("app");
    const { env, observers } = fakeEnvironment(app);
    const near = vi.fn();
    const tile = element("tile");
    nearView(3, env).watch(tile, near);
    expect(observers).toHaveLength(1);
    expect(observers[0]?.options).toEqual({ root: app, rootMargin: "300% 0px" });
    observers[0]?.report(tile, false);
    expect(near).not.toHaveBeenCalled();
    observers[0]?.report(tile, true);
    expect(near).toHaveBeenCalledTimes(1);
  });

  it("stops one element or all, and follows a change of scroller", () => {
    const { env, observers, resize, setScroller } = fakeEnvironment(null);
    const view = nearView(2, env);
    const first = element("first"),
      second = element("second");
    const unwatch = view.watch(first, () => {});
    view.watch(second, () => {});
    expect(observers[0]?.options.root).toBeNull();
    unwatch();
    expect([...(observers[0]?.observed ?? [])]).toEqual([second]);
    resize();
    expect(observers).toHaveLength(1);
    const app = element("app");
    setScroller(app);
    resize();
    expect(observers[0]?.disconnected).toBe(true);
    expect(observers[1]?.options.root).toBe(app);
    expect([...(observers[1]?.observed ?? [])]).toEqual([second]);
    view.stop();
    expect(observers[1]?.disconnected).toBe(true);
    resize();
    expect(observers).toHaveLength(2);
  });

  it("calls at once where the browser cannot watch", () => {
    const near = vi.fn();
    nearView(2, { scroller: () => null, observer: null, onResize: () => () => {} }).watch(
      element("tile"),
      near,
    );
    expect(near).toHaveBeenCalledTimes(1);
  });
});
