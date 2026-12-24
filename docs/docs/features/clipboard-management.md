---
sidebar_position: 1
---

# Clipboard Management

Store, organize, and retrieve clipboard content.

## Supported Content Types

mahpastes handles these content types:

| Type | Examples | How It's Displayed |
|------|----------|-------------------|
| **Images** | PNG, JPG, GIF, WebP, BMP, TIFF, SVG | Thumbnail preview |
| **Videos** | MP4, WebM, and other browser-supported codecs | Frame thumbnail and lightbox playback |
| **Text** | Plain text, notes | Text preview (first 500 characters) |
| **Code** | Any programming language | Monospace text preview |
| **JSON** | API responses, configs | Formatted JSON preview |
| **HTML** | Web page snippets | HTML source preview |
| **Files** | Any file type | Filename with type icon |

## Adding Clips

### Paste from Clipboard

The main way to add content:

1. Copy something to your system clipboard (from any app)
2. Focus the mahpastes window
3. Press <span className="keyboard-key">Cmd</span>/<span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">V</span>

mahpastes detects the content type and stores it.

### Pasting a File Path

Copying a file as a pathname (Finder's **Copy as Pathname**, Explorer's **Copy as path**, or dragging a
file into a terminal) puts plain text on the clipboard, which is ambiguous: you may want the path itself,
or the file it points to.

When pasted text names a file that exists on this computer, mahpastes asks which one you meant. You can
paste several paths at once — one per line — as long as every line resolves to a file. Paths that don't
exist, and paths naming a folder or anything that isn't an ordinary file, are pasted as text without a
prompt.

Paths mahpastes handed out itself — from **Copy Path**, or from dragging a clip out of the window — are
also pasted as text. Re-importing one would just duplicate the clip you copied it from.

Recognized forms: absolute paths (`/Users/me/photo.png`, `C:\Users\me\photo.png`), `~/`-relative paths,
`file://` URLs, and paths that are quoted or shell-escaped. Relative paths are not resolved.

