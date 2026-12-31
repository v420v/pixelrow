// Starts an app and times how long its windows take to show.
// It prints the process ID, then the milliseconds until the first window and until the first window as large as a main one.
// The app is left running, for the caller to measure and to end.
import CoreGraphics
import Darwin
import Foundation

// A splash screen is smaller than this, and the window an app is used in is not.
let mainWidth = 700.0, mainHeight = 440.0
// An app that shows no main window in this many seconds is given up on.
let limit = 90.0

let args = CommandLine.arguments
guard args.count >= 2 else {
    FileHandle.standardError.write("usage: launch <executable> [NAME=value ...]\n".data(using: .utf8)!)
    exit(2)
}
let app = Process()
app.executableURL = URL(fileURLWithPath: args[1])
var env = ProcessInfo.processInfo.environment
for pair in args.dropFirst(2) {
    let parts = pair.split(separator: "=", maxSplits: 1)
    if parts.count == 2 { env[String(parts[0])] = String(parts[1]) }
}
app.environment = env
app.standardOutput = FileHandle.nullDevice
app.standardError = FileHandle.nullDevice

// An app may show its windows from a process it starts, as one on a Java runtime can.
func family(_ pid: pid_t) -> Set<pid_t> {
    var all: Set<pid_t> = [pid]
    var buf = [pid_t](repeating: 0, count: 256)
    let n = proc_listchildpids(pid, &buf, Int32(buf.count * MemoryLayout<pid_t>.size))
    if n > 0 { for child in buf.prefix(Int(n)) where child > 0 { all.formUnion(family(child)) } }
    return all
}

let start = DispatchTime.now()
try app.run()
let pid = app.processIdentifier
var first = -1.0, main = -1.0
while main < 0 {
    let elapsed = Double(DispatchTime.now().uptimeNanoseconds - start.uptimeNanoseconds) / 1e6
    if elapsed > limit * 1000 || !app.isRunning { break }
    let pids = family(pid)
    let windows = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
    for w in windows {
        guard let owner = w[kCGWindowOwnerPID as String] as? Int32, pids.contains(owner),
              (w[kCGWindowLayer as String] as? Int) == 0,
              let b = w[kCGWindowBounds as String] as? [String: Double],
              let width = b["Width"], let height = b["Height"], width >= 100, height >= 100
        else { continue }
        if first < 0 { first = elapsed }
        if width >= mainWidth && height >= mainHeight { main = elapsed }
    }
    usleep(5000)
}
print(pid, Int(first.rounded()), Int(main.rounded()))
