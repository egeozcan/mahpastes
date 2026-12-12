# Quick Paste

## Outcome

From a text field in another app, invoke Quick Paste, type a fragment, press Return and continue typing there. No gallery navigation, saved search changes or extra clip. Deliver the picker, direct paste where the destination can be verified, nine favorites and recency/frequency ranking. No clipboard monitoring or new network endpoint.

## Interaction

- Add a third rebindable Global Shortcut, Control+Command+P on macOS and Ctrl+Alt+Shift+P on Windows/X11. Existing bindings take precedence. Keep Shift+Command+V free. Include a way to try the picker from desktop settings even without global registration.
- On macOS use a separate floating nonactivating NSPanel with a local WKWebView on the pointer's display. Leave even a hidden, minimized or editing main window alone. Share picker UI with a modal dialog over the existing Wails window on Windows/Linux and in the test harness. No changes to gallery geometry, filter state or editor contents. Desktop only.
- Compact stone palette, about 580 by 440, search focused, destination and action visible, six or seven rows before scrolling. Lead with the text excerpt for generated filenames, otherwise filename. Show type, secondary detail and bounded image thumbnails. Clear visual selection, focus indication, accessible combobox/listbox, announced empty, progress and error states. Always render clip strings as text.
- Up/Down from search, Return or row click to choose. Shift+Return copies only. Escape, outside click, loss of focus or second invocation dismisses without copying. No key leakage to gallery, selection during stale results, repeat commits, or actions during IME composition. Preserve focus on pin and search. Surface copy errors inline with retry.
- Pin from any result with a visible button or Command/Ctrl+P. Allocate lowest free slot 1–9, unpin leaves other numbers intact. Display slot badges and explain a full set. Command/Ctrl+number chooses that displayed slot directly when search is blank. Hidden or missing favorites can never be chosen by number. Reclaim slots occupied by ineligible clips when pinning, without showing any of their details. Keep other slots fixed. When full, tell the user to clear the search and unpin a favorite.
- An empty query starts with the newest active clip, then pins in slot order and remaining clips ranked by last use or creation with a capped frequency boost, ties broken by ID. Keep the newest visible even with nine pins. Search the full active library including text and JSON bodies, filename and MIME, with exact/prefix names ahead of looser matches. Return at most 40 rows, with guidance to refine. Exclude archives, expired and hidden tag subtrees even if the gallery has revealed them. Persist local slot and usage records keyed to the clip, deleted with it. Successful Quick Paste picks alone influence ranking.

## Delivery and failure handling

- Capture the destination on invocation. On macOS, require Accessibility trust and an identifiable external focused window, verify again after dismissing the panel, then send Command+V only to that process. No automatic permission prompts. Explain where to enable access. On Windows restore and verify the external foreground window before Ctrl+V. On X11 and Wayland, self-target, missing permission or uncertain target, explicitly label Return as Copy, with manual paste instructions. A failed return to the target leaves the clip copied with feedback. Avoid stealing focus after the user switches away.
- Route the chosen text/JSON or supported image through the existing clipboard writers, other types as file references. Identify the mode before committing. Leave the clip on the clipboard. One action per invocation, no arbitrary keystroke or target API. Recheck clip visibility and identity on use. Only the current picker session may act.
- Keep picker queries independent of gallery cancellation, debounce, cancel obsolete requests and ignore late completions. Never send full files to the picker. Serve only small, lazy, cached thumbnails. Use a single shared UI implementation with a narrow desktop bridge. No remote content in the panel. Keep native UI work on the main thread and database work off it.

## Focus and commit contract

- One session per opening, with a generation for each query. Only accept a displayed row from the latest completed query. Move from open to preparing once, recheck ID, hash, name, type and eligibility. Cancel and discard stale completions on blur, Escape or supersession. An error before writing returns to open, with retry. Once writing begins a dismissal may leave the clipboard changed but must suppress automatic paste.
- After writing, record the platform clipboard change count. Before sending the paste shortcut require the same session, unchanged clipboard count, released modifiers (brief bounded wait), and the same foreground application and window. Never retry keystrokes or treat dispatch as proof of insertion. A failed check gives a brief nonactivating native notice, without clip details or stealing focus, distinguishing changed clipboard from manual paste. Test cancellation, double return, modifier, focus and clipboard changes with fakes.
- The in-window fallback remembers DOM focus and where supported previous native visibility/minimization, restoring on close. Return to the external target only while the picker still owns focus. If a third app takes focus, dismiss without raising any other window. On Linux use the desktop window manager's available hints, with no synthetic paste or forced focus under Wayland.

## Delivery order and verification

1. Test shortcut routing, data eligibility, ranking, stable pins, deletion, stale selections and cancellation with Go and isolated databases.
2. Build the picker and its desktop adapters. Exercise typing, keyboard and mouse, pin lifecycle, fallback, empty/error states, dismissal and gallery isolation in Playwright. Check visual layout with representative clips.
3. Build the macOS app and check native panel behavior in isolation where possible. Cover safe fallback and target changes without sending pastes into personal applications. Document platform limits and a native acceptance checklist. Run Go tests, bindings/build, focused and full e2e and available cross-build checks.
4. Review the implementation against this plan and repo standards. Fix P0/P1 issues and repeat review until none remain.

## Native acceptance checklist

Use a disposable library and a scratch document with no unsaved personal work.

- With the main window hidden, open the picker twice. Check that the second press cancels, without changing clipboard contents. Repeat with an editor draft open and verify the draft and caret survive.
- In the scratch document choose a text clip by its contents. With direct paste available, verify exactly one insertion in that window. Repeat with a pinned image in a compatible document and a file in a temporary folder. Shift+Return should only copy.
- Check macOS without Accessibility access, with permission, and with a full-screen app. Check Windows with a minimized gallery and a window that refuses activation. Check X11 copy-only and Wayland Settings access.
- Switch to a third app while choosing, change the clipboard during a modifier hold, and remove a clip after results load. Confirm no unintended paste, focus theft or silent retries.
