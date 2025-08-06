# Atlas Tray

A simple tray service to manage multiple Mushroom Game installations using Go and Wails.

## About

This is a Windows desktop application built with the Wails framework that provides a system tray interface for launching multiple region-version installations of MapleStory from a unified interface.

## Features

- System tray icon with left-click (show/hide) and right-click context menu
- Collapsible, region-segmented GUI for managing installations
- Support for multiple concurrent launches
- Custom icons and configuration for each installation
- Drag-and-drop reordering within regions
- JSON-based configuration management

## Development

This project uses Wails v2 with a React TypeScript frontend and Go backend.

You can configure the project by editing `wails.json`. More information about the project settings can be found here: https://wails.io/docs/reference/project-config

### Live Development

To run in live development mode, run `wails dev` in the project directory. This will run a Vite development server that will provide very fast hot reload of your frontend changes. If you want to develop in a browser and have access to your Go methods, there is also a dev server that runs on http://localhost:34115. Connect to this in your browser, and you can call your Go code from devtools.

### Building

To build a redistributable, production mode package, use `wails build`.

## Configuration

The application uses two configuration files stored in `%APPDATA%/MapleLauncher/`:

- `settings.json`: Application metadata (window state, config path, etc.)
- `config.json`: Installation definitions organized by region

## Platform Support

- Windows only (native .exe icon extraction and system tray support)