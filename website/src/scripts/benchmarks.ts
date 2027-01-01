// The benchmarks as dev/bench printed them, read from its files when the site is built, so that no page holds a number written by hand.
import startupText from "../../../dev/bench/results.tsv?raw";
import queryText from "../../../dev/bench/results-query.tsv?raw";

// The rows of a file of values parted by tabs, each by the names of its first line.
function rows(text: string): Record<string, string>[] {
  const [head, ...lines] = text.trim().split("\n").map((line) => line.split("\t"));
  return lines.map((line) => Object.fromEntries(head!.map((name, i) => [name, line[i] ?? ""])));
}

const whole = (value: string) => Number(value).toLocaleString("en-US");
// A number and its unit stay in one line of a narrow column.
const unit = (value: string, name: string) => `${value}\u00a0${name}`;

export const startup = rows(startupText).map((row) => ({
  app: row.app!,
  version: row.version!,
  size: unit(whole(row.size_mb!), "MB"),
  // DBeaver shows a splash first: its main window is the one that can be used.
  window: unit(whole(row.main_window_ms!), "ms"),
  cpu: unit(row.start_cpu_s!, "s"),
  peak: unit(whole(row.peak_memory_mb!), "MB"),
  idle: unit(whole(row.idle_memory_mb!), "MB"),
}));

export const query = rows(queryText).map((row) => ({
  app: row.app!,
  rows: whole(row.rows_read!),
  memory: unit(whole(row.result_memory_mb!), "MB"),
  scroll: unit(row.scroll_cpu_s!, "s"),
}));

// The machine and the day of the run are not in the files: change them here with the README when the benchmarks are run again.
export const measured = "Measured on an M1 MacBook (8 GB, macOS 26.3) on 2026-12-31.";
