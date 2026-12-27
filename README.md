# Float Lyric

Desktop lyric overlay for [netPlayer Next](https://github.com/Zhoucheng133/netPlayer-Next).

Hover to show the toolbar above the lyrics. The first control adjusts font size from 12 to 120 in
steps of 1. The second adjusts background opacity from 0% to 100% in steps of 5
percentage points.
Drag anywhere outside the buttons. Both platforms use a minimum alpha of 1/255
to keep empty areas interactive. The toolbar and unlock button fade in and out
over 180 ms, reversing from their current opacity if the pointer changes direction.
The toolbar background reaches 68% opacity.
The inward arrows center the overlay horizontally in the current work area.
Locking disables dragging and hides all controls except the unlock button on
hover. The host saves the lock and position between launches.

The overlay uses logical units. Width is `max(352, 20 × fontSize + 48)` and height
is `2 × fontSize + 60`, including 56 units for the toolbar. Resizing keeps the
top center fixed where possible and fits the window to the current work area.
Changing the text alone leaves the frame unchanged.

## Build

In the netPlayer Next checkout, run `./build-lib.sh` on macOS or
`.\build-lib.cmd` on Windows from the parent project root before building Flutter.
The manual commands below run from this submodule's root.
The host supplies initial values through `ShowFloatLyric` and saves
toolbar changes through `RegisterSettingsCallback`. The callback takes two signed
32-bit integers, font size followed by background opacity in percent. Keep the
callback alive while registered. Programmatic updates do not echo the callback.

Call `SetFloatLyricLabels(const char *fontSize, const char *opacity)` before showing
the overlay and on language changes. Pass translated, null-terminated UTF-8 labels.
Both libraries copy the strings before returning. Empty labels fall back to
**A** and **◐**. Updating labels preserves window geometry and settings.

Register a `void(int32_t locked, int32_t centerX, int32_t top)` callback using
`RegisterWindowStateCallback`. Save the three values together and pass them to
`RestoreFloatLyricWindow` before the first `ShowFloatLyric` on the next launch.
Skip restoration when no saved state exists. The anchor is the top center in
native desktop coordinates (AppKit points or Windows pixels). Negative values
are valid on secondary displays. The native window fits the restored frame to
the available work area.

### macOS (Apple Silicon)

```bash
(cd ../macos && xcrun swiftc -target arm64-apple-macosx12.0 -emit-library \
  -o libFloatLyric.dylib ../float_lyric/macos/main.swift)
```

### Windows (PowerShell, Go with cgo and a C compiler)

```powershell
Set-Location windows
go build -buildmode=c-shared -ldflags="-s -w" -o build/libFloatLyric.dll .
Copy-Item build/libFloatLyric.dll ../../windows/libFloatLyric.dll
```

For the standalone Flutter demo, copy the library into `flutter_test/macos` or
`flutter_test/windows` instead.

## Tests

From the submodule root, run the layout and pixel tests on any Go host with
`cd windows && go test ./...`. The macOS smoke test briefly displays a test panel
and checks resizing, redraws, transparent hit testing and callbacks.

```bash
xcrun swiftc -parse-as-library macos/main.swift macos/tests/Smoke.swift -o /tmp/float-lyric-smoke
/tmp/float-lyric-smoke
```

On Windows, check dragging across monitors with different scaling, including a
blank line at 0% opacity. At 50%, rapidly alternate short and long lines over a
light desktop and a dark desktop to check for flashes and edge artifacts.
