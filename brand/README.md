# OpenDesk brand

The mark is a screen with a pointer cut out of it. The pointer's tail runs through the bottom edge, so it is also an open doorway into the computer. It is drawn on a 16 by 16 pixel grid.

## Files

| File                                   | Use                                                                                       |
| -------------------------------------- | ----------------------------------------------------------------------------------------- |
| `mark.svg`                             | The mark in `currentColor`. Use it wherever the colour comes from the page.               |
| `mark.ts`                              | The same mark as `mark.viewBox` and `mark.path`, for components.                          |
| `favicon.svg`                          | Browser tab. One violet that reads on light and dark tabs.                                |
| `app-icon.svg`                         | The app icon at 32 px and up, on Apple's 1024 px canvas.                                  |
| `app-icon-16.svg`                      | The app icon at 16 px, redrawn on whole pixels.                                           |
| `OpenDesk.icns`                        | The macOS app icon, 16 to 512 pt in 1x and 2x.                                            |
| `app-icon-windows.svg`                 | The app icon on Windows from 32 px up, where icons fill more of their square.             |
| `OpenDesk.ico`                         | The Windows app icon, 16 to 256 px.                                                       |
| `apple-touch-icon.png`                 | Home screen icon, 180 px and square, because iOS rounds it.                               |
| `tray.svg`                             | Source for `trayTemplate.png` and `trayTemplate@2x.png`: the host is running.             |
| `tray-connected.svg`                   | Source for `trayConnectedTemplate.png` and its `@2x`: a person stands next to the screen. |
| `social.svg`, `social.png`             | Link preview, 1200 by 630.                                                                |
| `desk.png`, `deskAsleep.png`           | The picture in the host app's window, online and offline. Draw it at 3x, unsmoothed.      |
| `scene.ts`                             | Draws both desk pictures from the dither scene in `client/ui`.                            |
| `build.ts`, `render.ts`, `render.html` | Regenerate every PNG, the `.icns` and the `.ico`.                                         |

## Rebuild

```sh
bun brand/build.ts
bun test ./brand
```

The build needs macOS and Google Chrome. Set `CHROME_PATH` if Chrome is somewhere else. If you change the mark, change it in `mark.ts` and in every SVG that draws it; the test fails when they differ.

The Windows app keeps its own copy of `desk.png` in `host/internal/tray/windows/draw`, because Go only embeds files from below its own folder. Copy the new file there after a rebuild; its test compares both pictures with the ones here.

## Spacing

- The grid already has 1 px of space at the sides and 2 px above and below. Keep at least two more grid pixels clear around it, which is an eighth of the drawn size.
- Draw it at 16, 32, 48 or another multiple of 16 so the pixels stay sharp. Never go below 16 px.
- Next to the name, set the gap to a third of the mark's size.
- Don't rotate, mirror, outline or round it, and don't fill in the doorway.

## Colour

- On black, the mark is ink `#f5f3fb`. On white, it is black. Use one flat colour.
- Violet `#7c5cff` is for the favicon and for a single accent use.
- Only the app icon and the social image use the two-tone version: violet `#5f3bf5` with `#4421c9` dither, and the pointer in ink.
- The tray images are black with transparency. Load them as template images so macOS picks the colour. The connected image is 24 pt wide and the other is 16 pt wide.
