import AppKit

// Run as a standalone AppKit process. Events target the test panel only.
@main
struct Smoke {
    static var changed: (Int32, Int32)?
    static var saved: (Int32, Int32, Int32)?
    static var closed = false

    static func flush(_ seconds: TimeInterval = 0.06) {
        RunLoop.main.run(until: Date(timeIntervalSinceNow: seconds))
    }

    static func main() {
        let app = NSApplication.shared
        app.setActivationPolicy(.accessory)
        app.finishLaunching()
        RegisterSettingsCallback { size, opacity in Smoke.changed = (size, opacity) }
        RegisterWindowStateCallback { locked, x, y in Smoke.saved = (locked, x, y) }
        RegisterCloseCallback { Smoke.closed = true }
        SetFloatLyricLabels("字体大小", "不透明度")
        ShowFloatLyric("悬浮歌词 · A & B", 50, 30, 24, 144, 255)
        flush(0.25) // Allow AppKit startup and any initial hover to finish.
        guard let panel = app.windows.first(where: { $0.isVisible && $0 is NSPanel }),
              let view = panel.contentView else { fatalError("Missing lyric panel") }

        func mouse(_ type: NSEvent.EventType, _ x: CGFloat, y: CGFloat = 36) {
            let event = NSEvent.mouseEvent(with: type,
                location: NSPoint(x: view.bounds.midX - 172 + x, y: view.bounds.height - y),
                modifierFlags: [], timestamp: 0, windowNumber: panel.windowNumber,
                context: nil, eventNumber: 0, clickCount: 1, pressure: 1)!
            if x < 0 { view.mouseExited(with: event) }
            else if type == .mouseMoved { view.mouseMoved(with: event) }
            else { view.mouseDown(with: event) }
        }

        func snapshot(_ name: String) -> NSBitmapImageRep {
            view.displayIfNeeded()
            let image = view.bitmapImageRepForCachingDisplay(in: view.bounds)!
            view.cacheDisplay(in: view.bounds, to: image)
            if let directory = ProcessInfo.processInfo.environment["SNAPSHOTS"] {
                try! image.representation(using: .png, properties: [:])!.write(
                    to: URL(fileURLWithPath: directory + "/" + name + ".png"))
            }
            return image
        }

        let initial = panel.frame
        precondition(initial.size == NSSize(width: 798, height: 130))
        mouse(.mouseMoved, -200)
        flush(0.22)
        let hidden = snapshot("hidden")
        let scale = CGFloat(hidden.pixelsWide) / initial.width
        func alpha(_ image: NSBitmapImageRep, _ x: CGFloat, _ y: CGFloat) -> CGFloat {
            image.colorAt(x: Int((initial.width / 2 - 172 + x) * scale),
                          y: Int(y * scale))!.alphaComponent
        }
        precondition(alpha(hidden, 10, 12) < 0.01)
        // Exercise re-entry as well. A cold start can block the test run loop
        // for longer than the animation, so sample both passes.
        var intermediate = false
        var exitIntermediate = false
        for _ in 0..<2 {
            mouse(.mouseMoved, 100)
            let start = ProcessInfo.processInfo.systemUptime
            var previous: CGFloat = 0
            repeat {
                flush(0.016)
                let frame = snapshot("fading")
                let opacity = alpha(frame, 10, 12)
                precondition(opacity >= previous)
                precondition(alpha(frame, 10, 80) == alpha(hidden, 10, 80))
                if opacity > 0.01 && opacity < 0.66 { intermediate = true }
                previous = opacity
            } while previous < 0.66 && ProcessInfo.processInfo.systemUptime - start < 0.5
            precondition((0.66...0.7).contains(previous))
            mouse(.mouseMoved, -200)
            precondition(alpha(snapshot("leaving"), 10, 12) == previous)
            let exitStart = ProcessInfo.processInfo.systemUptime
            repeat {
                flush(0.016)
                let frame = snapshot("exit")
                let opacity = alpha(frame, 10, 12)
                precondition(opacity <= previous)
                precondition(alpha(frame, 10, 80) == alpha(hidden, 10, 80))
                if opacity > 0.01 && opacity < 0.66 { exitIntermediate = true }
                previous = opacity
            } while previous > 0.01 && ProcessInfo.processInfo.systemUptime - exitStart < 0.5
            precondition(previous < 0.01)
        }
        precondition(intermediate && exitIntermediate)
        mouse(.mouseMoved, 100)
        flush(0.22)
        let first = snapshot("toolbar")
        precondition((0.66...0.7).contains(alpha(first, 10, 12)))
        panel.setFrameOrigin(NSPoint(x: initial.minX + 40, y: initial.minY + 17))
        flush(0.15)
        precondition(saved?.1 == Int32(panel.frame.midX) && saved?.2 == Int32(panel.frame.maxY))
        mouse(.leftMouseDown, 266, y: 28)
        precondition(panel.frame.midX == initial.midX && panel.frame.minY == initial.minY + 17)
        precondition(saved?.1 == Int32(initial.midX))
        panel.setFrameOrigin(initial.origin)
        mouse(.leftMouseDown, 296, y: 28)
        precondition(saved?.0 == 1)
        mouse(.mouseMoved, 100)
        flush(0.22)
        let locked = snapshot("locked")
        precondition(alpha(locked, 10, 12) < 0.01 && alpha(locked, 172, 28) > 0.6)
        mouse(.mouseMoved, -200)
        flush(0.06)
        let partial = alpha(snapshot("unlock-fading"), 172, 28)
        precondition(partial > 0.01 && partial < 0.66)
        mouse(.mouseMoved, 100)
        precondition(alpha(snapshot("reentry"), 172, 28) == partial)
        flush(0.22)
        mouse(.leftMouseDown, 100)
        mouse(.leftMouseDown, 326, y: 28)
        precondition(panel.frame == initial && panel.isVisible && changed == nil && !closed)
        mouse(.leftMouseDown, 172, y: 28)
        precondition(saved?.0 == 0)
        mouse(.mouseMoved, 100)
        precondition(alpha(snapshot("unlocked"), 10, 12) > 0.6)
        SetFloatLyricLabels("Tamaño de fuente", "Opacidad")
        flush()
        let localized = snapshot("localized")
        precondition(first.tiffRepresentation != localized.tiffRepresentation)
        precondition(panel.frame == initial && changed == nil)
        SetFloatLyricLabels("字体大小", "不透明度")
        UpdateLyric(String(repeating: "很长的歌词 Long lyrics ", count: 10))
        flush()
        precondition(panel.frame == initial)
        let long = snapshot("long")
        precondition(first.tiffRepresentation != long.tiffRepresentation)
        mouse(.leftMouseDown, 100)
        precondition(changed?.0 == 31 && changed?.1 == 50)
        precondition(abs(panel.frame.midX - initial.midX) <= 0.5 && panel.frame.maxY == initial.maxY)
        precondition(panel.frame.size == NSSize(width: 823, height: 132))
        mouse(.leftMouseDown, 136)
        precondition(changed?.1 == 45)
        UpdateFontSize(500)
        UpdateOpacity(0)
        UpdateLyric("大字号 120")
        flush()
        precondition(panel.frame.height == 310)
        _ = snapshot("large")
        UpdateLyric("")
        flush()
        let image = snapshot("empty")
        let emptyAlpha = image.colorAt(x: 2, y: 2)!.alphaComponent
        precondition(emptyAlpha > 0 && emptyAlpha < 0.01)
        precondition(view.hitTest(NSPoint(x: 10, y: 50)) === view)
        mouse(.leftMouseDown, 326, y: 28)
        precondition(!panel.isVisible && closed)
        let x = Int32(initial.midX) - 40
        let y = Int32(initial.maxY) + 25
        RestoreFloatLyricWindow(1, x, y)
        ShowFloatLyric("再次显示", 50, 30, 0, 0, 0)
        flush()
        precondition(panel.isVisible && panel.frame.size == initial.size)
        precondition(panel.frame.midX == CGFloat(x) && panel.frame.maxY == CGFloat(y))
        mouse(.mouseMoved, 172, y: 28)
        flush(0.22)
        let restored = snapshot("restored")
        precondition(alpha(restored, 10, 12) < 0.01 && alpha(restored, 172, 28) > 0.6)
        HideFloatLyric()
        RestoreFloatLyricWindow(0, 999999, -999999)
        ShowFloatLyric("回到可见区域", 50, 30, 0, 0, 0)
        flush()
        precondition(panel.screen?.visibleFrame.contains(panel.frame) == true)
        HideFloatLyric()
        flush()
        precondition(!panel.isVisible)
        print("AppKit smoke test passed")
    }
}
