---
sidebar_position: 3
---

# Keyboard Shortcuts

Complete reference for all keyboard shortcuts in mahpastes. Press <span className="keyboard-key">?</span> at any time to open the built-in shortcut cheatsheet.

![Keyboard shortcuts cheatsheet](/img/screenshots/shortcuts-cheatsheet.png)

## macOS Menu Bar

On macOS the menu bar mirrors the most common actions: **File** (Import Files with <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">O</span>, Import Folder with <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">Shift</span> + <span className="keyboard-key">O</span>, Settings with <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">,</span>), **View** (Archive, Folder Mode, Watch Folders, Serve, Share, Plugins, REST API, Maintenance) and **Help** (Keyboard Shortcuts, Documentation). A menu item runs the same action as its keyboard shortcut, and works from every view: from the Watch, Serve or Share view, Import Files, Import Folder, Archive and Folder Mode return to the clip gallery first, and **Watch Folders** and **Serve** switch to that view (or back to the gallery when it is already showing). An open menu drawer is closed first. Nothing happens while a dialog, the lightbox, the editor, the comparison view or the import wizard is in front. Windows and Linux have no menu bar and keep the shortcuts below.

## System

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">?</span> | Show keyboard shortcut cheatsheet |
| <span className="keyboard-key">Esc</span> | Close current modal, drawer, or cheatsheet |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">V</span> | Paste from system clipboard |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">C</span> | Copy (context-dependent, see below) |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">Q</span> | Quit mahpastes (desktop app; asks first when the editor has unsaved changes) |

### Cmd+C Behavior

<span className="keyboard-key">Cmd</span> + <span className="keyboard-key">C</span> is context-dependent:

| Context | Action |
|---------|--------|
| Lightbox open | Copies clip contents (raw image or text) to clipboard |
| Clips selected in gallery | Copies selected clips as files to system clipboard |
| Text selected / input focused | Standard browser copy (not intercepted) |

## Navigation

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">/</span> | Focus search |
| <span className="keyboard-key">A</span> | Toggle archive view |
| <span className="keyboard-key">F</span> | Toggle folder mode |
| <span className="keyboard-key">W</span> | Open watch folders |
| <span className="keyboard-key">,</span> | Open settings |
| <span className="keyboard-key">P</span> | Open plugins |
| <span className="keyboard-key">M</span> | Open menu drawer |
| <span className="keyboard-key">S</span> | Open Serve View |

## Gallery

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">N</span> | Upload / add clip |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">A</span> | Select all |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">Shift</span> + <span className="keyboard-key">Delete</span> | Clear temp files |
| <span className="keyboard-key">↑</span> <span className="keyboard-key">↓</span> <span className="keyboard-key">←</span> <span className="keyboard-key">→</span> | Navigate gallery grid |

## Clip Actions

When a clip card has keyboard focus:

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">Enter</span> | Open in lightbox |
| <span className="keyboard-key">C</span> | Copy clip as file |
| Shift+C | [Copy As…](../features/clipboard-management.md#paste-as) on desktop |
| <span className="keyboard-key">D</span> | Delete clip |
| <span className="keyboard-key">E</span> | Archive / unarchive |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">D</span> | Download clip |
| <span className="keyboard-key">T</span> | Tag clip |
| <span className="keyboard-key">Space</span> | Select / deselect |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">Enter</span> | Open context menu |

## Bulk Actions

When clips are selected:

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">Esc</span> | Clear selection |
| <span className="keyboard-key">C</span> | Copy selected as files |
| Shift+C | Copy As… in selection order when no card has focus (desktop) |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">C</span> | Copy selected as files |
| <span className="keyboard-key">D</span> | Delete selected |
| <span className="keyboard-key">E</span> | Archive selected |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">D</span> | Download selected |
| <span className="keyboard-key">T</span> | Tag selected |
| <span className="keyboard-key">X</span> | Set expiration |

## Lightbox

When viewing a clip in the lightbox:

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">←</span> | Previous image |
| <span className="keyboard-key">→</span> | Next image |
| <span className="keyboard-key">+</span> | Zoom in |
| <span className="keyboard-key">-</span> | Zoom out |
| <span className="keyboard-key">E</span> | Open editor |
| <span className="keyboard-key">D</span> | Delete the clip on screen (asks first; the viewer stays open and moves to the next clip) |
| <span className="keyboard-key">A</span> | Archive or restore the clip on screen and move to the next |
| <span className="keyboard-key">T</span> | Edit tags |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">Enter</span> | Open the Actions menu |
| <span className="keyboard-key">Space</span> | Play or pause a video |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">C</span> | Copy clip contents |
| <span className="keyboard-key">Esc</span> | Close open menu first, then close lightbox |
| <span className="keyboard-key">Tab</span> / <span className="keyboard-key">Shift</span> + <span className="keyboard-key">Tab</span> | Cycle focus within lightbox buttons (focus trap) |

### Lightbox Menus (File/Plugin)

When a dropdown menu is open inside the lightbox:

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">↓</span> / <span className="keyboard-key">↑</span> | Navigate menu items |
| <span className="keyboard-key">Esc</span> | Close menu |
| <span className="keyboard-key">Tab</span> | Close menu |

## Comparison Modal

These shortcuts apply inside [Image Comparison](../features/image-comparison.md). A focused slider or text field uses its own keys.

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">1</span> | Fade mode |
| <span className="keyboard-key">2</span> | Wipe mode |
| <span className="keyboard-key">3</span> | Diff mode |
| <span className="keyboard-key">S</span> | Swap images |
| <span className="keyboard-key">+</span> | Zoom in |
| <span className="keyboard-key">-</span> | Zoom out |
| <span className="keyboard-key">0</span> | Fit to viewport |
| <span className="keyboard-key">←</span> / <span className="keyboard-key">→</span> | Decrease or increase Fade, Wipe, Onion opacity, or Diff gain |
| Arrow keys with the image area focused | Pan the images or move the active crosshair |
| <span className="keyboard-key">Space</span> / <span className="keyboard-key">Enter</span> with the image area focused | Switch images in Toggle mode |
| <span className="keyboard-key">Esc</span> | Cancel an active divider or warp drag, leave the crosshair, or close the comparison |

## Image Editor

When the image editor is open:

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">B</span> | Brush tool |
| <span className="keyboard-key">E</span> | Eraser tool |
| <span className="keyboard-key">L</span> | Line tool |
| <span className="keyboard-key">W</span> | Arrow tool |
| <span className="keyboard-key">U</span> | Rectangle tool |
| <span className="keyboard-key">O</span> | Circle tool |
| <span className="keyboard-key">T</span> | Text tool |
| <span className="keyboard-key">I</span> | Eyedropper tool |
| <span className="keyboard-key">V</span> | Select tool |
| <span className="keyboard-key">X</span> | Anonymize tool |
| <span className="keyboard-key">C</span> | Crop tool |
| <span className="keyboard-key">R</span> | Rotate 90° clockwise |
| <span className="keyboard-key">Shift</span> + <span className="keyboard-key">R</span> | Rotate 90° counter-clockwise |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">Z</span> | Undo last action |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">Shift</span> + <span className="keyboard-key">Z</span> | Redo undone action |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">Y</span> | Redo (alternative) |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">A</span> | Select all |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">C</span> | Copy selection |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">V</span> | Paste selection |
| <span className="keyboard-key">Delete</span> | Delete selection |
| <span className="keyboard-key">Enter</span> | Confirm crop or active selection |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">S</span> | Save (overwrite the clip) |
| <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">Shift</span> + <span className="keyboard-key">S</span> | Save As (create a new clip) |
| <span className="keyboard-key">]</span> | Increase brush size |
| <span className="keyboard-key">[</span> | Decrease brush size |
| <span className="keyboard-key">&#125;</span> | Increase opacity |
| <span className="keyboard-key">&#123;</span> | Decrease opacity |
| <span className="keyboard-key">Esc</span> | Cancel active selection/crop, or close editor |

:::tip Undo History
The image editor maintains up to 50 undo steps.
:::

There is no default keyboard shortcut for the editor's in-place **Save** button.

## Text Editor

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">Cmd</span>/<span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">Shift</span> + <span className="keyboard-key">P</span> | Toggle Preview/Edit (every recognized text clip) |
| <span className="keyboard-key">Cmd</span>/<span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">F</span> | Open Find / Replace |
| <span className="keyboard-key">←</span> / <span className="keyboard-key">→</span> | Switch Preview/Edit when the mode tabs are focused |
| <span className="keyboard-key">Esc</span> | Close the editor; confirms before discarding changes |

A custom binding for the old Markdown-only preview toggle migrates to the generalized **Toggle Preview/Edit** action automatically.

## Text Placement (Editor)

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">Enter</span> | Confirm text placement |
| <span className="keyboard-key">Esc</span> | Cancel text placement |

## Drop Zone

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">Enter</span> or <span className="keyboard-key">Space</span> | Open file picker (when drop zone is focused) |

## Confirm Dialog

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">Tab</span> / <span className="keyboard-key">Shift</span> + <span className="keyboard-key">Tab</span> | Cycle focus within dialog (focus trap) |
| <span className="keyboard-key">Esc</span> | Close dialog |

## Plugin Modals

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">Esc</span> | Close result modal first, then options modal, then plugins modal |

## Common Workflows

### Quick Workflow

1. <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">V</span> to paste
2. Click to view/edit
3. <span className="keyboard-key">Esc</span> to close and continue

### Image Annotation Flow

1. Open image editor
2. Select a tool from the toolbar (Select, Crop, Brush, Eraser, Line, Arrow, Rectangle, Circle, Text, Anonymize, Eyedropper)
3. <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">Z</span> if you make a mistake
4. <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">S</span> to save as a new clip

### Bulk Operations

1. Click checkboxes to select multiple clips
2. Use the action bar for bulk archive/delete/download

## Customization

Customize shortcuts from **Menu Drawer → Settings → Keyboard Shortcuts**:

1. Open the menu drawer with <span className="keyboard-key">M</span> (or click the menu button)
2. Open **Settings**
3. Scroll to **Keyboard Shortcuts**
4. Click any shortcut key badge and press a new key combo
5. Use **Reset All to Defaults** to revert all custom bindings

![Keyboard shortcut settings](/img/screenshots/shortcuts-settings.png)

## Global Shortcuts

The shortcuts above work while the mahpastes window has focus. Three more work from any app:

| Action | macOS | Windows and Linux |
|--------|-------|-------------------|
| Save clipboard as a clip | <span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">V</span> | <span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">Alt</span> + <span className="keyboard-key">Shift</span> + <span className="keyboard-key">V</span> |
| Save clipboard and edit it | <span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">E</span> | <span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">Alt</span> + <span className="keyboard-key">Shift</span> + <span className="keyboard-key">E</span> |
| [Quick Paste](../features/clipboard-management.md#quick-paste) | Control+Command+P | Ctrl+Alt+Shift+P |

In Quick Paste, use ↑ and ↓ to select, Enter to paste or copy, Shift+Enter to copy only, and Esc to dismiss. **Command/Ctrl+Enter** opens [Paste As](../features/clipboard-management.md#paste-as). Use ↑ and ↓ to choose a format, Enter to apply it, Shift+Enter to copy only, or Esc to go back. Command/Ctrl+P toggles a pin. With search empty, Command/Ctrl+1 through 9 chooses a numbered favorite.

Change or remove them under **Settings → Global Shortcuts**. Under Wayland on Linux, the two save actions can be bound to
`~/.local/bin/mahpastes --paste-clipboard` or `--edit-clipboard` in your desktop's keyboard settings.
Open Quick Paste from Settings on Wayland. See
[Save the Clipboard from a Global Shortcut](../features/clipboard-management.md#save-the-clipboard-from-a-global-shortcut)
for details.
