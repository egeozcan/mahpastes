---
sidebar_position: 3
---

# Image Comparison

Select two image clips in the gallery, then choose **More → Compare** in the [bulk action bar](./bulk-actions.md). You can also right-click either selected clip and choose **Compare**.

The first image you select is **Base** and the second is **Compare**. The viewer opens with both images centered, fitted to the window and blended at 50%. The header shows each file's name, original dimensions, format and size. **Swap** reverses the pair. Your original clips stay unchanged.

![Wipe showing the base and comparison on either side of the divider](/img/screenshots/image-comparison.png)

## Find the changes

1. Choose **Wipe** or press **2**. Drag the divider or click anywhere on the image to put the base on the left and the comparison on the right.
2. Choose **Diff** or press **3**. Black shows where the images match. Color shows where they differ. Try **Invert** for a light background.
3. Raise **Gain** from 1× toward 10× to reveal subtle changes. Gain only brightens the map. The percentage counts every detectable pixel change, even at 1×.
4. Open **Diff Breakdown** for a grid of nine regions. If most changes are in one corner, zoom in there and switch back to Wipe to see what moved.

![Diff highlighting changes in color against a black background](/img/screenshots/image-comparison-diff.png)

### What the percentage means

The viewer measures the share of the aligned image area where the rendered colors differ. Changing alignment or stretching an image can change the result. Panning leaves it alone. Zooming preserves the measurement for raster images such as PNGs and JPEGs. If either image is an SVG, the viewer can measure it again at the new display resolution.

Both images are drawn against black. Transparent or uncovered areas can match solid black, so even **0% changed** can appear for files with different dimensions or transparency. Check the dimensions in the header and the size warning below the images.

Large comparisons use a smaller grid and are marked **sampled**. A sample can miss small changes. When the sample finds no change, the viewer marks the result **inconclusive**.

Diff freezes animations and images it can't verify as still. The viewer can reduce those frames to 2,048 pixels on the longest side, even when the comparison grid fits. If you see a **scaled-down frozen frame** notice, the percentage describes the smaller preview. Check the originals for fine detail.

## Choose a view

| Mode | When to use it |
| --- | --- |
| **Side-by-Side** | Inspect the same spot in separate panes with a synchronized crosshair. |
| **Toggle** | Click the image to switch versions without blending them. |
| **Fade** | Move the slider from the base at 0% to the comparison at 100%. Double edges can reveal a misalignment. |
| **Wipe** | Slide the divider across a detail to compare its two versions. |
| **Onion** | Adjust the opacity of the overlay or turn on **Color Tint** to distinguish overlapping outlines. |
| **Diff** | Locate and measure changed pixels. |

## Zoom and align

- Use **+** and **−**, pinch, or hold **Ctrl** (**Cmd** on macOS) and scroll over a detail. The zoom readout switches between **Fit** and 100%. **Reset** recenters the view at Fit.
- Drag to pan both images together, focus the image area and use the arrow keys, or use **Transform & Align → Viewport Pan**. Turn on **Wheel Zoom** to zoom with a plain scroll wheel.
- Different-sized images start at their original sizes relative to each other. Open **Transform & Align** to line up corners, nudge one image by a few pixels, or adjust its perspective. **Stretch to match** scales the images to the same bounds and can change their proportions.

## Keyboard and closing

Press **1** for Fade, **2** for Wipe, **3** for Diff, **S** to swap and **0** for Fit. Use **Tab** and **Shift+Tab** to move between controls. In Toggle, focus the image and press **Space** or **Enter** to switch versions. See [comparison shortcuts](../getting-started/keyboard-shortcuts.md#comparison-modal) for the full list.

Click **×** or press **Esc** to close. If you're using the keyboard crosshair or dragging a divider or warp corner, **Esc** ends that interaction first. Reopening starts a fresh comparison with your gallery selection.

The viewer runs locally. In server mode it loads the images from your own server with the usual 64 MiB preview limit per image. If an image fails to load, use **Retry**. If the viewer itself fails to open, close it and choose **Compare** again.
