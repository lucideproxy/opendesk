# Game controllers

OpenDesk can forward one controller from the browser to the computer you're controlling. It's off every time you open a computer. Turn it on with **Controller** in the viewer's toolbar.

There are two kinds, and they aren't interchangeable:

| Send as                | What the computer gets                 | Windows        | Mac |
| ---------------------- | -------------------------------------- | -------------- | --- |
| **Xbox**               | A virtual Xbox 360 controller          | Needs a driver | No  |
| **PlayStation**        | A virtual DualShock 4 controller       | Needs a driver | No  |
| **Keyboard and mouse** | Key presses, clicks and mouse movement | Yes            | Yes |

With a virtual controller, games and apps see a real one. **Keyboard and mouse** needs nothing installed, but apps don't see a controller, so it doesn't help in an app that only accepts one. The iPhone app doesn't forward controllers.

## Virtual controller on Windows

Windows only accepts a virtual controller from a driver. OpenDesk uses [ViGEmBus](https://github.com/nefarius/ViGEmBus) when it's already installed, for example by another controller tool. OpenDesk doesn't include, download or install it, and says so in the viewer when it's missing. Its author has retired the project, so it no longer gets updates. Weigh that before you install it yourself.

The controller is plugged in when you choose a layout, and unplugged when you turn it off, choose another one or disconnect.

## Keyboard and mouse

| Controller                 | Computer         |
| -------------------------- | ---------------- |
| Left stick                 | W, A, S and D    |
| Right stick                | Mouse movement   |
| Right trigger              | Left click       |
| Left trigger               | Right click      |
| D-pad                      | Arrow keys       |
| A or Cross                 | Enter            |
| B or Circle                | Escape           |
| X or Square                | Space            |
| Y or Triangle              | E                |
| Left and right bumper      | Q and R          |
| View or Share              | Tab              |
| Menu or Options            | P                |
| Left and right stick press | Left Shift and F |

The Xbox or PS button and the touchpad do nothing. The bindings can't be changed yet.

## Xbox and PlayStation remote play

OpenDesk doesn't connect to consoles. It can only give a controller to the official app on the Windows computer, which then talks to the console as usual:

- Choose **PlayStation** for PS Remote Play. [Sony lists](https://www.playstation.com/en-bg/support/games/playstation-remote-play-on-pc-and-mac/) the DualShock 4 among the controllers it accepts on Windows, and that's the one OpenDesk adds.
- Choose **Xbox** for the Xbox app.
- Turn the controller on before you open the app, because some apps only look for one when they start.

**Nobody has tried this with OpenDesk yet**, so it may not work. The apps can refuse a virtual controller, and they can change that at any time. On a Mac there's no virtual controller, and **Keyboard and mouse** only does what the app allows with a keyboard.

## When it lets go

Every button, stick and trigger goes back to neutral when you:

- switch to another tab or window, or open a dialog over the picture
- unplug the controller, or it loses its connection
- turn it off, or disconnect

If the browser freezes or the connection stalls, the computer lets go of a virtual controller after half a second. Someone with view-only access can't use a controller at all, and the computer checks that itself.

## Limits

- One controller at a time, the first one the browser recognizes.
- The browser has to report the controller in the [standard layout](https://w3c.github.io/gamepad/#remapping). Otherwise the viewer says it doesn't recognize it.
- Browsers only show a controller to a page after you press a button on it, and only on HTTPS or `localhost`. A page in an `<iframe>` also needs `allow="gamepad"`.
- No rumble, motion sensors, light bar, headset or touchpad movement. The touchpad button works with **PlayStation**.

## What has been tested

Automated tests cover the controls, letting go, the messages between browser and host, and the data for the driver. In Chrome they use a simulated controller and host. The Windows code compiles, but it hasn't run on Windows, with the driver or with a real controller yet.
