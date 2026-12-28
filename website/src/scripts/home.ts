import { playSlide } from "./slide";

// A step says when something leaves for a place, how long the way takes, and where to: the keys K are what the place is given in.
type Step<K extends string> = { at: number; for: number } & Record<K, number>;

// The film as dev/screenshots writes it to film/film.js, which the page loads before this script.
interface Film {
  width: number;
  height: number;
  length: number;
  parts: { at: number; x: number; y: number; src: string }[];
  clicks: number[];
  moves: Step<"x" | "y">[];
  views: Step<"x" | "y" | "zoom">[];
}
declare const film: Film | undefined;

// The button of the hero downloads for the system of the reader, and its menu holds the rest.
// What reads as none of them, such as a phone, keeps macOS on the button.

const asked = (navigator as Navigator & { userAgentData?: { getHighEntropyValues(hints: string[]): Promise<{ architecture?: string }> } }).userAgentData;
const onWindows = /Windows/.test(navigator.userAgent);
// Android says Linux too.
const onLinux = /Linux/.test(navigator.userAgent) && !/Android/.test(navigator.userAgent);

const pick = document.querySelector<HTMLElement>("[data-pick]");
const main = pick?.querySelector<HTMLAnchorElement>(":scope > a");
const menu = pick?.querySelector<HTMLDetailsElement>("details");
if (pick && main && menu) {
  const offer = (system: string) => {
    for (const item of menu.querySelectorAll<HTMLElement>("[data-system]")) {
      item.hidden = item.dataset.system === system;
      if (!item.hidden) continue;
      main.href = item.querySelector("a")!.href;
      main.querySelector("span")!.textContent = item.dataset.label!;
    }
  };
  if (onWindows) {
    offer("windows");
    // The user agent of a browser on Windows says x64 on Arm too, so only a browser that tells the architecture when asked gets the build for Arm.
    asked?.getHighEntropyValues(["architecture"]).then((told) => {
      if (told.architecture === "arm") offer("windows-arm");
    }, () => {});
  }
  if (onLinux) offer("linux");
  document.addEventListener("click", (event) => {
    const on = event.target as Node;
    if (!menu.contains(on) || menu.querySelector("ul")!.contains(on)) menu.open = false;
  });
  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || !menu.open) return;
    menu.open = false;
    menu.querySelector("summary")!.focus();
  });
}

// At the foot of the page both systems have a button, that of the reader first.

if (onWindows) {
  for (const offers of document.querySelectorAll<HTMLElement>("[data-downloads]")) {
    const windows = offers.querySelector<HTMLAnchorElement>('[data-system="windows"]');
    const macos = offers.querySelector<HTMLAnchorElement>('[data-system="macos"]');
    if (!windows || !macos) continue;
    windows.classList.remove("quiet");
    macos.classList.add("quiet");
    offers.prepend(windows);
    asked?.getHighEntropyValues(["architecture"]).then((told) => {
      if (told.architecture === "arm" && offers.dataset.windowsArm) windows.href = offers.dataset.windowsArm;
    }, () => {});
  }
}

// The film: the app being used, which dev/screenshots recorded as the parts of the window that changed, and where the pointer and the camera were.

const ease = (k: number) => k * k * (3 - 2 * k);

// along returns where something is at the time t that goes from place to place: each of steps says when it leaves, how long it takes, and where to.
// It is at the first place before the first step.
function along<K extends string>(steps: Step<K>[], t: number, keys: K[]): Record<K, number> {
  let at: Record<K, number> = steps[0]!;
  for (const step of steps) {
    if (step.at > t) break;
    const k = step.for ? ease(Math.min((t - step.at) / step.for, 1)) : 1;
    const next = {} as Record<K, number>;
    for (const key of keys) next[key] = at[key] + (step[key] - at[key]) * k;
    at = next;
  }
  return at;
}

function playFilm(stage: HTMLElement, film: Film) {
  const reel = stage.querySelector<HTMLElement>(".reel");
  const pointer = stage.querySelector<HTMLElement>(".pointer");
  const canvas = stage.querySelector("canvas");
  const pen = canvas?.getContext("2d");
  if (!reel || !pointer || !canvas || !pen) return;
  canvas.width = film.width;
  canvas.height = film.height;
  const parts = film.parts.map((part) => Object.assign(new Image(), { src: "film/" + part.src }));

  let t = 0, before = 0, drawn = 0, clicked = 0, seen = false, frame = 0;

  function draw(now: number) {
    frame = 0;
    // A tab that was hidden comes back after a long time, which the film does not jump over.
    t += Math.min(now - before, 50);
    before = now;
    if (t >= film.length) {
      t = 0;
      drawn = 0;
      clicked = 0;
    }
    for (; drawn < parts.length && film.parts[drawn]!.at <= t; drawn++) {
      const part = film.parts[drawn]!;
      pen!.drawImage(parts[drawn]!, part.x, part.y);
    }
    for (; clicked < film.clicks.length && film.clicks[clicked]! <= t; clicked++) {
      pointer!.classList.remove("click");
      // Reading a size makes the browser forget the animation that ran, so that it runs again.
      void pointer!.offsetWidth;
      pointer!.classList.add("click");
    }

    const at = along(film.moves, t, ["x", "y"]);
    pointer!.style.transform = `translate(${(at.x / film.width) * reel!.offsetWidth}px, ${(at.y / film.height) * reel!.offsetHeight}px)`;

    // The camera keeps its place in the middle of the window, but never looks past an edge of it.
    const view = along(film.views, t, ["x", "y", "zoom"]);
    const shift = (place: number, size: number) => Math.min(Math.max(0.5 - (place / size) * view.zoom, 1 - view.zoom), 0) * 100;
    reel!.style.transform = `translate(${shift(view.x, film.width)}%, ${shift(view.y, film.height)}%) scale(${view.zoom})`;

    if (seen) frame = requestAnimationFrame(draw);
  }

  Promise.all(parts.map((part) => part.decode())).then(() => {
    new IntersectionObserver(([entry]) => {
      seen = entry!.isIntersecting;
      if (!seen || frame) return;
      stage.classList.add("playing");
      before = performance.now();
      frame = requestAnimationFrame(draw);
    }, { threshold: 0.25 }).observe(stage);
  }, () => {});
}

// Someone who asked their system for less motion gets the pictures at rest.
const still = matchMedia("(prefers-reduced-motion: reduce)");

const filmStage = document.querySelector<HTMLElement>(".film");
if (filmStage && typeof film !== "undefined" && !still.matches) playFilm(filmStage, film);

// The spaces: the window goes from one space to the other and back, for as long as it is in view.

const stage = document.querySelector<HTMLElement>(".spaces .window");
// A space stays long enough to read its tabs.
if (stage) playSlide(stage, 1500);