To skip the prompt, set **Settings → Pasted File Paths → On paste** (desktop only — a browser session
served over the network can't see your filesystem, so pasted paths always stay text there):

| Option | Behavior |
|--------|----------|
| Ask which one I meant | Prompt each time (default) |
| Keep the path as text | Always store the path as a text clip; never read the file |
| Add the file it points to | Always import the file, prompting only when the path isn't a real file |

### Pasting Rich Text

Text copied from a browser, Mail, Notes or a word processor usually reaches the clipboard twice: as plain
text, and as HTML that keeps its links and formatting. By default a paste keeps the plain text, as a
`pasted_text_….txt` clip.

To keep the formatting instead, set **Settings → Rich Text Paste → On paste** to **Save the formatting as
an HTML clip**. A paste that carries HTML is then stored as a `pasted_html_….html` clip (`text/html`),
wrapped into a complete UTF-8 page when the clipboard held only a fragment, so it opens correctly in a
browser later. A paste without HTML still becomes a text clip and goes through the pasted-path handling
above (a path copied in Finder or Explorer is plain text only, so it is still offered as a file); a paste
that carries HTML is always saved as HTML. The setting works in the desktop app and in the browser UI.

| Option | Behavior |
|--------|----------|
| Keep the plain text | Store the plain-text flavour (default) |
| Save the formatting as an HTML clip | Store the HTML flavour whenever the paste has one |

Some editors (VS Code, for example) put syntax-coloured HTML on the clipboard along with the code, so
with the second option code pasted from them becomes an HTML clip too.

### Drag and Drop

Drop files directly into the app:

1. Select one or more files in Finder/Explorer
2. Drag them onto the mahpastes window
3. Release to import

Supported drop types:
- Single files
- Multiple files at once

### Opening Files with mahpastes

mahpastes is a single window per data directory. Launching it again while it is already running does
not start a second copy: the running window comes forward instead, and any files named on the command
line are imported into it.

That makes these work:

- **Command line**: `mahpastes photo.png notes.txt` imports both files into the running window (or
  into the window it opens, if mahpastes was not running). Relative paths are resolved against the
  directory you ran the command from.
- **Windows**: dropping files onto `mahpastes.exe` or a shortcut to it, or **Send to > mahpastes** in
  Explorer once you have added the shortcut (see [Send to on Windows](#send-to-on-windows)).
- **Linux**: with the desktop entry from `make install` (`scripts/linux/install.sh`), mahpastes is listed
  under **Open With** for text, Markdown, images, PDF and JSON files, and dropping files on its launcher
  imports them. It is never made the default application for any of these types. Launching the app again
  from the app menu, KRunner or a dock raises the running window.
- **macOS**: Finder **Open With > mahpastes** works for any file, and so does dropping files on the Dock
  icon. mahpastes is listed as an alternative handler only, so it never becomes the default app for a
  file type. Starting a second copy from a terminal (`open -n -a mahpastes --args "$PWD/file.png"`, or
  running the binary inside the bundle) also hands its files to the running window. `open` starts the
  app in `/`, so pass absolute paths there.

Opened files go through the same import as a pasted file path: duplicate detection, the upload expiry
from the bottom bar and folder auto-tagging all apply, and the archive view switches back to the active
list so the new clips are visible. Only ordinary files you can read are imported; folders, missing or
unreadable paths and mahpastes' own temporary files (from **Copy Path** or drag-out) are skipped with a
notice. A large selection is imported a few dozen files at a time.

If the running process is the headless server (`mahpastesd`) rather than the desktop window, the second
launch cannot hand over and shows the "another mahpastes instance is already running" error instead. A
launch while the running window is closing waits a few seconds for it to exit and then starts normally.

The same handover brings back a window that is hidden because **Keep running when the window is closed**
is on or mahpastes started hidden at login (see [Background & Startup](background-startup.md)).

:::note Window focus
Windows and most desktops bring the window to the front. On Wayland the compositor decides: GNOME may
only highlight mahpastes in the taskbar ("needs attention") rather than raise it.
:::

### Send to on Windows

Explorer's **Send to** menu lists the shortcuts in your `shell:sendto` folder, and passes the selected
files to the program a shortcut points at. The zip release does not add one for you. To add it:

1. Press **Win+R**, type `shell:sendto` and press Enter. The Send To folder opens.
2. In another Explorer window, right-drag `mahpastes.exe` into that folder and choose **Create shortcuts
   here**. Rename the shortcut to `mahpastes`.

Or run this in PowerShell from the folder that holds `mahpastes.exe`:

```powershell
$shell = New-Object -ComObject WScript.Shell
$link = $shell.CreateShortcut("$([Environment]::GetFolderPath('SendTo'))\mahpastes.lnk")
$link.TargetPath = (Resolve-Path .\mahpastes.exe).Path
$link.Save()
```

Select files in Explorer, right-click, and choose **Send to > mahpastes** (on Windows 11 it is under
**Show more options**). The running window imports them; if mahpastes is not running, it starts with them.
Delete the shortcut from `shell:sendto` to remove the entry. If you move `mahpastes.exe`, create the
shortcut again.

Explorer passes the selection on a single command line of about 32,000 characters, so a very large
selection (thousands of files) is cut short. Use [watch folders](./watch-folders.md) or the import wizard
for those.

### Save the Clipboard from a Global Shortcut

Two system-wide shortcuts save whatever is on the clipboard while you work in another app:

| Action | macOS | Windows and Linux |
|--------|-------|-------------------|
| Save clipboard as a clip | <span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">V</span> | <span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">Alt</span> + <span className="keyboard-key">Shift</span> + <span className="keyboard-key">V</span> |
| Save clipboard and edit it | <span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">Cmd</span> + <span className="keyboard-key">E</span> | <span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">Alt</span> + <span className="keyboard-key">Shift</span> + <span className="keyboard-key">E</span> |

The clipboard is saved exactly as pasting into the window would save it: an image as an image,
otherwise the text (a copied file path asks whether to import the file, and that brings the window
forward to ask). Clips land in the folder you are viewing in folder mode, with the bottom bar's expiry.

- **Save clipboard as a clip** leaves you where you are. Turn on
  [System Notifications](./notifications.md) to be told when the clip is saved.
- **Save clipboard and edit it** brings mahpastes forward and opens the new clip in the editor: the
  image editor for an image, the text editor for text. If the same image is already in your library,
  that clip opens instead of a copy.

Change or remove them under **Settings → Global Shortcuts**: click a key badge, then press the new
combination. A shortcut needs Ctrl, Alt or the Windows/Super key (Control or Command on macOS), and a
letter, a digit, F1–F12 or Space. If another app already holds the combination, the setting says so and
the previous one stays in use. They work while mahpastes is running; on Windows and Linux, turn on **Keep
running when the window is closed** to keep them after closing the window. On macOS they need no
Accessibility permission.

#### Linux and Wayland

On Linux the shortcuts are an X11 key grab. Wayland does not let apps register global shortcuts, so
under Wayland the settings show how to bind them in your desktop instead. Both actions are also
command-line flags, and the desktop entry (installed by `make install`) offers them as actions:

- **KDE Plasma**: System Settings > Keyboard > Shortcuts > **Add New > Application...**, choose mahpastes,
  then assign keys to **Save Clipboard as Clip** and **Save Clipboard and Edit**.
- **GNOME and others**: add a custom shortcut whose command is the installed binary with
  `--paste-clipboard` or `--edit-clipboard`, for example `~/.local/bin/mahpastes --paste-clipboard`.

The same flags work on macOS and Windows, for example from a launcher or a script.

:::note GNOME on Wayland
mahpastes reads the clipboard through XWayland, which GNOME only updates while an X11 window has focus.
There, a shortcut pressed right after copying in a Wayland-native app can save the previous clipboard
content. KDE Plasma is not affected.
:::

### Expiration

Set per-clip expiration when uploading (dropdown in the bottom bar) or on existing clips via the context menu. See [Auto-Delete](./auto-delete.md) for details.

## Viewing Clips

### Gallery View

Clips display in a grid:

- **Large thumbnails** for images
- **Text previews** for text-based content
- **Metadata** showing filename, type, and timestamp

![Gallery view](/img/screenshots/gallery.png)

### Lightbox

Click any image or video clip's preview to open it in a full-screen lightbox.
Videos use the native playback controls and load on demand; available codecs
depend on your browser or platform WebView.

**Navigation:**
- Arrow keys or arrow buttons to move between images and videos
- Swipe left/right on trackpad or touchscreen
- Trackpad horizontal scroll with momentum detection

**Zoom and pan:**

These controls apply to images; videos keep their native playback controls.

- Slider in the bottom bar (1x to 4x)
- Trackpad pinch to zoom
- Touch pinch to zoom
- Double-click to reset zoom to 1x
- Click and drag to pan when zoomed in

**Bottom bar:**
- Position counter (e.g. "1/5"), filename, and media details
- Zoom slider with percentage display for images
- **Actions** menu with Open, Open With, Copy (Path / File / Contents, plus Rich Text for HTML clips on macOS), Save, Edit, Tags, Metadata, Rename, Set Expiration / Cancel Expiration, Merge Duplicates (if duplicates exist), Archive, Delete
- Plugin action menu (if plugins define lightbox actions)

Right-clicking the image opens that same Actions menu at the pointer.

**Closing:**
- <span className="keyboard-key">Esc</span> closes the lightbox (any open menu closes first)
- Clicking the dark area around the image closes it too

Backdrop clicks only count when they are just that — clicking the image itself, releasing a
pan drag over the backdrop, and a click that only dismisses an open menu all leave the viewer
open. To disable backdrop closing entirely, turn off **Settings → Image Viewer → Click outside
image to close**. The preference is remembered across restarts.

**Keyboard shortcuts:**

| Shortcut | Action |
|----------|--------|
| <span className="keyboard-key">Esc</span> | Close lightbox (closes open menus first) |
| <span className="keyboard-key">Arrow Left</span> | Previous image |
| <span className="keyboard-key">Arrow Right</span> | Next image |
| <span className="keyboard-key">Cmd</span>/<span className="keyboard-key">Ctrl</span> + <span className="keyboard-key">C</span> | Copy image contents to clipboard |

![Image lightbox](/img/screenshots/lightbox.png)

### Opening Content

- **Images**: Click the preview to open in the lightbox
- **Videos**: Click the frame preview to play in the lightbox
- **Text/Code/JSON/HTML**: Click the preview to open in the text editor

### Content Detection

mahpastes categorizes content by MIME type:

```
text/plain     → Plain text editor
text/html      → HTML source view
application/json → Formatted JSON view
image/*        → Image viewer/editor
video/*        → Video player
```

## Retrieving Clips

### Quick Paste

With the desktop app running, press **Control+Command+P** on macOS or **Ctrl+Alt+Shift+P** on Windows or Linux with X11. You can change or remove this shortcut under **Settings → Global Shortcuts**. **Try Quick Paste** in Settings opens the picker in copy-only mode, including on Wayland.

1. Type part of a filename, type or phrase inside a text or JSON clip. The picker searches all active clips, independent of gallery filters. It skips archived, expired and hidden clips, including descendants of hidden tags. Narrow the search if more than 40 clips match.
2. Use ↑ and ↓ to choose. The action button shows whether you will get text, image contents or a file. HTML copies as source. Text over 16 MiB, images over 64 MiB, unsupported formats and other files use a temporary file reference.
3. Check the destination above the list. Press **Enter** or click a row to paste into that window when available. **Shift+Enter** always copies only. The selected clip stays on the clipboard. **Esc** dismisses the picker.

**Favorites.** Select a clip and press Command/Ctrl+P or click **Pin**. With the search empty, press Command/Ctrl and a slot number from 1 to 9 to use that favorite. Unpinning frees its number without moving other pins. Pinning can reclaim a slot if its clip is hidden or archived. The newest clip comes first, followed by pinned and frequently or recently used clips. These preferences stay on this machine and are cleared when restoring a backup.

**Direct paste.** On macOS, enable mahpastes in **System Settings → Privacy & Security → Accessibility** for direct paste. The two save shortcuts and copying need no such permission. The floating panel leaves the main window alone. On Windows the picker opens over the gallery and returns to the previous window. If the destination cannot be verified or refuses the paste shortcut, use the normal paste command there. On Linux the picker copies only. Wayland also requires opening the picker from Settings.

### Paste As

Choose a format for one use. The desktop app puts the result on the clipboard and leaves the saved clips untouched. The next ordinary paste behaves as before.

- **Quick Paste** — Highlight a result and press **Command/Ctrl+Enter**, or hover over a row and click **Paste As…**. Check the destination above the formats. Use ↑ and ↓ and press **Enter**, or click a format. **Shift+Enter** or **Copy** beside a format copies without pasting. **Esc** returns to the same search and result. The picker says **Copy As…** in copy-only sessions, including Settings and Linux. The same destination and clipboard checks apply as for ordinary Quick Paste.
- **Gallery** — Open **Copy → Copy As…** on a card or in the lightbox. For several clips, select them in the order you want, then right-click a selected card and choose **Copy As…**. **Shift+C** acts on a focused card first, otherwise on the selection. Paste the result in the destination app yourself.

| Source | Available formats |
| --- | --- |
| Saved rich text (HTML) | Plain text, Markdown or HTML source as text. Markdown keeps common headings, emphasis, links, lists and code. Complex layouts and styles may be lost. For formatted pasting on macOS, use **Copy → Rich Text**. |
| Valid JSON, including JSON in a text clip | Pretty JSON with two-space indentation, minified JSON or the original text quoted as a JSON string. Formatting retains number spelling, key order and duplicate keys. |
| One HTTP or HTTPS URL | Clean URL removes `utm_*`, `gclid`, `fbclid` and `msclkid` while keeping the other parameters and fragment. Markdown link uses the hostname and original URL. Domain returns the hostname without the port. |
| Supported image | Original image, PNG resized to fit 512 or 1280 pixels on the longest side without enlargement, JPEG with a white background, or Base64 of the original bytes without a data URL prefix. |
| Multiple text clips | Joined lines, one CSV row with a field per clip, or a bulleted list with indented continuation lines. HTML contributes rendered text. Mixed file selections are rejected. |

**Image fidelity.** Original uses the usual clipboard image formats. macOS offers JPEG data alongside a PNG fallback. On other platforms JPEG copies the converted pixels through the usual image clipboard path. Resizing and JPEG conversion use a single frame and can discard metadata. Use **Copy → File** when you need the exact original file.

Conversions accept up to 100 clips totalling 16 MiB and limit the chosen format to 32 MiB. Additional clipboard representations such as the PNG fallback can be larger. Image decoding also uses the app's pixel and memory limits. If no format applies, go back and use the ordinary copy or paste action.

### Context Menu

Click the three-dot menu button on any clip card, or right-click anywhere on the card, to open the context menu. The menu uses submenus to group related actions. Available actions:

- **Open** -- opens the clip with the system default application (`xdg-open`, falling back to `gio open`, on Linux). On Windows a file type with no registered application shows the "Open with" dialog instead
- **Open With** -- on macOS, a submenu listing the applications registered for the clip's file type, as Finder's *Open With* does: the default application first, marked *(default)*, then the rest by name. **Other…** at the bottom opens a file dialog in `/Applications` to pick any application. The list is looked up when the submenu first opens (on macOS 11 and earlier only the default application is listed); if the lookup fails, only **Other…** is shown. On Windows, shows the native "Open with" dialog, which lists installed and Microsoft Store apps; ticking *Always use this app* there makes that app the default for the file type. On Linux it opens a file dialog to choose an application: pick the app's `.desktop` file (or switch the filter to *All Files* to pick a plain executable); the dialog starts in whichever applications directory holds the most apps -- usually `/usr/share/applications`, or the Flatpak exports on Fedora Atomic and similar. The others are `/var/lib/flatpak/exports/share/applications`, `~/.local/share/flatpak/exports/share/applications`, `~/.local/share/applications` and `/var/lib/snapd/desktop/applications`; type a path with Ctrl+L to reach them. The app is started with `gio launch`, falling back to `gtk-launch`. A Flatpak app started this way can only read the clip if its sandbox grants access to the mahpastes data folder, where the clip's temporary file lives
- **Copy** (submenu) -- expands to show **Path**, **File**, **Contents**, **Link**, and, for HTML clips on macOS, **Rich Text**
  - **Path** -- creates a temporary file and copies the absolute path to clipboard
  - **File** -- copies the clip as a file to the system clipboard (macOS via NSPasteboard, Windows via PowerShell, Linux as `text/uri-list`, or `x-special/gnome-copied-files` on Cinnamon, MATE, Xfce, Budgie and Pantheon; on Linux the copied file stays on the clipboard only while mahpastes is running)
  - **Contents** -- copies raw text or image data to the system clipboard (available for text/\*, application/json, and image/\* types; non-PNG images are converted to PNG before copying). HTML clips are copied as their source text. On macOS, JPEG, GIF and TIFF images are also offered in their original format alongside the PNG, so apps that accept it keep the original compression or GIF animation; TIFF images are offered in their original format only
  - **Rich Text** (macOS, HTML clips) -- copies the page as formatted text: Mail, Notes, Pages and other rich-text editors paste it with its formatting and links, while plain-text fields receive its readable text rather than the markup
  - **Link** -- copies the clip's `mahpastes://clip/<id>` link; opening it shows the clip in mahpastes (see [Clip Links](./deep-links.md))
- **Save** -- opens a native save dialog to export the clip to disk; in the desktop app the confirmation toast offers **Show in folder**, which shows the saved file selected in Finder, Explorer, or the Linux file manager (through the `org.freedesktop.FileManager1` service, or by opening the containing folder when no file manager provides it). In the browser UI the clip is downloaded instead
- **Edit** -- opens the image editor or text editor (shown for editable types)
- **Tags** -- opens the tag popover
- **Metadata** -- opens the metadata modal for viewing and editing key-value pairs
- **Rename** -- opens a prompt to change the clip's filename
- **Set Expiration** -- opens expiration preset popover (shown when clip has no expiry)
- **Cancel Expiration** -- removes expiration (shown when clip has an active expiry)
- **Archive** / **Restore** -- toggles archive state
- **Merge Duplicates** -- merges duplicate clips (shown when duplicates exist)
- **Delete** -- deletes the clip after confirmation

If plugins define card actions, they appear in a **Plugins** submenu below a divider.

When more than one clip is selected, right-clicking one of the selected clips opens the bulk actions instead of this menu. See [Bulk Actions](./bulk-actions.md#bulk-context-menu).

:::note Temporary Files
Files created via "Copy Path" are stored in a temp directory and cleaned up periodically (60-minute lease) and when mahpastes exits. Don't rely on them for permanent storage.
:::

## Organizing Clips

### Search

Filter clips by filename and content type:

- Type in the search bar to filter
- Search is case-insensitive substring matching against the filename and MIME type
- Results update as you type
- Press <span className="keyboard-key">Enter</span> to move focus to the first visible result
- Filters only the currently visible cards (does not search clip contents)
- Works in both the main gallery and archive views (whichever is active)

![Search filtering](/img/screenshots/search.png)

#### Search options

The sliders button inside the search box opens two options that widen a search
beyond the cards on screen:

- **Search file contents** — looks inside text and JSON clips, not just their
  names. This option is remembered between sessions. An index keeps it fast in
  large libraries. mahpastes builds it in the background, and searches find
  everything while it does.
- **Show hidden clips** — includes clips carrying a [hidden tag](./tags.md).
  Results that only appear because of this are dimmed. The option resets to off
  each time mahpastes starts, so hidden stays hidden by default.

With either option on, the database searches the whole library rather than only
the clips currently loaded in the gallery, then returns the first 50 matches in
the selected sort order. The interface does not currently indicate when more
matches exist. Both options are unavailable in folder view, where a folder lists
one exact tag level.

### Archive

Move important clips to a separate space:

1. Click the menu button (three dots) on a clip
2. Select **Archive**
3. The clip moves to the Archive view
4. Access archived clips via the Archive button

Archived clips:
- Don't appear in the main gallery
- Can be unarchived at any time

:::warning
Archiving does **not** remove expiration. If a clip has an auto-delete timer, it will still expire even when archived.
:::

### Delete

Remove clips you no longer need:

1. Click the menu button (three dots) on a clip
2. Select **Delete**
3. Confirm the deletion

Deleted clips are permanently removed from the database.

## Content Type Details

### Images

Supported formats:
- PNG, JPG, JPEG, GIF
- WebP, BMP, TIFF
- SVG (displayed as image)

When pasting from clipboard, images are typically captured as PNG.

### Text Content

mahpastes distinguishes between:

- **Plain text**: Regular text content
- **HTML**: Content whose trimmed body starts with `<!DOCTYPE html` (case-sensitive prefix match)
- **JSON**: Any string that parses as valid JSON

Detection runs at upload time when the incoming content type is `text/plain` or empty. Files uploaded with an explicit non-text content type keep their original type.

### Binary Files

For non-text files:
- Stored as binary blobs
- Displayed with appropriate icons
- Full file preserved for export

## Sorting

Control the order of clips in the gallery using the sort popover in the bottom bar.

![Sort popover](/img/screenshots/sort-popover.png)

| Sort Field | Description |
|------------|-------------|
| **Date added** | Creation timestamp (default, newest first) |
| **Filename** | Alphabetical by filename |
| **File size** | Clip data size in bytes |
| **Content type** | MIME type string |

Click the active sort field to reverse its direction. Click a different field to switch to it: dates start newest first and sizes largest first, filenames and content types from A to Z. The sort button's tooltip names the current sort, and the button is highlighted whenever the sort is not the default (newest first). The sort preference (field and direction) is persisted to the settings table and restored on app launch. A secondary tiebreaker of `created_at` + `id` keeps the order stable when two clips share the same value for the primary sort field.

## Limits and Performance

- **Clip limit**: Gallery and deep-search queries return at most 50 clips
- **File size**: A clip can hold just under 1 GB (a database limit). Files opened with mahpastes (Open With, Send To, the command line) that are larger are skipped with a message. Below that there is no limit, but importing a very large file is slow and briefly uses several times its size in memory
- **Preview size**: Text previews limited to 500 characters

For large collections, use search and archive to keep the main gallery manageable.

## Related

- [Drag and Drop](./drag-and-drop.md) -- drag clips out of the app
- [Bulk Actions](./bulk-actions.md) -- operate on multiple clips at once
- [Tags](./tags.md) -- organize clips with color-coded labels
- [Image Editor](./image-editor.md) -- annotate images
- [Text Editor](./text-editor.md) -- edit text clips
- [Metadata](./metadata.md) -- attach key-value pairs to clips
