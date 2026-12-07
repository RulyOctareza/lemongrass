# Testing a mobile flow

You drive an Android phone connected over USB with `lgrass device`, never raw `adb`. The human may be watching the same phone live in the Device pane, so everything you do on it shows there. `lgrass device list` shows the connected phones, and `--device <serial>` picks one when there are several. `lgrass device` alone prints every command.

## Run the flow

1. `lgrass device tree` lists what is on screen with each element's label, id and tap point. Tap an element by what it shows, `tap --text "<label>"` or `tap --id <id>` (a Flutter Semantics identifier), which waits for it to appear. Never tap guessed coordinates: `tap <x> <y>` is only for a point `tree` printed.
2. `type "<text>"` types into the focused field, `swipe <x1> <y1> <x2> <y2>` scrolls, and `key <name>` presses a key such as `back`, `home` or `enter`.
3. After each step, look at the screen again with `tree` or `screenshot`, and read `logs` (`--tag flutter` for a Flutter app's prints) for errors, even when the screen looks right.
4. Check the outcome the flow promises, not only that no error showed.

`lgrass device record start --out <file.mp4>` and `lgrass device record stop` record the screen.

## Language plugins

`lgrass lang` lists the plugins for language and framework tooling; use one rather than the raw tool when it covers the project. For a Flutter app, run `lgrass lang flutter` inside the project:

- `run` (with `--flavor`) builds the app and keeps it running in the background, and `status`, `reload`, `restart` and `stop` control it.
- `test` runs tests and prints JSON results, and `report` prints the last run again. Files under `integration_test/` run on the phone and record one clip per test.
- `http` lists the HTTP calls the running app made, with auth headers and cookies redacted.

An integration test run reinstalls the app and removes it from the phone when it ends, taking its data with it, so tell the human before you start one.
