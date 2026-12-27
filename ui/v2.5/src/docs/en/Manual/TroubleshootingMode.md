# Troubleshooting mode

Troubleshooting mode disables all plugins and all custom CSS, JavaScript, and locales. It also temporarily sets the log level to `DEBUG`. This is useful when you are experiencing issues with your Stash instance to eliminate the possibility that a plugin or custom code is causing the issue.

Troubleshooting mode is enabled from the Settings page, by clicking the `Troubleshooting mode` button at the bottom left of the page.

When Troubleshooting mode is enabled, a red border and a banner will be displayed to remind you that you are in Troubleshooting mode. To exit Troubleshooting mode, click the `Exit` button in the banner.

## If the web interface can't be used

If a plugin or custom code breaks the web interface, start Stash in Troubleshooting mode instead, in one of these ways:

- Add `--disable-customizations` to the command which starts Stash.
- Set the environment variable `STASH_DISABLE_CUSTOMIZATIONS` to `true`, for example in Docker.

This doesn't change your settings or the log level. Restart Stash without it to exit Troubleshooting mode. If the mode was also turned on in the settings, click `Exit` afterwards.
