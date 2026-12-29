import AppKit

public typealias CloseCallback = @convention(c) () -> Void
public typealias SettingsCallback = @convention(c) (Int32, Int32) -> Void
public typealias WindowStateCallback = @convention(c) (Int32, Int32, Int32) -> Void

// Keep logical sizes and button positions in sync with windows/layout.go.
private struct Settings {
    var fontSize: Int32 = 30
    var opacity: Double = 50
    var stroke = NSColor.systemBlue

    mutating func setSize(_ value: Int32) {
        fontSize = min(120, max(12, value))
    }

    mutating func setOpacity(_ value: Double) {
        opacity = min(100, max(0, value))
    }

    func frame(in work: NSRect, anchor: NSPoint?) -> NSRect {
        let size = CGFloat(fontSize)
        let width = min(work.width, max(Button.barWidth + 8, 25 * size + 48))
        let height = min(work.height, 2 * size + 70)
        // Anchor the toolbar so repeated clicks stay on the same control.
        let x = (anchor?.x ?? work.midX) - width / 2
        let y = anchor.map { $0.y - height } ?? work.minY + 40
        return NSRect(x: min(max(work.minX, x), work.maxX - width),
                      y: min(max(work.minY, y), work.maxY - height),
                      width: width, height: height)
    }
}

private enum Button: Int {
    case smaller = 4, larger = 86, dimmer = 122, darker = 216
    case center = 252, lock = 282, close = 312, unlock = 158

    static let barWidth: CGFloat = 344
    static let controls: [Button] = [.smaller, .larger, .dimmer, .darker, .center, .lock, .close]

    func rect(in bar: NSRect) -> NSRect {
        let y: CGFloat
        switch self {
        case .smaller, .larger, .dimmer, .darker: y = 2
        default: y = 10
        }
        return NSRect(x: bar.minX + CGFloat(rawValue), y: bar.minY + y, width: 28, height: 28)
    }

    // Draw around the hit target's midpoint, independently of font baselines.
    func draw(in rect: NSRect, highlighted: Bool) {
        let path = NSBezierPath()
        path.lineWidth = 1.7
        path.lineCapStyle = .round
        path.lineJoinStyle = .round
        func point(_ x: CGFloat, _ y: CGFloat) -> NSPoint {
            NSPoint(x: rect.midX + x, y: rect.midY - y)
        }
        func line(_ x: CGFloat, _ y: CGFloat, _ x2: CGFloat, _ y2: CGFloat) {
            path.move(to: point(x, y))
            path.line(to: point(x2, y2))
        }
        switch self {
        case .larger, .darker:
            line(0, -5.5, 0, 5.5)
            fallthrough
        case .smaller, .dimmer:
            line(-5.5, 0, 5.5, 0)
        case .close:
            line(-4.5, -4.5, 4.5, 4.5)
            line(-4.5, 4.5, 4.5, -4.5)
        case .center:
            line(0, -7, 0, 7)
            for side: CGFloat in [-1, 1] {
                line(9 * side, 0, 3 * side, 0)
                line(6 * side, -3, 3 * side, 0)
                line(6 * side, 3, 3 * side, 0)
            }
        case .lock, .unlock:
            let body = NSRect(x: rect.midX - 6, y: rect.midY - 7, width: 12, height: 8)
            path.appendRoundedRect(body, xRadius: 2, yRadius: 2)
            line(0, 2.5, 0, 3.5)
            line(-3.5, -1, -3.5, -3.5)
            path.appendArc(withCenter: point(0, -3.5), radius: 3.5,
                           startAngle: 180, endAngle: self == .lock ? 0 : 20, clockwise: true)
            if self == .lock { path.line(to: point(3.5, -1)) }
        }
        NSColor(white: 1, alpha: highlighted ? 1 : 0.88).setStroke()
        path.stroke()
    }
}

private final class LyricView: NSView {
    var settings = Settings()
    var lyric = ""
    var fontLabel = "A"
    var opacityLabel = "◐"
    var onPress: ((Button) -> Void)?
    private var tracking: NSTrackingArea?
    private var hovering = false
    private var toolbarAlpha: CGFloat = 0
    private var fadeTimer: DispatchSourceTimer?
    var locked = false {
        didSet {
            highlight = nil
            needsDisplay = true
        }
    }
    private var buttons: [Button] { locked ? [.unlock] : Button.controls }
    private var highlight: Button?

