# Testing a web flow

You drive the app in a browser through a web channel, every command as `lgrass rester <short-id> <command>`. Run `lgrass rester <short-id> info` first: its type must be `web`. Without a channel for the app, ask for one with `lgrass how ask request`.

## Run the flow

1. `open <path> --user <name>` as the user the flow is for. Every result starts with `as <user>`, so check who acted before you judge a result.
2. Act with the refs from the newest result: `click <ref>`, `type <ref> <text>`, `press <key>`, `wait --text <text>`. `snapshot` prints the whole page when you need it.
3. After each step that should change something, read what the result says it caused: `network --failed` for failed requests and `console --errors` for errors, even when the page looks right. `network <request-id>` shows one request's headers and bodies.
4. Check the outcome the flow promises, not only that no error showed: the text on the page, the URL, the state after `reload`.
5. `screenshot --out <file>` keeps a state the human should see. It is refused while a password field shows.

The human can click and type in the watch tab too. A result that says `human input since your last call` means the page may have changed without you.

`record start --out <file.mp4>` and `record stop` record the page. A recording stops on its own after 30 minutes, and the file is still saved and reported by `record stop`. `record start` opens the page in the app's web tab, because only a shown page can be recorded. While the tab does not show it, or a password field shows, the clip holds its last frame, and `record stop` says for how long.
