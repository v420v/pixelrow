// The pictures of stage are a space, the stills of the slide to another, and that other space, lying on one another.
// The way back is the same slide, backward.

// step is how long a still of the slide stays, and lead the wait before the first slide, both in milliseconds.
// lead is short, so that the window is seen to move soon after it comes into view.
const step = 45, lead = 500;

const still = matchMedia("(prefers-reduced-motion: reduce)");

// rest is how long a space stays before the slide to the other, in milliseconds.
export function playSlide(stage: HTMLElement, rest: number) {
  const shots = [...stage.querySelectorAll("img")];
  if (shots.length < 2) return;
  const last = shots.length - 1;

  let shot = 0, toward = 1, timer = 0;

  function show(next: number) {
    shots[shot]!.classList.remove("on");
    shots[next]!.classList.add("on");
    shot = next;
  }

  function play() {
    show(shot + toward);
    const resting = shot === 0 || shot === last;
    if (resting) toward = -toward;
    timer = window.setTimeout(play, resting ? rest : step);
  }

  // It plays only while it is seen, and only once every still is ready, so that none is missing from the slide.
  const ready = Promise.all(shots.map((img) => {
    img.loading = "eager";
    return img.decode().catch(() => {});
  }));
  // shown is whether the window is in view now, which it may no longer be when the stills are ready.
  let shown = false;
  new IntersectionObserver((entries) => {
    clearTimeout(timer);
    timer = 0;
    // The last entry is the newest, when a fast scroll hands over several at once.
    shown = entries.at(-1)!.isIntersecting;
    if (!shown || still.matches) return;
    ready.then(() => {
      if (shown && !timer) timer = window.setTimeout(play, lead);
    });
  }, { threshold: 0.4 }).observe(stage);
}
