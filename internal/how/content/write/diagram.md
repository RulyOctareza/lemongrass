Lemongrass draws Mermaid. A fenced code block with the language `mermaid`, in any markdown file under `biblio/` or in the project, renders as a diagram in the app's reader, its Files tab and the scratchpad editor, in the app's theme, and GitHub renders the same block. A project file ending in `.mmd` or `.mermaid` opens as a diagram on its own. Mermaid is the one diagram format: no other diagram language, no ASCII drawing and no picture of a diagram.

Draw one when a reader has to hold how parts connect, such as services and the network between them, runtimes and what crosses between them, a flow over time or the states of a lifecycle, and prose alone would leave them to build that picture in their head. A diagram sits beside the prose that explains it, never in its place.

- Pick the type by the question: `flowchart` for structure, such as components, infrastructure and dependencies, with a `subgraph` for each boundary, such as a network, a host, a cluster or a runtime; `sequenceDiagram` for a flow over time between parties; `stateDiagram-v2` for a lifecycle. Use another type only when none of these fits.
- One question per diagram, with about a dozen nodes at most. Split a larger picture into several diagrams.
- Name each node by the real name of what it stands for, such as the service, host, binary, process or module.
- Label each edge with what crosses it, such as a protocol, a port, a file or the data.
- Leave out styling: no colors, `style`, `classDef` or `%%{init}%%` directives, since the app supplies the theme. Labels hold no HTML and nodes no `click`, which the app does not run.
- Quote a label that holds brackets, parentheses or a colon: `api["api (v2)"]`.
- Check every node and edge against the code or the real setup before drawing it, since a diagram states facts the same way prose does.

Under `biblio/` the block always lives in the markdown file it explains, such as a chapter, a PRD or a recon. In the project's own files, a diagram that stands alone may go in a `.mmd` file beside the file that refers to it. A block that fails to render shows its source and the error to the human, not to you, so keep to the syntax above.
