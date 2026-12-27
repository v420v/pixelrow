// The pictures of stage are a space and another, and between them the frames of the slide from the first to the other, as the app drew them.
// A frame is the parts of the window that differ from one of the two pictures, which lies under it.
// The way back is the same slide, backward.

// step is how long a frame of the slide stays, which is how long the app showed it, and lead the wait before the first slide, both in milliseconds.
// lead is short, so that the window is seen to move soon after it comes into view.
const step = 1000 / 60, lead = 500;

const still = matchMedia("(prefers-reduced-motion: reduce)");

// rest is how long a space stays before the slide to the other, in milliseconds.
export function playSlide(stage: HTMLElement, rest: number) {
  const [first, other] = stage.querySelectorAll<HTMLImageElement>(":scope > img");
  const frames = [...stage.querySelectorAll<HTMLElement>(".still")];
  if (!first || !other || !frames.length) return;
  // A place is the first space, at 0, a frame of the slide, or the other space, at last.
  const last = frames.length + 1;

  let at = 0, toward = 1, from = 0, began = 0, timer = 0, frame = 0;

  function show(next: number) {
    const shown = frames[next - 1];
    const onFirst = next === 0 || shown?.dataset.on === "first";
    first!.classList.toggle("on", onFirst);
    other!.classList.toggle("on", !onFirst);
    frames[at - 1]?.classList.remove("on");
    shown?.classList.add("on");
    at = next;
  }

  // The place is read off the clock, so that a screen that draws slower than the app did skips frames and does not slow the slide.
  function slide(now: number) {
    const gone = 1 + Math.floor((now - began) / step);
    const next = Math.min(Math.max(from + toward * gone, 0), last);
    if (next !== at) show(next);
    if (next === 0 || next === last) {
      toward = -toward;
      frame = 0;
      timer = window.setTimeout(start, rest);
      return;
    }
    frame = requestAnimationFrame(slide);
  }

  function start() {
    timer = 0;
    from = at;
    began = performance.now();
    frame = requestAnimationFrame(slide);
  }

  // It plays only while it is seen, and only once every picture is ready, so that none is missing from the slide.
  const ready = Promise.all([...stage.querySelectorAll("img")].map((img) => {
    img.loading = "eager";
    return img.decode().catch(() => {});
  }));
  // shown is whether the window is in view now, which it may no longer be when the pictures are ready.
  let shown = false;
  new IntersectionObserver((entries) => {
    clearTimeout(timer);
    cancelAnimationFrame(frame);
    timer = frame = 0;
    // The last entry is the newest, when a fast scroll hands over several at once.
    shown = entries.at(-1)!.isIntersecting;
    if (!shown || still.matches) return;
    ready.then(() => {
      if (shown && !timer && !frame) timer = window.setTimeout(start, lead);
    });
  }, { threshold: 0.4 }).observe(stage);
}
