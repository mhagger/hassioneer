# Hassioneer

This repository contains a Home Assistant app that I have been using with Home Assistant to run my smart home. Why should you care? In short, it is a practical and functional example of how you can use the `saml.dev/gome-assistant` library to create a nontrivial Home Assistant app that is written in Go.

* The app is written in Go, a language that is very well suited to handling many devices and asynchronous inputs in a resource-constrained environment.

* It uses [the `saml-dev/gome-assistant` module](https://github.com/saml-dev/gome-assistant`), which knows how to use the Home Assistant APIs to interact with a running instance.

* Well, to be more specific, it really uses [`mhagger/gome-assistant`](https://github.com/mhagger/gome-assistant), my fork of that project. My fork adds a richer API for bidirectional interaction and many other improvements. My changes have been submitted to the upstream project in [this pull request](https://github.com/saml-dev/gome-assistant/pull/21), but realistically might be too big ever to be accepted.

* It includes some instructions for getting this whole thing running as an app, which might be useful in its own right, but is more likely to be useful as a starting point for your own project.

* It actually implements some things that I think are really useful, in my case for interacting with Ikea remotes and lights connected to Home Assistant via the ZHA Zigbee app:

  * A button "rectifier", which turns single ZHA events for Ikea 2- and 4-button remotes into meaningful `ahb_controller_event`s like `button_up_short` or `button_left_release`, as well as virtual events like `button_right_double`, `button_up_long`, and `button_down_repeat`. Such events are much easier to use as triggers for automations than the raw events.

  * A light handler that reacts to `ahb_target_event`s:

      * `light_on`: turn the light on "permanently".
      * `light_on_temporarily`: turn the light on for a selectable duration, then turn it off again automatically.
      * `light_off`: turn the light back off.
      * `light_brightness_up`, `light_brightness_down`: make the light brighter or dimmer.
      * `light_color_up`, `light_color_down`: increase or decrease the light color temperature.

    There events are convenient for scripting because they are fire-and-forget; the app takes care of turning the light off when necessary. [`scripts.yaml`](./scripts.yaml) includes three scripts that you can use to send these events conveniently from your automations.

    Moreover, the lights support "light curves" based on the position of the sun, configurable for each light independently. When a light is turned on, the app automatically sets the brightness and color temperature based on the time of day. No more seared retinas when you get up in the night to go to the bathroom! And as long as the light stays on, the app adjusts its brightness and temperature every minute based on the sun's current position. Of course, if you adjust the light's brightness yourself, then this auto-adjustment turns off.

* Finally, there are some blueprints to make it easy to use the above features to control lights using remotes:

  * [`blueprints/lightoneer.yaml`](./blueprints/lightoneer.yaml): Allows a button to control one or more lights in "the usual ways"; for example, up/down can turn the light on/off and adjust its brightness, and left/right can adjust its color. Just pick a remote and pick one or more lights or light groups, and everything is set up automatically.

  * [`blueprints/buttoneer.yaml`](./blueprints/buttoneer.yaml): Allows arbitrary actions to be connected to any of a button's events, including double-clicks, repeats when the button is held down, etc.

  * [`blueprints/motioneer.yaml`](./blueprints/motioneer.yaml): Simple setup to allow a motion detector to turn a light on temporarily using the `ahb_target_event`s that are understood by this app.

Note that `hassioneer` is inspired by the [Awesome HA Blueprints](https://epmatt.github.io/awesome-ha-blueprints/) project, and especially its concept of a [Controller-Hooks Ecosystem](https://epmatt.github.io/awesome-ha-blueprints/docs/controllers-hooks-ecosystem). In brief, the idea is that

* An input device (e.g., a remote or motion sensor) generates raw events corresponding to buttons pressed or detected motion;
* A "controller" turns those raw events into standardized, semantically-meaningful events;
* A "hook" turns the standardized events into actions that are semantically meaningful to the entity being controlled (e.g., turn on a light or turn up the music volume).

If you review the features above, you'll see that the button rectifier is a "controller" and the light handler presents a useful interface to an entity. But these components are implemented in Go, which is much more flexible and readable than Home Assistant blueprints. The "interesting" and user-specific step of the configuration, namely, deciding what input devices trigger what automations, is managed in the usual way by Home Assistant and its convenient UI, for example by using the included blueprints.

Some of its blueprints copy heavily from the "Awesome HA Blueprints" project.


## Getting `hassioneer` running

This section is a bit of a disorganized braindump. They "work for me"; hopefully they will at least serve as a jumping off point for you! I accept no responsibility for the accuracy of this information!

### My setup

I use a "Nabu Casa Home Assistant Yellow" running Home Assistant OS. This configuration has support for running "Add-Ons" in Docker containers. That is what I will describe. It's also possible to run `hassioneer` as a free-standing process, even on a different computer, but I have only done that for debugging so I won't go into it.

The devices being controlled are mostly from Ikea, which has an affordable line of Zigbee-based lights, remotes, motion sensors, etc. I'm running these devices directly from Home Assistant, _without_ Ikea's Dirigera hub.

### Terminal access

Various steps here use shell-level access to the Home Assistant appliance.

`ha` is an SSH alias that I have defined in my `.ssh/config`, which logs into the appliance _at the host level_, as user `root`. This connection is made through port 22222.

`hacontainer` is an SSH alias that I have defined in my `.ssh/config`, which attaches _within the Home Assistant container_, as user `root`. It uses the standard SSH port 22. I believe that this depends on the "Terminal & SSH" app. (Technically, it runs within the `app-core-ssh` container.)

Finally, once you have the hassioneer app running, you can get a terminal within the container by logging in at the host level and then running the following docker command:

    docker exec -it app_local_hassioneer /bin/bash

This lets you see the environment that the app is running in.

### Paths

Given the heavy use of containers in Home Assistant OS, the path layout is a little bit confusing. Where you find something depends on the environment that you are in. The following table describes the correspondence between some key paths from the three different points of view:

| SSH at container level           | Within app container | SSH at host level                           | Notes      |
| -------------------------------- | -------------------- | ------------------------------------------- | ---------- |
| `~` == `/root`                   | `/`                  | `/mnt/data/supervisor`                      | [^main]    |
| `~/homeassistant`                | N/A                  | `…/homeassistant`                           |            |
| `~/config`                       | N/A                  | `…/homeassistant`                           | [^gconfig] |
| `~/local_apps`                   | N/A                  | `…/apps/local`                              |            |
| `~/local_apps/hassioneer  `      | N/A                  | `…/apps/local/hassioneer`                   | [^src]     |
| `~/app_configs  `                | N/A                  | `…/app_configs`                             |            |
| `~/app_configs/local_hassioneer` | `/config`            | `…/app_configs/local_hassioneer`            | [^config]  |
| N/A                              | `/data/options.json` | `…/apps/data/local_hassioneer/options.json` | [^options] |

[^main]: The main directory, relative to which the subsequent directories are shown.
[^gconfig]: Home Assistant's global configuration lives here.
[^src]: This is where `hassioneer`'s source code needs to go, given that it's built locally.
[^config]: This is where `hassioneer`'s own-managed config needs to go (i.e., `config/*.yaml` in the source tree). This is exposed to the app via [the `map: app_config` setting](https://contributors.home-assistant.io/apps/reference/configuration/#folders) in the app's top-level `config.yaml` file.
[^options]: The `options` section of `hassioneer`'s top-level `config.yaml` is written here, as JSON. This used to be limited to two levels of maps/lists (maybe that's changed?).

### Installation

I build and install `hassioneer` locally, as follows. The commands are run in the top-level directory of the `hassioneer` project:

1.  Copy the `hassioneer` project (i.e., the source code, including `Dockerfile`) to the Home Assistant device using SSH:

        rsync -avz --delete --exclude=.git --exclude=bin . hacontainer:local_apps/hassioneer

    This only has to be done one time, plus whenever the software changes.

2.  Copy the blueprints to the blueprints directory:

        rsync -avz blueprints/ hacontainer:config/blueprints/automation/

    This only has to be done one time, or when the blueprints change. The blueprints are a convenience feature; they are not an essential part of this project.

3.  Install the scripts from `scripts.yaml`. It's probably easiest to paste them into the Home Assistant UI, as scripts seem all to be stored in a single YAML file on the appliance.

4.  Copy `hassioneer`'s own configuration to the `app_configs/local_hassioneer` directory. Note that this project includes example config files, but you will have to write your own. Assuming that you leave the config files under `config`, you can copy them as follows:

        rsync -avz --delete config/ hacontainer:app_configs/local_hassioneer/

    The `buttons.yaml` file lists the buttons that will be handled by the button rectifier [^not-really]. The `lights.yaml` file defines the light curves that you want to use, and lists the lights that should be controlled by the lights handler along with the light curves that each one should use.

    This step needs to be done whenever the configurations change (e.g., when you add a new light or button).

5.  Restart Home Assistant (or at least have it re-read its configuration), to discover the configuration changes:

    * In the web UI, go to "Settings → Tools" → "Check configuration" to make sure that the new configuration is OK.
    * On the same page, click "Restart" → "Quick reload" to reload the config.

    This step needs to be done at the beginning or whenever you change the configuration files.

6.  Build the `hassioneer` app:

    * Go to "Settings" → "Apps" then click on "Install app" in the bottom-right corner. Click on the three dots menu in the top-right corner of that window, then "Check for updates". That should make "Hassioneer" appear in the "Local apps" section of that page.

    * Click on the "Hassioneer" app, then click on "Build". This will take a while; for me it takes about 7 minutes. It might take longer the first time; I don't remember.

    * You can monitor the build process by going to "Settings" → "System" → "Logs", then in the upper-right corner drop-down select "Supervisor".

7.  Start the app:

    *   Once it is built, click on "Start" on the "Hassioneer" app page.

    You can monitor the logs emitted by the app via the "Logs" link on the same page. Alternatively, you can also download the logs of the currently-running instance of `hassioneer` from the command line by running something like

        ssh ha docker logs app_local_hassioneer

    Note that this command must SSH to _the host level_.

8.  Profit!

    *   Set up "normal" control of lights by remotes in a few easy steps by using the `lightoneer` blueprint.
    *   Set up arbitrary, fancier automations (including double clicks etc.) by using the `buttoneer` blueprint.
    *   Automate turning on lights temporarily based on motion detection by using the `motioneer` blueprint.
    *   Modify the Go code in `hassioneer` itself to add controllers for your own devices or more tricky automations. This seems especially advantageous if you are programming automations that involve long sequences of actions that can be interrupted/modified by asynchronous inputs.

[^not-really]: Actually, currently the button rectifier reacts to _all_ ZHA events that looks like they can from a button, so this file's contents are not actually used. Obviously, this should be improved.

## Support

I made this project public because some people were curious to see how it works. I don't plan to maintain it except to the extent that my own house depends on it. I welcome any feedback or other comments, but make absolutely no promises about reacting. Feel free to copy and modify it.
