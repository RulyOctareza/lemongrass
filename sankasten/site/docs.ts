// SPDX-License-Identifier: Apache-2.0
// Copyright (C) 2026 The Sankasten Authors

// The reference text for every component: what it is for, its props, events, slots and what
// falls through. Kept beside the live demos in the sections, and updated with a component's API.

export interface PropDoc {
  name: string
  type: string
  default?: string
  doc: string
}

export interface ComponentDoc {
  name: string
  summary: string
  props: PropDoc[]
  events?: PropDoc[]
  slots?: PropDoc[]
  notes?: string[]
}

const rowSize: PropDoc = {
  name: 'size',
  type: "'xs' | 'sm' | 'md'",
  default: "'md'",
  doc: 'Control height from --control-h-*. sm for dense surfaces; xs only for an action inside a list, tree or menu row.'
}

const size: PropDoc = {
  name: 'size',
  type: "'sm' | 'md'",
  default: "'md'",
  doc: 'Control height from --control-h-sm or --control-h-md. sm for dense surfaces.'
}

const tip: PropDoc = {
  name: 'title',
  type: 'string',
  doc: 'The tooltip, drawn by AppTooltipHost from data-tip; never a native title.'
}

export const DOCS: Record<string, ComponentDoc> = {
  AppButton: {
    name: 'AppButton',
    summary:
      'Every text button. A native button: type, disabled and listeners fall through, and with no type it still submits a form.',
    props: [
      {
        name: 'variant',
        type: "'ghost' | 'primary' | 'danger' | 'text'",
        default: "'ghost'",
        doc: 'primary for the one or two main actions of a surface, ghost for the rest, danger for a destructive action, text for a frameless secondary action in a toolbar or row.'
      },
      rowSize,
      {
        name: 'tone',
        type: "'neutral' | 'accent' | 'info' | 'success' | 'danger'",
        default: "'neutral'",
        doc: 'Colors the label of a ghost or text button and keeps it on hover.'
      },
      {
        name: 'pressed',
        type: 'boolean',
        doc: 'A toggle that is on: aria-pressed and an amber-muted fill. Leave undefined on a plain action.'
      },
      {
        name: 'busy',
        type: 'boolean',
        default: 'false',
        doc: "Work it started is running: a spinner takes the label's place at full opacity, the button keeps its size, and clicks are ignored. Leave disabled off while busy."
      },
      tip
    ],
    slots: [{ name: 'default', type: '', doc: 'The label.' }],
    notes: ['Exposes focus(). Layout tweaks go in a call-site class, never its height or padding.']
  },
  AppIconButton: {
    name: 'AppIconButton',
    summary:
      'A square button holding only a glyph, for navigation, toggles and row actions. The label is required: it is the tooltip and the aria-label.',
    props: [
      {
        name: 'icon',
        type: 'AppIconName',
        doc: 'An app-wide glyph. Without it the default slot draws the glyph.'
      },
      {
        name: 'label',
        type: 'string',
        doc: 'Required. The tooltip and aria-label. A title from the caller wins as the tooltip, for a disabled reason.'
      },
      rowSize,
      {
        name: 'variant',
        type: "'bare' | 'ghost' | 'tinted'",
        default: "'bare'",
        doc: 'bare for toolbars and rows, ghost adds a border, tinted fills in the tone.'
      },
      {
        name: 'tone',
        type: "'neutral' | 'accent' | 'info' | 'success' | 'danger'",
        default: "'neutral'",
        doc: 'On bare it colors the glyph on hover only (a window close is danger); on ghost and tinted always.'
      },
      {
        name: 'pressed',
        type: 'boolean',
        doc: 'A toggle that is on: aria-pressed, amber-muted fill and amber glyph.'
      },
      {
        name: 'busy',
        type: 'boolean',
        default: 'false',
        doc: 'The glyph becomes a spinner at full opacity and clicks are ignored.'
      },
      {
        name: 'confirm',
        type: 'boolean',
        default: 'false',
        doc: 'Click-again confirm through AppConfirmButton: the first click fills the button over a one second wait, the next click emits confirm.'
      },
      {
        name: 'confirmLabel',
        type: 'string',
        default: "'Click again to confirm'",
        doc: 'The callout prompt and aria-label while armed. The native tooltip is hidden while confirming.'
      },
      {
        name: 'dot',
        type: "'accent' | 'info' | 'success' | 'danger'",
        doc: 'A 5px status dot on the glyph’s top right corner, for a status on a small glyph where a count would cover it.'
      },
      {
        ...tip,
        doc: 'The tooltip when it should say more than the label, such as a disabled reason; label when absent.'
      }
    ],
    events: [
      { name: 'click', type: 'MouseEvent', doc: 'Not emitted while busy or with confirm.' },
      { name: 'confirm', type: '', doc: 'The armed second click.' }
    ],
    slots: [
      {
        name: 'default',
        type: '',
        doc: 'Any glyph: an icon component or a short text such as B or H1. Any svg is drawn at the size glyph height.'
      },
      {
        name: 'trailing',
        type: '',
        doc: 'A small mark after the glyph, such as a direction arrow; any svg is drawn 4px under the glyph height, centered on it.'
      },
      {
        name: 'badge',
        type: '',
        doc: 'Pinned to the top right and not clipped, for an AppBadge count.'
      }
    ],
    notes: ['disabled and other attributes fall through to the native button. Exposes focus().']
  },
  AppConfirmButton: {
    name: 'AppConfirmButton',
    summary:
      'A destructive or committing action that confirms in place: the first click fills the button with its tone over a one second wait, then a callout says to click again and the next click runs it. A click during the wait shakes the button and explains the pattern in the callout. Sites never word the prompt themselves.',
    props: [
      {
        name: 'variant',
        type: "'ghost' | 'primary' | 'danger'",
        doc: 'Renders through AppButton; without it the root is a bare button the caller styles.'
      },
      {
        name: 'tone',
        type: "'error' | 'jade'",
        default: "'error'",
        doc: 'error for a destructive action, jade for a go action.'
      },
      {
        name: 'confirmLabel',
        type: 'string',
        default: "'Click again to confirm'",
        doc: 'The callout prompt and aria-label while armed. The native tooltip is hidden while confirming. Start it with "Click again".'
      },
      { ...rowSize, doc: 'Passed to AppButton when a variant is set.' },
      {
        ...tip,
        doc: 'The tooltip while idle; dropped once the confirm starts, since the callout takes over.'
      }
    ],
    events: [{ name: 'confirm', type: '', doc: 'The armed click.' }],
    slots: [
      {
        name: 'default',
        type: '{ state, armed }',
        doc: 'The label. Keep it the same in every state; the callout carries the prompt.'
      }
    ]
  },
  AppTab: {
    name: 'AppTab',
    summary:
      'A small tab in a strip of open items, such as files in an editor. The caller lays tabs out in a row with role="tablist"; the active one is underlined in amber.',
    props: [
      { name: 'label', type: 'string', doc: 'The shown text, ellipsized past 200px.' },
      {
        name: 'title',
        type: 'string',
        doc: 'The tooltip, such as a full path; label when absent.'
      },
      {
        name: 'active',
        type: 'boolean',
        default: 'false',
        doc: 'The shown item; sets aria-selected.'
      },
      {
        name: 'dirty',
        type: 'boolean',
        default: 'false',
        doc: 'Unsaved work: the close mark is a dot and confirms in place.'
      },
      {
        name: 'closeLabel',
        type: 'string',
        doc: 'Required. The close mark\'s name, such as "Close notes.txt".'
      },
      {
        name: 'confirmLabel',
        type: 'string',
        default: "'Click again to close without saving'",
        doc: 'The callout prompt of an armed dirty close.'
      }
    ],
    events: [
      { name: 'select', type: '', doc: 'Click, or Enter or Space on the focused tab.' },
      { name: 'close', type: '', doc: 'The close mark, after the confirm when dirty.' }
    ],
    slots: [{ name: 'icon', type: '', doc: 'A glyph before the label.' }],
    notes: [
      'Lay the strip out with the global sk-scroll-slim class and the v-wheel-scroll-x directive (exported as vWheelScrollX): the strip gets the slim scrollbar, and a mouse wheel over it scrolls the tabs sideways while they overflow.'
    ]
  },
  AppTabClose: {
    name: 'AppTabClose',
    summary:
      "A tab's close mark: a bare x, or while dirty a dot that turns into the x on hover and confirms in place through AppConfirmButton. Its click never reaches the tab.",
    props: [
      {
        name: 'label',
        type: 'string',
        doc: 'Required. Tooltip and aria-label, such as "Close notes.txt".'
      },
      { name: 'dirty', type: 'boolean', default: 'false', doc: 'Unsaved work behind the tab.' },
      {
        name: 'confirmLabel',
        type: 'string',
        default: "'Click again to close without saving'",
        doc: 'The callout prompt and aria-label while armed.'
      },
      { ...size, doc: '18px (sm) in a strip of small tabs, 22px (md) in a tab bar.' }
    ],
    events: [{ name: 'close', type: '', doc: 'A clean click, or the armed click when dirty.' }]
  },
  AppTabAction: {
    name: 'AppTabAction',
    summary:
      "A glyph button inside a tab, such as a shortcut to a view the tab's work owns. The glyph takes the tab's text color and only its own 13px of the row; the hover fill reaches past it. Its click never reaches the tab.",
    props: [
      {
        name: 'label',
        type: 'string',
        doc: 'Required. Tooltip and aria-label, naming what a click does.'
      }
    ],
    events: [{ name: 'click', type: 'MouseEvent', doc: 'A click, kept from the tab.' }]
  },
  AppEdgeTab: {
    name: 'AppEdgeTab',
    summary:
      'A tab sticking out from the edge of a panel, such as a minimized view parked on a side panel. Solid raised fill, since it can lie over text; the caller places it against the edge.',
    props: [
      {
        name: 'label',
        type: 'string',
        doc: 'Required. What a click does, such as "Show editor, 2 files open"; tooltip and aria-label.'
      },
      {
        name: 'side',
        type: "'left' | 'right'",
        default: "'left'",
        doc: 'The way it sticks out; the other side is flat and open where it meets the panel.'
      },
      { name: 'count', type: 'number', doc: 'A number after the icon, such as open items.' },
      {
        name: 'dot',
        type: 'boolean',
        default: 'false',
        doc: 'An amber dot for unsaved or pending work.'
      }
    ],
    slots: [{ name: 'icon', type: '', doc: 'The glyph of what is parked.' }],
    notes: ['click and other attributes fall through to the native button.']
  },
  AppSplitButton: {
    name: 'AppSplitButton',
    summary:
      'A main action with its alternatives behind a chevron, two AppButtons sharing one pill.',
    props: [
      { name: 'items', type: 'MenuItem[]', doc: 'The menu behind the chevron.' },
      {
        name: 'variant',
        type: "'ghost' | 'primary' | 'danger'",
        default: "'ghost'",
        doc: 'Both parts.'
      },
      size,
      { name: 'disabled', type: 'boolean', default: 'false', doc: 'Both parts.' },
      {
        name: 'menuLabel',
        type: 'string',
        default: "'More actions'",
        doc: 'Tooltip and aria-label of the chevron.'
      },
      { ...tip, doc: 'The main part’s tooltip; the chevron’s is menuLabel.' }
    ],
    events: [
      { name: 'click', type: 'MouseEvent', doc: 'The main part.' },
      { name: 'select', type: 'string', doc: 'A menu item key.' },
      { name: 'menu', type: '', doc: 'The menu opened.' }
    ]
  },
  AppMenuButton: {
    name: 'AppMenuButton',
    summary: 'A bare icon that opens a menu of rarer actions, square at the control height.',
    props: [
      { name: 'items', type: 'MenuItem[]', doc: 'The menu.' },
      { name: 'label', type: 'string', doc: 'Tooltip and aria-label.' },
      size,
      { name: 'disabled', type: 'boolean', default: 'false', doc: '' }
    ],
    events: [{ name: 'select', type: 'string', doc: 'A menu item key.' }],
    slots: [{ name: 'default', type: '', doc: 'The glyph.' }]
  },
  AppContextMenu: {
    name: 'AppContextMenu',
    summary:
      'The popup menu, placed from its measured size inside the window. At the pointer with x and y, or beside a control with anchor.',
    props: [
      {
        name: 'items',
        type: 'MenuItem[]',
        doc: '{ key, label, disabled?, title?, confirm?, icon? }. A confirm item is a click-again confirm; icon is stroke path data in a 14 by 14 box.'
      },
      { name: 'x, y', type: 'number', doc: 'Pointer position for a right-click menu.' },
      {
        name: 'anchor',
        type: 'MenuAnchor',
        doc: 'A control’s edges, so a flipped menu still lines up with it.'
      }
    ],
    events: [
      { name: 'select', type: 'string', doc: '' },
      { name: 'close', type: '', doc: 'Outside press or Escape.' }
    ]
  },
  AppInput: {
    name: 'AppInput',
    summary:
      'Every single-line text input. class and style land on the wrapper and set layout; every other attribute and listener lands on the input.',
    props: [
      { name: 'v-model', type: 'string | number', doc: 'With the .number and .trim modifiers.' },
      size,
      { name: 'mono', type: 'boolean', default: 'false', doc: 'Monospace value.' },
      {
        name: 'icon',
        type: "'search'",
        doc: 'A leading search glyph inside the frame, for a filter box.'
      },
      tip
    ],
    notes: [
      'type="number" draws its own step buttons. Exposes focus(), select() and el; type a template ref as AppInputHandle.'
    ]
  },
  AppTextarea: {
    name: 'AppTextarea',
    summary:
      'Multi-line text. The textarea is the root, so attributes and a layout class fall through. Multi-line, so not on the height scale.',
    props: [
      { name: 'v-model', type: 'string', doc: '' },
      {
        name: 'size',
        type: "'sm' | 'md'",
        default: "'md'",
        doc: 'Text size: --text-xs or --text-sm.'
      },
      { name: 'resize', type: "'vertical' | 'none'", default: "'vertical'", doc: '' },
      { name: 'mono', type: 'boolean', default: 'false', doc: '' },
      {
        name: 'bare',
        type: 'boolean',
        default: 'false',
        doc: 'No border, radius or fill, for a textarea that is the whole surface of a bordered card.'
      }
    ]
  },
  AppSwitcher: {
    name: 'AppSwitcher',
    summary: 'The single-choice dropdown: a plain trigger for headers or framed for forms.',
    props: [
      {
        name: 'items',
        type: '{ id, label, title?, search?, disabled?, hint?, group? }[]',
        doc: 'disabled is the reason an item cannot be picked; group shows a heading above each run.'
      },
      { name: 'activeId', type: 'string | null', doc: '' },
      { name: 'placeholder', type: 'string', doc: 'Shown with no active item.' },
      { name: 'emptyText', type: 'string', doc: 'Shown with no items.' },
      { name: 'framed', type: 'boolean', default: 'false', doc: 'Reads as a field, for forms.' },
      size,
      {
        name: 'searchable',
        type: 'boolean',
        default: 'false',
        doc: 'A filter box at the top of the panel.'
      },
      { name: 'label', type: 'string', doc: 'Fixed trigger text instead of the active label.' },
      { name: 'addLabel', type: 'string', doc: 'An add row at the end of the list.' },
      { name: 'disabled', type: 'boolean', default: 'false', doc: '' },
      { name: 'above', type: 'boolean', doc: 'Prefer opening above.' },
      { ...tip, doc: 'The trigger’s tooltip, such as the full value behind a short label.' }
    ],
    events: [
      { name: 'select', type: 'string', doc: 'The picked id.' },
      { name: 'add', type: '', doc: 'The add row.' },
      {
        name: 'point',
        type: 'string | null',
        doc: 'The id of the row under the pointer or keyboard focus, null when it leaves or the list closes.'
      }
    ]
  },
  AppMultiPicker: {
    name: 'AppMultiPicker',
    summary:
      'The multi-choice dropdown. Its panel opens in the form’s flow, with a filter box and grouped checkboxes.',
    props: [
      { name: 'groups', type: 'PickerGroup[]', doc: '{ label?, items: { value, label }[] }' },
      { name: 'v-model', type: 'string[]', doc: '' },
      { name: 'summary', type: 'string', doc: 'Trigger text, such as "3 tables".' },
      size,
      { name: 'filterPlaceholder', type: 'string', default: "'Filter...'", doc: '' },
      { name: 'disabled', type: 'boolean', default: 'false', doc: '' }
    ]
  },
  AppSegmented: {
    name: 'AppSegmented',
    summary: 'Picks one of a few modes. Name the group with aria-label on the component.',
    props: [
      { name: 'options', type: '{ value, label }[]', doc: '' },
      { name: 'v-model', type: 'string | number', doc: '' },
      size,
      {
        name: 'block',
        type: 'boolean',
        default: 'false',
        doc: 'Full width of its container with equal segments, for a switch that heads a panel.'
      }
    ]
  },
  AppCheckbox: {
    name: 'AppCheckbox',
    summary: 'A checkbox with its label. At least the control height; a long label may wrap.',
    props: [
      { name: 'checked', type: 'boolean', doc: 'Toggle it in your @click.' },
      {
        name: 'indeterminate',
        type: 'boolean',
        default: 'false',
        doc: 'The partly checked state of a select-all box; wins over checked.'
      },
      size,
      tip
    ]
  },
  AppPad: {
    name: 'AppPad',
    summary:
      'A square choice in a grid: a large glyph, a label and one line of detail, such as an agent in a picker or a tool with its status.',
    props: [
      { name: 'label', type: 'string', doc: 'Required.' },
      { name: 'detail', type: 'string', doc: 'One line under the label, ellipsized.' },
      {
        name: 'mono',
        type: 'boolean',
        default: 'false',
        doc: 'The detail in the mono face, for a command.'
      },
      {
        name: 'tone',
        type: "'neutral' | 'accent' | 'success' | 'danger'",
        default: "'neutral'",
        doc: 'Colors the detail, for a status that is on or needs the user.'
      },
      { name: 'selected', type: 'boolean', default: 'false', doc: 'Amber border and fill.' },
      {
        name: 'size',
        type: "'sm' | 'md'",
        default: "'md'",
        doc: 'md is a square tile with a 24px glyph; sm a compact row with a 16px glyph beside the label and detail, for a grid that keeps growing.'
      },
      tip
    ],
    slots: [
      { name: 'icon', type: '', doc: 'The glyph, any svg drawn 24px high, 16px at sm.' },
      {
        name: 'corner',
        type: '',
        doc: 'A control at the top right, such as a pin toggle. It is not nested in the pad’s button, so its clicks do not reach the pad.'
      }
    ]
  },
  AppNavItem: {
    name: 'AppNavItem',
    summary:
      'A sidebar entry: a full-width button that opens a view, a panel or a fold. No fill at rest, the raised fill on hover, amber when active.',
    props: [
      { name: 'label', type: 'string', doc: 'Or the default slot.' },
      {
        name: 'state',
        type: 'string',
        doc: 'Secondary text after the label; takes the free width and ellipsizes.'
      },
      {
        name: 'active',
        type: 'boolean',
        default: 'false',
        doc: 'The view it opens is showing, or the thing is on: amber-muted.'
      },
      {
        name: 'tone',
        type: "'neutral' | 'danger'",
        default: "'neutral'",
        doc: 'danger for an entry that needs attention now; wins over active.'
      },
      { name: 'count', type: 'number', doc: 'An amber pill, hidden at 0.' },
      { name: 'countTitle', type: 'string', doc: 'Tooltip of the count.' },
      {
        name: 'alert',
        type: 'string',
        doc: 'A red "!" pill after the count; the text is its tooltip and accessible name.'
      },
      {
        name: 'dot',
        type: 'string',
        doc: 'A small amber dot for something new and not urgent, such as an available update; the text is its tooltip and accessible name.'
      },
      {
        name: 'expanded',
        type: 'boolean',
        doc: 'For an entry that folds a section: trailing chevron and aria-expanded.'
      },
      size,
      tip
    ],
    slots: [
      { name: 'icon', type: '', doc: 'The leading glyph, drawn 13px tall.' },
      {
        name: 'trailing',
        type: '',
        doc: 'After the state, before the count, such as a status dot.'
      }
    ]
  },
  AppNavGroup: {
    name: 'AppNavGroup',
    summary:
      'A parent AppNavItem with its children indented under it and joined by tree guides: a line from under the parent icon to the last child, an elbow into each child, a rounded corner on the last.',
    props: [
      {
        name: 'size',
        type: "'sm' | 'md'",
        default: "'md'",
        doc: 'Match the items’ size; it places the line under the parent’s icon.'
      }
    ],
    slots: [
      { name: 'parent', type: '', doc: 'The parent AppNavItem.' },
      { name: 'default', type: '', doc: 'The child AppNavItems, any number.' }
    ],
    notes: [
      'The group owns the gap between parent and children so the line meets the parent. The elbow into an active child is drawn strong.'
    ]
  },
  AppDisclosure: {
    name: 'AppDisclosure',
    summary:
      'The header of a foldable group. A row heading, so its height comes from its text, not the control scale.',
    props: [
      {
        name: 'v-model:open',
        type: 'boolean',
        default: 'false',
        doc: 'Sets aria-expanded and turns the chevron.'
      },
      { name: 'label', type: 'string', doc: 'Or the default slot.' },
      { name: 'count', type: 'number', doc: '' },
      {
        name: 'countLook',
        type: "'text' | 'pill'",
        default: "'text'",
        doc: 'A muted number or an AppBadge.'
      },
      { name: 'countTone', type: 'AppBadge tone', default: "'info'", doc: 'For the pill.' },
      {
        name: 'block',
        type: 'boolean',
        default: 'false',
        doc: 'Full width with padding, for a group head in a list.'
      }
    ]
  },
  AppChip: {
    name: 'AppChip',
    summary:
      'A value in a pill. A value, not a control, so it has one 20px height. Set chips in a wrapping flex row.',
    props: [
      {
        name: 'tone',
        type: "'default' | 'quiet' | 'accent' | 'info' | 'success' | 'danger'",
        default: "'default'",
        doc: 'quiet for read-only values and global entries; a tone for a checked state.'
      },
      { name: 'mono', type: 'boolean', default: 'false', doc: '' },
      { name: 'struck', type: 'boolean', default: 'false', doc: 'Listed but switched off.' },
      { name: 'tag', type: 'string', doc: 'Muted text after the value.' },
      { name: 'actionLabel', type: 'string', doc: 'An amber inline action; emits action.' },
      {
        name: 'removable',
        type: 'boolean',
        default: 'false',
        doc: 'The remove glyph; emits remove.'
      },
      {
        name: 'removeLabel',
        type: 'string',
        default: "'Remove'",
        doc: 'Tooltip and aria-label of the remove glyph.'
      },
      tip
    ],
    events: [
      { name: 'remove', type: '', doc: '' },
      { name: 'action', type: '', doc: '' }
    ],
    notes: [
      'Attributes fall through to the root, so a chip can take tabindex and hang an AppInfoPopover.'
    ]
  },
  AppBadge: {
    name: 'AppBadge',
    summary: 'A count or short tag in a pill. The caller decides when to show it.',
    props: [
      {
        name: 'tone',
        type: "'accent' | 'info' | 'success' | 'danger' | 'neutral'",
        default: "'accent'",
        doc: ''
      },
      { name: 'size', type: "'sm' | 'md'", default: "'md'", doc: '16px or 18px tall.' },
      tip
    ]
  },
  AppEmptyState: {
    name: 'AppEmptyState',
    summary: 'Every empty, loading and no-match message.',
    props: [
      {
        name: 'layout',
        type: "'inline' | 'fill'",
        default: "'inline'",
        doc: 'inline stands in a list’s place as a dashed card; fill centers itself in a view whose whole content is missing.'
      },
      { name: 'title', type: 'string', doc: 'Or the default slot.' },
      { name: 'detail', type: 'string', doc: 'Or the detail slot. A second sentence goes here.' },
      {
        name: 'loading',
        type: 'boolean',
        default: 'false',
        doc: 'A spinner before the title, role status.'
      },
      { name: 'icon', type: 'IconShape[]', doc: 'Above the title, fill only.' },
      { name: 'size', type: "'sm' | 'md'", default: "'md'", doc: 'sm tightens it for sidebars.' }
    ],
    slots: [{ name: 'action', type: '', doc: 'A button under the text.' }]
  },
  AppBanner: {
    name: 'AppBanner',
    summary:
      'A framed message inside a surface that asks the reader to know or do something. Not for status or an empty view.',
    props: [
      {
        name: 'tone',
        type: "'warning' | 'info' | 'danger'",
        default: "'warning'",
        doc: 'Fill, border and icon color. danger is announced as an alert.'
      },
      { name: 'title', type: 'string', doc: 'Or the title slot. One short line.' }
    ],
    slots: [
      {
        name: 'default',
        type: '',
        doc: 'The detail under the title, smaller and secondary. Without a title it is the message, at full size.'
      },
      { name: 'actions', type: '', doc: 'Buttons on the right, centered on the banner.' }
    ]
  },
  AppProgressLine: {
    name: 'AppProgressLine',
    summary:
      'A 3px progress line. Without a value it is indeterminate, for work of unknown length.',
    props: [
      { name: 'label', type: 'string', doc: 'Required, the progressbar name.' },
      { name: 'tone', type: "'jade' | 'amber'", default: "'jade'", doc: '' },
      {
        name: 'value',
        type: 'number | null',
        default: 'null',
        doc: '0 to 1 fills to that fraction.'
      }
    ],
    notes: [
      'Pair it with text that changes, such as an elapsed counter.',
      'Give the block the running work belongs to the global sk-running class: its border breathes in jade, still under reduced motion.'
    ]
  },
  AppInfoPopover: {
    name: 'AppInfoPopover',
    summary:
      'The hint card shown while its anchor is hovered or focused, in body so a modal never crops it.',
    props: [
      {
        name: 'anchor',
        type: 'HTMLElement | null',
        doc: 'Set on mouseenter or focus, clear on mouseleave or blur.'
      },
      { name: 'id', type: 'string', doc: 'Point the anchor’s aria-describedby at it.' },
      {
        name: 'interactive',
        type: 'boolean',
        default: 'false',
        doc: 'For a card opened by a press on its anchor that holds a button: presses land on the card.'
      }
    ],
    events: [
      {
        name: 'close',
        type: '',
        doc: 'Interactive only: a press outside the card and its anchor, or Escape. Clear anchor.'
      }
    ]
  },
  AppBalloon: {
    name: 'AppBalloon',
    summary:
      'A short notice that pops up beside its anchor unasked, with a tail pointing at it, and stays until a press on it.',
    props: [
      {
        name: 'anchor',
        type: 'HTMLElement | null',
        doc: 'Set to show the balloon, clear on dismiss. It hides while the anchor is hidden.'
      },
      { name: 'tone', type: "'warning' | 'danger'", default: "'warning'", doc: '' }
    ],
    events: [{ name: 'dismiss', type: '', doc: 'A press on the balloon. Clear anchor.' }],
    notes: [
      'A press never moves focus, so a terminal under it keeps its keyboard.',
      'Keep it to one or two short sentences and leave the details to the element it points at.'
    ]
  },
  AppModal: {
    name: 'AppModal',
    summary:
      'A dialog over an overlay, never taller than the window: the title and footer stay put and the body scrolls. Escape and an overlay click emit close.',
    props: [
      { name: 'title', type: 'string', doc: '' },
      { name: 'size', type: "'sm' | 'md' | 'lg'", default: "'sm'", doc: 'Dialog width.' },
      {
        name: 'scope',
        type: "'container' | 'app'",
        default: "'container'",
        doc: 'Covers the nearest positioned container or the whole window.'
      },
      { name: 'flush', type: 'boolean', default: 'false', doc: 'No body padding.' },
      { name: 'label', type: 'string', doc: 'aria-label when there is no title.' }
    ],
    events: [{ name: 'close', type: '', doc: '' }],
    slots: [
      { name: 'default', type: '', doc: 'The body.' },
      { name: 'footer', type: '', doc: 'Actions, md buttons.' }
    ]
  },
  AppModalActions: {
    name: 'AppModalActions',
    summary:
      'Actions written inside a component in the modal body, shown in the modal footer so they stay visible while the body scrolls. Outside a modal they render in place, right aligned.',
    props: [],
    slots: [{ name: 'default', type: '', doc: 'md buttons.' }],
    notes: [
      'Use it when the buttons belong to a child component with its own state; a modal that owns its buttons uses the footer slot.',
      'Teleported content ignores a v-show on its parent: drop it with v-if when the part holding it is hidden.'
    ]
  },
  AppIcon: {
    name: 'AppIcon',
    summary: 'The app-wide glyphs: a glyph that means the same on any screen belongs here.',
    props: [
      { name: 'name', type: 'AppIconName', doc: '' },
      { name: 'size', type: 'number', default: '13', doc: 'Rendered height in px.' }
    ]
  },
  IconFrame: {
    name: 'IconFrame',
    summary:
      'The svg every icon component draws into, so size, stroke and accessibility are set one way.',
    props: [
      { name: 'size', type: 'number', doc: 'Rendered height; the width follows the box aspect.' },
      { name: 'box', type: 'number | [w, h]', default: '14', doc: 'The viewBox.' },
      {
        name: 'strokeWidth',
        type: 'number | null',
        default: '1.2',
        doc: 'null draws a filled glyph.'
      },
      { name: 'fill', type: 'string', default: "'none'", doc: '' }
    ]
  }
}