    private var toolbar: NSRect {
        NSRect(x: bounds.midX - Button.barWidth / 2, y: bounds.maxY - 52,
               width: Button.barWidth, height: 48)
    }

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        if let tracking = tracking { removeTrackingArea(tracking) }
        let area = NSTrackingArea(rect: .zero, options: [.inVisibleRect, .activeAlways,
            .mouseEnteredAndExited, .mouseMoved], owner: self, userInfo: nil)
        addTrackingArea(area)
        tracking = area
    }

    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    private func button(at point: NSPoint) -> Button? {
        buttons.first { $0.rect(in: toolbar).contains(point) }
    }

    private func setHovering(_ inside: Bool) {
        hovering = inside
        fadeTimer?.cancel()
        fadeTimer = nil
        let from = toolbarAlpha
        let target: CGFloat = inside ? 1 : 0
        guard from != target else { return }
        let timer = DispatchSource.makeTimerSource(queue: .main)
        let start = DispatchTime.now()
        timer.schedule(deadline: start + .milliseconds(16), repeating: .milliseconds(16),
                       leeway: .milliseconds(1))
        timer.setEventHandler { [weak self] in
            guard let self = self, self.hovering == inside else { return }
            let elapsed = DispatchTime.now().uptimeNanoseconds - start.uptimeNanoseconds
            let t = min(1, CGFloat(elapsed) / 180_000_000)
            self.toolbarAlpha = target + (from - target) * (1 - t) * (1 - t)
            self.setNeedsDisplay(self.toolbar)
            if t >= 1 {
                self.fadeTimer?.cancel()
                self.fadeTimer = nil
            }
        }
        fadeTimer = timer
        timer.resume()
    }

    func resetHover() {
        fadeTimer?.cancel()
        fadeTimer = nil
        hovering = false
        highlight = nil
        toolbarAlpha = 0
    }

    func updateHover(_ point: NSPoint?) {
        let inside = point.map { bounds.contains($0) } ?? false
        let button = point.flatMap { self.button(at: $0) }
        if inside != hovering || button != highlight {
            if inside != hovering { setHovering(inside) }
            highlight = button
            setNeedsDisplay(toolbar)
        }
    }

    override func mouseEntered(with event: NSEvent) { mouseMoved(with: event) }
    override func mouseMoved(with event: NSEvent) {
        updateHover(convert(event.locationInWindow, from: nil))
    }
    override func mouseExited(with event: NSEvent) { updateHover(nil) }

    override func mouseDown(with event: NSEvent) {
        let point = convert(event.locationInWindow, from: nil)
        if let button = button(at: point) {
            onPress?(button)
        } else if !locked {
            window?.performDrag(with: event)
            updateHover(window?.mouseLocationOutsideOfEventStream)
        }
    }

    private func drawText(_ text: String, in rect: NSRect, size: CGFloat, outline: NSColor? = nil) {
        let style = NSMutableParagraphStyle()
        style.alignment = .center
        style.lineBreakMode = .byTruncatingTail
        let font = NSFont.systemFont(ofSize: size, weight: .medium)
        let attributes: [NSAttributedString.Key: Any] = [
            .font: font, .paragraphStyle: style,
            .foregroundColor: NSColor(white: 1, alpha: outline == nil ? 0.88 : 1)
        ]
        let line = text as NSString
        let height = ceil(line.size(withAttributes: attributes).height)
        let box = NSRect(x: rect.minX, y: floor(rect.midY - height / 2),
                         width: rect.width, height: height)
        if let outline = outline {
            var edge = attributes
            edge[.strokeColor] = outline
            edge[.strokeWidth] = max(8, 200 / size)
            line.draw(in: box, withAttributes: edge)
        }
        line.draw(in: box, withAttributes: attributes)
    }

    override func draw(_ dirtyRect: NSRect) {
        // Alpha zero lets clicks pass through the WindowServer, including empty lyrics.
        NSColor.black.withAlphaComponent(1.0 / 255).setFill()
        bounds.fill(using: .copy)
        let content = NSRect(x: 0, y: 0, width: bounds.width, height: max(0, toolbar.minY - 4))
        if dirtyRect.intersects(content) {
            NSColor.black.withAlphaComponent(max(1.0 / 255, settings.opacity / 100)).setFill()
            content.fill(using: .copy)
            drawText(lyric, in: content.insetBy(dx: 24, dy: 0),
                     size: CGFloat(settings.fontSize), outline: settings.stroke)
        }

        guard toolbarAlpha > 0, dirtyRect.intersects(toolbar),
              let context = NSGraphicsContext.current?.cgContext else { return }
        context.saveGState()
        context.setAlpha(toolbarAlpha)
        context.beginTransparencyLayer(in: toolbar, auxiliaryInfo: nil)
        defer {
            context.endTransparencyLayer()
            context.restoreGState()
        }
        let bar = toolbar
        let background = locked ? Button.unlock.rect(in: bar).insetBy(dx: -2, dy: -2) : bar
        NSColor(srgbRed: 32/255, green: 34/255, blue: 40/255, alpha: 0.68).setFill()
        NSBezierPath(roundedRect: background, xRadius: 10, yRadius: 10).fill()
        for button in buttons {
            let rect = button.rect(in: bar)
            if highlight == button {
                let fill = button == .close
                    ? NSColor(srgbRed: 1, green: 59/255, blue: 48/255, alpha: 0.8)
                    : NSColor(white: 1, alpha: 0.16)
                fill.setFill()
                NSBezierPath(roundedRect: rect, xRadius: 7, yRadius: 7).fill()
            }
            button.draw(in: rect, highlighted: highlight == button)
        }
        guard !locked else { return }
        NSColor(white: 1, alpha: 0.22).setFill()
        for x in [117, 247] {
            NSRect(x: bar.minX + CGFloat(x), y: bar.minY + 8, width: 1, height: 32).fill()
        }
        drawText(fontLabel, in: NSRect(x: bar.minX + 3, y: bar.minY + 28,
                 width: 112, height: 18), size: 12)
        drawText(opacityLabel, in: NSRect(x: bar.minX + 122, y: bar.minY + 28,
                 width: 122, height: 18), size: 12)
        drawText("\(settings.fontSize)", in: NSRect(x: bar.minX + 32, y: bar.minY,
                 width: 54, height: 32), size: 13)
        drawText("\(Int(settings.opacity.rounded()))%", in: NSRect(x: bar.minX + 150,
                 y: bar.minY, width: 66, height: 32), size: 13)
    }
}

