// The pictures of the window are this many pixels, which dev/screenshots draws them at.
const width = 2600, height = 1794;

// place returns the style that puts a part of a frame of the slide where slide.json says it lies in the window.
export function place(part: { x: number; y: number; width: number; height: number }) {
  const share = (length: number, of: number) => `${(length / of) * 100}%`;
  return `left: ${share(part.x, width)}; top: ${share(part.y, height)}; width: ${share(part.width, width)}; height: ${share(part.height, height)}`;
}
