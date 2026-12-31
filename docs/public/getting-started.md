# Getting started with Kit & Bard

Follow [the installation guide](../../INSTALL.md) to start the server, create an administrator, connect your Yoto account, and connect from other devices. By default, sign-in uses the Kit & Bard apps registered with Yoto. You can register your own Yoto developer app and use that instead.

## Choosing modules

| `KB_MODULES` | What starts |
| :-- | :-- |
| `players,studio` (default) | Both Players and Studio workspaces with a shared library cache. |
| `players` | Players dashboard, Library, Routines, Activity, Jukeboxes, and Herald API only. |
| `studio` | Studio workspace (MYO card builder, Pixel Lab, Cover Editor, Studio files, Connected services) only; no Players database or device scopes required. |

If you start in `studio` mode and later add `players`, recreate the container with `KB_MODULES=players,studio` and Kit & Bard initializes the Players store alongside your existing Studio data.

See [Players and Studio](players-and-studio.md) for everyday tasks and [operations and recovery](operations.md) before upgrading.