private final class FloatLyricManager {
    static let shared = FloatLyricManager()
    let view = LyricView()
    var closeCallback: CloseCallback?
    var settingsCallback: SettingsCallback?
    var windowStateCallback: WindowStateCallback?
    private let panel = NSPanel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel],
                                backing: .buffered, defer: false)
    private var positioned = false
    private var restoredAnchor: NSPoint?
    private var moveTimer: Timer?
    private var anchor: NSPoint { NSPoint(x: panel.frame.midX, y: panel.frame.maxY) }

    private init() {
        panel.isFloatingPanel = true
        panel.level = .floating
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = false
        panel.hidesOnDeactivate = false
        panel.acceptsMouseMovedEvents = true
        panel.contentView = view
        view.onPress = { [weak self] button in self?.press(button) }
        NotificationCenter.default.addObserver(self, selector: #selector(screenChanged),
            name: NSApplication.didChangeScreenParametersNotification, object: nil)
        NotificationCenter.default.addObserver(self, selector: #selector(windowMoved),
            name: NSWindow.didMoveNotification, object: panel)
    }

    // AppKit can send many notifications during one drag. Save the settled frame.
    @objc private func windowMoved() {
        guard panel.isVisible else { return }
        moveTimer?.invalidate()
        moveTimer = Timer.scheduledTimer(withTimeInterval: 0.1, repeats: false) { [weak self] _ in
            self?.saveWindowState()
        }
    }

    private func saveWindowState() {
        moveTimer?.invalidate()
        moveTimer = nil
        windowStateCallback?(view.locked ? 1 : 0, Int32(anchor.x.rounded()), Int32(anchor.y.rounded()))
    }

    func restore(locked: Bool, anchor: NSPoint) {
        view.locked = locked
        restoredAnchor = anchor
    }

    @objc private func screenChanged() {
        if panel.isVisible { resize() }
    }

    func resize() {
        var point = positioned ? anchor : nil
        var screen = positioned ? panel.screen : nil
        if let saved = restoredAnchor {
            // Probe just inside the top edge, which can lie on a display boundary.
            screen = NSScreen.screens.first { $0.frame.contains(NSPoint(x: saved.x, y: saved.y - 1)) }
            point = screen == nil ? nil : saved
            restoredAnchor = nil
        }
        guard let target = screen ?? NSScreen.main ?? NSScreen.screens.first else { return }
        let frame = view.settings.frame(in: target.visibleFrame, anchor: point)
        panel.setFrame(frame, display: false)
        positioned = true
        view.updateHover(panel.mouseLocationOutsideOfEventStream)
        view.needsDisplay = true
    }

    func show() {
        resize()
        panel.orderFrontRegardless()
    }

    func hide() {
        if moveTimer != nil { saveWindowState() }
        panel.orderOut(nil)
        view.resetHover()
    }

    private func press(_ button: Button) {
        switch button {
        case .lock, .unlock:
            view.locked = button == .lock
            saveWindowState()
            return
        case .center:
            guard let work = panel.screen?.visibleFrame else { return }
            panel.setFrameOrigin(NSPoint(x: work.midX - panel.frame.width / 2, y: panel.frame.minY))
            view.updateHover(panel.mouseLocationOutsideOfEventStream)
            saveWindowState()
            return
        case .close:
            hide()
            closeCallback?()
            return
        case .smaller, .larger:
            let previous = anchor
            view.settings.setSize(view.settings.fontSize + (button == .larger ? 1 : -1))
            resize()
            if anchor != previous { saveWindowState() }
        case .dimmer, .darker:
            view.settings.setOpacity(view.settings.opacity.rounded() + (button == .darker ? 5 : -5))
            view.needsDisplay = true
        }
        settingsCallback?(view.settings.fontSize, Int32(view.settings.opacity.rounded()))
    }
}

