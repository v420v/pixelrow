"use strict";

// The marks of the page are drawn as the icon is: lines of short pieces that each miss their place a little.
// They are drawn again whenever what they mark changes its size, from the same numbers, so that they do not move as the window is resized.

const SVG = "http://www.w3.org/2000/svg";
const INK = "#3b3a4a";
const PURPLE = "#8b6cf7";

// random returns a source of numbers from 0 to 1 that gives the same ones for the same seed.
function random(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

// wobble returns the path of a line from one point to another whose points in between each stray by up to shake.
function wobble(rand, x0, y0, x1, y1, shake) {
  const steps = Math.max(2, Math.round(Math.hypot(x1 - x0, y1 - y0) / 18));
  let d = "";
  for (let i = 0; i <= steps; i++) {
    const x = x0 + ((x1 - x0) * i) / steps + (rand() - 0.5) * 2 * shake;
    const y = y0 + ((y1 - y0) * i) / steps + (rand() - 0.5) * 2 * shake;
    d += (i ? " L" : "M") + x.toFixed(1) + " " + y.toFixed(1);
  }
  return d;
}

function stroke(svg, d, color, width, opacity) {
  const path = document.createElementNS(SVG, "path");
  path.setAttribute("d", d);
  path.setAttribute("fill", "none");
  path.setAttribute("stroke", color);
  path.setAttribute("stroke-width", width);
  path.setAttribute("stroke-opacity", opacity);
  path.setAttribute("stroke-linecap", "round");
  path.setAttribute("stroke-linejoin", "round");
  svg.append(path);
}

// A line of ink is drawn twice, the second time thin and faint, as a pen that went over it again.
function ink(svg, rand, x0, y0, x1, y1) {
  stroke(svg, wobble(rand, x0, y0, x1, y1, 1.1), INK, 3.2, 0.92);
  stroke(svg, wobble(rand, x0, y0, x1, y1, 1.8), INK, 1.4, 0.3);
}

const draw = {
  // The strokes of a marker, down to the right as those of the icon's row, each of a width and a strength of its own.
  hatch(svg, rand, w, h) {
    const top = h * 0.14, bottom = h * 0.96, tall = bottom - top;
    for (let x = -tall; x < w; x += 5 + rand() * 4) {
      const from = Math.max(x, 0), to = Math.min(x + tall, w);
      if (to - from < 4) continue;
      const d = wobble(rand, from, top + (from - x), to, top + (to - x), 0.8);
      stroke(svg, d, PURPLE, 2.5 + rand() * 4.5, 0.4 + rand() * 0.4);
    }
  },
  scribble(svg, rand, w, h) {
    for (let x = -h; x < w; x += 20 + rand() * 18) {
      const from = Math.max(x, 0), to = Math.min(x + h, w);
      if (to - from < 40) continue;
      stroke(svg, wobble(rand, from, from - x, to, to - x, 3), PURPLE, 6 + rand() * 10, 0.3 + rand() * 0.4);
    }
  },
  box(svg, rand, w, h) {
    const over = 5;
    ink(svg, rand, -over, 0, w + over, 0);
    ink(svg, rand, w, -over, w, h + over);
    ink(svg, rand, w + over, h, -over, h);
    ink(svg, rand, 0, h + over, 0, -over);
  },
  underline(svg, rand, w, h) {
    ink(svg, rand, -2, h - 2, w + 2, h - 2);
  },
};

function sketch(el, seed) {
  let svg = el.querySelector(":scope > svg.sketch");
  if (!svg) {
    svg = document.createElementNS(SVG, "svg");
    svg.setAttribute("class", "sketch");
    svg.setAttribute("aria-hidden", "true");
    el.prepend(svg);
  }
  svg.replaceChildren();
  draw[el.dataset.sketch](svg, random(seed), el.offsetWidth, el.offsetHeight, el);
}

const sizes = new ResizeObserver((entries) => {
  for (const entry of entries) sketch(entry.target, Number(entry.target.dataset.seed));
});
document.querySelectorAll("[data-sketch]").forEach((el, i) => {
  el.dataset.seed = 7 + i * 101;
  sizes.observe(el);
});

// The film: the app being used, which dev/screenshots recorded as the parts of the window that changed, and where the pointer and the camera were.

const ease = (k) => k * k * (3 - 2 * k);

// along returns where something is at the time t that goes from place to place: each of steps says when it leaves, how long it takes, and where to.
// It is at the first place before the first step.
function along(steps, t, keys) {
  let at = steps[0];
  for (const step of steps) {
    if (step.at > t) break;
    const k = step.for ? ease(Math.min((t - step.at) / step.for, 1)) : 1;
    const next = {};
    for (const key of keys) next[key] = at[key] + (step[key] - at[key]) * k;
    at = next;
  }
  return at;
}

function playFilm(stage, film) {
  const reel = stage.querySelector(".reel");
  const pointer = stage.querySelector(".pointer");
  const canvas = stage.querySelector("canvas");
  canvas.width = film.width;
  canvas.height = film.height;
  const pen = canvas.getContext("2d");
  const parts = film.parts.map((part) => Object.assign(new Image(), { src: "film/" + part.src }));

  let t = 0, before = 0, drawn = 0, clicked = 0, seen = false, frame = 0;

  function draw(now) {
    frame = 0;
    // A tab that was hidden comes back after a long time, which the film does not jump over.
    t += Math.min(now - before, 50);
    before = now;
    if (t >= film.length) {
      t = 0;
      drawn = 0;
      clicked = 0;
    }
    for (; drawn < parts.length && film.parts[drawn].at <= t; drawn++) {
      pen.drawImage(parts[drawn], film.parts[drawn].x, film.parts[drawn].y);
    }
    for (; clicked < film.clicks.length && film.clicks[clicked] <= t; clicked++) {
      pointer.classList.remove("click");
      // Reading a size makes the browser forget the animation that ran, so that it runs again.
      void pointer.offsetWidth;
      pointer.classList.add("click");
    }

    const at = along(film.moves, t, ["x", "y"]);
    pointer.style.transform = `translate(${(at.x / film.width) * reel.offsetWidth}px, ${(at.y / film.height) * reel.offsetHeight}px)`;

    // The camera keeps its place in the middle of the window, but never looks past an edge of it.
    const view = along(film.views, t, ["x", "y", "zoom"]);
    const shift = (place, size) => Math.min(Math.max(0.5 - (place / size) * view.zoom, 1 - view.zoom), 0) * 100;
    reel.style.transform = `translate(${shift(view.x, film.width)}%, ${shift(view.y, film.height)}%) scale(${view.zoom})`;

    if (seen) frame = requestAnimationFrame(draw);
  }

  Promise.all(parts.map((part) => part.decode())).then(() => {
    new IntersectionObserver(([entry]) => {
      seen = entry.isIntersecting;
      if (!seen || frame) return;
      stage.classList.add("playing");
      before = performance.now();
      frame = requestAnimationFrame(draw);
    }, { threshold: 0.25 }).observe(stage);
  }, () => {});
}

// Someone who asked their system for less motion gets the pictures at rest.
const still = matchMedia("(prefers-reduced-motion: reduce)");

const filmStage = document.querySelector(".film");
if (filmStage && typeof film !== "undefined" && !still.matches) playFilm(filmStage, film);

// The spaces: the window goes from one space to the other and back, for as long as it is in view.

const spaces = document.querySelector(".spaces");
const shots = [...spaces.querySelectorAll(".window img")];

// The pictures are the first space, the stills of the slide, and the other space. The way back is the same slide, backward.
// rest is how long a space stays, long enough to read its tabs, and step how long a still of the slide does, both in milliseconds.
// lead is the wait before the first slide, short so that the window is seen to move soon after it comes into view.
const rest = 1500, step = 45, lead = 500;
const last = shots.length - 1;

let shot = 0, toward = 1, timer = 0;

function show(next) {
  shots[shot].classList.remove("on");
  shots[next].classList.add("on");
  shot = next;
}

function play() {
  show(shot + toward);
  const resting = shot === 0 || shot === last;
  if (resting) toward = -toward;
  timer = setTimeout(play, resting ? rest : step);
}

// It plays only while it is seen, and only once every still is ready, so that none is missing from the slide.
const ready = Promise.all(shots.map((img) => {
  img.loading = "eager";
  return img.decode().catch(() => {});
}));
// shown is whether the window is in view now, which it may no longer be when the stills are ready.
let shown = false;
new IntersectionObserver(([entry]) => {
  clearTimeout(timer);
  timer = 0;
  shown = entry.isIntersecting;
  if (!shown || still.matches) return;
  ready.then(() => {
    if (shown && !timer) timer = setTimeout(play, lead);
  });
}, { threshold: 0.4 }).observe(spaces.querySelector(".window"));
