// Scrolls the largest window of a process at a steady pace, as a hand on a trackpad would: down for some seconds, then as far back up.
//
//   scroll <pid> <seconds each way>
//
// The events go to whatever is under the pointer, so the window must be in front and the pointer is moved onto it.
import AppKit
import CoreGraphics

let pid = pid_t(CommandLine.arguments[1])!
let seconds = Double(CommandLine.arguments[2])!

// The pixels one event scrolls, sixty times a second: 1,800 pixels a second, a brisk scroll that a table can still be read at.
let step: Int32 = 30

var family: Set<pid_t> = [pid]
func grow() {
    let pipe = Pipe()
    let ps = Process()
    ps.executableURL = URL(fileURLWithPath: "/bin/ps")
    ps.arguments = ["-axo", "pid=,ppid="]
    ps.standardOutput = pipe
    try? ps.run()
    let text = String(data: pipe.fileHandleForReading.readDataToEndOfFile(), encoding: .utf8) ?? ""
    var changed = true
    while changed {
        changed = false
        for line in text.split(separator: "\n") {
            let parts = line.split(separator: " ")
            if parts.count == 2, let child = pid_t(parts[0]), let parent = pid_t(parts[1]), family.contains(parent), !family.contains(child) {
                family.insert(child)
                changed = true
            }
        }
    }
}
grow()

var best = CGRect.zero
let windows = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
for window in windows {
    guard let owner = window[kCGWindowOwnerPID as String] as? pid_t, family.contains(owner),
          let layer = window[kCGWindowLayer as String] as? Int, layer == 0,
          let bounds = window[kCGWindowBounds as String] as? [String: CGFloat] else { continue }
    let rect = CGRect(x: bounds["X"] ?? 0, y: bounds["Y"] ?? 0, width: bounds["Width"] ?? 0, height: bounds["Height"] ?? 0)
    if rect.width * rect.height > best.width * best.height { best = rect }
}
if best.isEmpty {
    FileHandle.standardError.write("the process \(pid) shows no window: bring its window to the front, and run this again\n".data(using: .utf8)!)
    exit(1)
}

// The rows of a result are in the lower part of the window in each of the clients, to the right of the tree.
let point = CGPoint(x: best.minX + best.width * 0.65, y: best.minY + best.height * 0.78)
CGEvent(mouseEventSource: nil, mouseType: .mouseMoved, mouseCursorPosition: point, mouseButton: .left)?.post(tap: .cghidEventTap)
usleep(300_000)

// Each event has its own moment, so that a slow app is sent as many as a fast one.
let events = Int(seconds * 60)
for direction: Int32 in [-1, 1] {
    let start = Date()
    for n in 0..<events {
        let wait = start.addingTimeInterval(Double(n) / 60).timeIntervalSinceNow
        if wait > 0 { usleep(UInt32(wait * 1_000_000)) }
        if let event = CGEvent(scrollWheelEvent2Source: nil, units: .pixel, wheelCount: 1, wheel1: direction * step, wheel2: 0, wheel3: 0) {
            event.location = point
            event.post(tap: .cghidEventTap)
        }
    }
}
// What was asked for has to be drawn before the processor time is read.
usleep(500_000)