private func singleLine(_ text: UnsafePointer<CChar>?) -> String {
    guard let text = text else { return "" }
    return String(cString: text).components(separatedBy: .newlines).joined(separator: " ")
}

private func strokeColor(_ r: Int32, _ g: Int32, _ b: Int32) -> NSColor {
    NSColor(srgbRed: CGFloat(UInt8(clamping: r)) / 255, green: CGFloat(UInt8(clamping: g)) / 255,
            blue: CGFloat(UInt8(clamping: b)) / 255, alpha: 1)
}

@_cdecl("SetFloatLyricLabels")
public func SetFloatLyricLabels(_ font: UnsafePointer<CChar>?, _ opacity: UnsafePointer<CChar>?) {
    // The host releases both UTF-8 buffers as soon as this call returns.
    let fontLabel = singleLine(font)
    let opacityLabel = singleLine(opacity)
    DispatchQueue.main.async {
        let view = FloatLyricManager.shared.view
        view.fontLabel = fontLabel.isEmpty ? "A" : fontLabel
        view.opacityLabel = opacityLabel.isEmpty ? "◐" : opacityLabel
        view.needsDisplay = true
    }
}

@_cdecl("ShowFloatLyric")
public func ShowFloatLyric(_ lyric: UnsafePointer<CChar>?, _ opacity: Double, _ fontsize: Int32, _ r: Int32, _ g: Int32, _ b: Int32) {
    let text = singleLine(lyric)
    DispatchQueue.main.async {
        let manager = FloatLyricManager.shared
        manager.view.lyric = text
        manager.view.settings.setOpacity(opacity)
        manager.view.settings.setSize(fontsize)
        manager.view.settings.stroke = strokeColor(r, g, b)
        manager.show()
    }
}

@_cdecl("HideFloatLyric")
public func HideFloatLyric() {
    DispatchQueue.main.async { FloatLyricManager.shared.hide() }
}

@_cdecl("UpdateLyric")
public func UpdateLyric(_ lyric: UnsafePointer<CChar>?) {
    let text = singleLine(lyric)
    DispatchQueue.main.async {
        let view = FloatLyricManager.shared.view
        view.lyric = text
        view.needsDisplay = true
    }
}

@_cdecl("UpdateOpacity")
public func UpdateOpacity(_ opacity: Double) {
    DispatchQueue.main.async {
        let view = FloatLyricManager.shared.view
        view.settings.setOpacity(opacity)
        view.needsDisplay = true
    }
}

@_cdecl("UpdateFontSize")
public func UpdateFontSize(_ fontsize: Int32) {
    DispatchQueue.main.async {
        let manager = FloatLyricManager.shared
        manager.view.settings.setSize(fontsize)
        manager.resize()
    }
}

@_cdecl("UpdateStrokeColor")
public func UpdateStrokeColor(_ r: Int32, _ g: Int32, _ b: Int32) {
    DispatchQueue.main.async {
        let view = FloatLyricManager.shared.view
        view.settings.stroke = strokeColor(r, g, b)
        view.needsDisplay = true
    }
}

@_cdecl("RegisterCloseCallback")
public func RegisterCloseCallback(_ callback: CloseCallback?) {
    DispatchQueue.main.async { FloatLyricManager.shared.closeCallback = callback }
}

@_cdecl("RegisterSettingsCallback")
public func RegisterSettingsCallback(_ callback: SettingsCallback?) {
    DispatchQueue.main.async { FloatLyricManager.shared.settingsCallback = callback }
}

@_cdecl("RegisterWindowStateCallback")
public func RegisterWindowStateCallback(_ callback: WindowStateCallback?) {
    DispatchQueue.main.async { FloatLyricManager.shared.windowStateCallback = callback }
}

@_cdecl("RestoreFloatLyricWindow")
public func RestoreFloatLyricWindow(_ locked: Int32, _ centerX: Int32, _ top: Int32) {
    let point = NSPoint(x: CGFloat(centerX), y: CGFloat(top))
    DispatchQueue.main.async { FloatLyricManager.shared.restore(locked: locked != 0, anchor: point) }
}
