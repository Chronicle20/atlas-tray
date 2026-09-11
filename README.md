# MapleStory Launcher

A modern desktop application for managing and launching multiple MapleStory installations across different regions and versions. Built with Wails v3, React, and Tailwind CSS.

## Features

- **System Tray Integration**: Runs quietly in the background with easy access via system tray
- **Multi-Region Support**: Organize installations by region (NA, KMS, etc.) with automatic alphabetical sorting
- **Version Management**: Launch multiple versions and instances concurrently
- **Drag & Drop Reordering**: Reorganize installations within regions with persistence
- **Icons**: The executable's own icon on each row, or a custom PNG you upload
- **Command Line Arguments**: Configure launch parameters for each installation
- **Window State Persistence**: Remembers window size, position, and visibility preferences
- **Configuration Management**: Human-readable JSON configuration with automatic validation

## System Requirements

- **Platform**: Windows only
- **Go**: 1.24+ (for development)
- **Node.js**: 18+ with npm (for frontend development)

## Installation

### Option 1: Download Pre-built Executable
1. Download the latest `atlas-tray.exe` from the [Releases](https://github.com/Chronicle20/atlas-tray/releases) page
2. Place the executable in your desired location
3. Run `atlas-tray.exe` to start the application

### Option 2: Build from Source

#### Prerequisites
1. Install [Go 1.24+](https://golang.org/dl/)
2. Install [Node.js 18+](https://nodejs.org/)
3. Install [Wails v3](https://v3.wails.io/getting-started/installation/):
   ```bash
   go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-alpha.24 # keep in step with WAILS_VERSION in .github/workflows/
   ```

#### Build Steps
1. Clone the repository:
   ```bash
   git clone https://github.com/Chronicle20/atlas-tray.git
   cd atlas-tray
   ```

2. Install frontend dependencies:
   ```bash
   cd frontend
   npm install
   cd ..
   ```

3. Build for production:
   ```bash
   task build PRODUCTION=true
   ```
   The executable will be created in the `bin/` directory.

## Development

### Running in Development Mode
```bash
wails3 dev
```
This starts the application with hot-reloading for both frontend and backend changes.

### Running Tests
```bash
# Run all Go tests. The dev tag is required: the default (production) build
# embeds frontend/dist, which only exists after a frontend build.
go test -tags=dev ./... -count=1

# Run specific test suites
go test -tags=dev ./config -count=1
go test -tags=dev ./launcher -count=1
go test -tags=dev ./validation -count=1
```

## Usage

### First Launch
1. Start the application - it will appear in your system tray
2. Left-click the tray icon to open the main window
3. The application will create default configuration files at:
   - Settings: `%APPDATA%\MapleLauncher\settings.json`
   - Installations: `%APPDATA%\MapleLauncher\config.json`

### Adding Installations
1. Open the main window
2. Click "Add Installation" 
3. Fill out the form:
   - **Region**: Choose existing region or create new one
   - **Name**: Display name for this installation (e.g., "v97", "1.2.347")
   - **Executable Path**: Browse and select the MapleStory.exe file
   - **Arguments** (optional): Command line arguments (e.g., "-windowed")
   - **Custom Icon** (optional): Upload a PNG file for custom icon
4. Click "Save" to add the installation

### Managing Installations
- **Launch**: Click any installation item to launch that version
- **Edit**: Right-click an installation and select "Edit" to modify settings
- **Delete**: Right-click an installation and select "Delete" (with confirmation)
- **Reorder**: Drag and drop installations within the same region
- **Rename Region**: Right-click a region header and select "Rename"

### System Tray Controls
- **Left-click**: Show/hide main window
- **Right-click**: Context menu with options:
  - "Open Launcher": Show main window
  - "Exit": Close application completely

### Window Behavior
- **Closing the window**: Minimizes to tray (configurable in settings)
- **Window state**: Size and position are automatically saved and restored
- **Multiple launches**: Supports running multiple instances simultaneously

## Configuration

### Settings File (`%APPDATA%\MapleLauncher\settings.json`)
```json
{
  "configPath": "C:\\Users\\Username\\AppData\\Roaming\\MapleLauncher\\config.json",
  "window": {
    "x": 100,
    "y": 100,
    "width": 800,
    "height": 600
  },
  "minimizeToTrayOnClose": true,
  "minimizeToTray": true
}
```

### Installation Configuration (`%APPDATA%\MapleLauncher\config.json`)
```json
{
  "NA": [
    {
      "name": "v90",
      "path": "C:\\Games\\MapleStory\\NA\\v90\\MapleStory.exe",
      "icon": "C:\\Icons\\v90.png",
      "args": "-windowed"
    },
    {
      "name": "v97",
      "path": "C:\\Games\\MapleStory\\NA\\v97\\MapleStory.exe"
    }
  ],
  "KMS": [
    {
      "name": "v1.2.347",
      "path": "C:\\Games\\MapleStory\\KMS\\1.2.347\\MapleStory.exe"
    }
  ]
}
```

### Configuration Fields

#### Settings
- `configPath`: Full path to the installations configuration file
- `window`: Saved window state (position and size)
- `minimizeToTrayOnClose`: Whether closing the window minimizes to tray
- `minimizeToTray`: Whether pressing the minimize button hides the window to the
  tray instead of the taskbar. Defaults to `true`; independent of
  `minimizeToTrayOnClose`, so either can be turned off on its own. Editable only
  by hand — there is no settings UI for it.

#### Installation Entry
- `name`: Display name for the installation
- `path`: Full path to the executable file
- `icon` (optional): Path to custom PNG icon file
- `args` (optional): Command line arguments to pass to the executable

## Error Handling

### Common Issues

**Launch Failure**: If an executable fails to launch:
- Check that the path is correct and the file exists
- Verify the executable has proper permissions
- Check that any specified arguments are valid

**Configuration Corruption**: If configuration becomes corrupted:
- Delete `settings.json` and `config.json` to reset to defaults
- The application will recreate default configuration files

**Tray Icon Issues**: If the tray icon doesn't appear:
- Restart the application
- Check Windows notification area settings
- Ensure the application isn't blocked by antivirus software

### Logging
The application logs important events to the console during development. For production builds, check Windows Event Viewer for application errors.

## Architecture

### Technology Stack
- **Backend**: Go 1.24+ with Wails v3 framework
- **Frontend**: React 18 with TypeScript
- **Styling**: Tailwind CSS v4 with ShadCn UI components
- **Build System**: Vite for frontend, Wails for cross-compilation
- **Icons**: Each entry shows a 32x32 icon — the custom PNG if one is
  configured, otherwise the icon extracted from the target executable via
  `ExtractIconExW`. Extraction is Windows-only; on other platforms the
  extractor returns an error and the row shows a neutral glyph. Extracted
  icons are cached and re-extracted when the executable's mtime or size
  changes.

### Project Structure
```
atlas-tray/
├── app.go                    # Main application logic and API bindings
├── main.go                   # Application entry point
├── config/                   # Configuration management
│   ├── config.go            # Installation configuration
│   ├── settings.go          # Application settings
│   ├── models.go            # Data models and validation
│   └── migration.go         # Configuration migration logic
├── launcher/                 # Game launching and process management
│   └── manager.go           # Installation launcher and process handling
├── tray/                     # System tray integration
│   └── tray.go              # Tray icon and menu management
├── icons/                    # Icon extraction and management
│   ├── extractor.go         # Precedence, cache, data-URL framing (platform-neutral)
│   ├── extractor_windows.go # win32 icon extraction (ExtractIconExW)
│   ├── extractor_other.go   # Non-Windows stub; errors rather than fakes
│   └── scale.go             # Aspect-preserving scale to 32x32
├── validation/               # Input validation and error handling
│   └── validation.go        # Form validation and error messages
├── frontend/                 # React frontend application
│   ├── src/
│   │   ├── App.tsx          # Main application component
│   │   ├── components/      # UI components
│   │   │   ├── RegionSection.tsx       # Collapsible region display
│   │   │   ├── InstallationItem.tsx    # Individual installation item
│   │   │   ├── AddEntryDialog.tsx      # Add installation dialog
│   │   │   ├── EditEntryDialog.tsx     # Edit installation dialog
│   │   │   ├── DeleteEntryDialog.tsx   # Delete confirmation dialog
│   │   │   ├── RenameRegionDialog.tsx  # Region rename dialog
│   │   │   └── ui/                     # ShadCn UI components
│   │   ├── hooks/           # React hooks (toast notifications)
│   │   └── lib/             # Utilities and validation helpers
│   ├── package.json         # Frontend dependencies
│   └── vite.config.ts       # Vite build configuration
├── build/                    # Wails build config, Windows resources, packaging
│   └── config.yml           # Wails project configuration
├── docs/                     # Reference docs, task specs, review artifacts
├── scripts/                  # Manual verification scripts (Windows/first-run)
├── Taskfile.yml              # Build, dev and packaging tasks
└── go.mod                    # Go module dependencies
```

## Contributing

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Make your changes
4. Run tests (`go test -tags=dev ./... -count=1`)
5. Commit your changes (`git commit -m 'Add amazing feature'`)
6. Push to the branch (`git push origin feature/amazing-feature`)
7. Open a Pull Request

### Development Guidelines
- Follow Go conventions and formatting (`go fmt`)
- Add tests for new functionality
- Update documentation for user-facing changes
- Ensure cross-platform compatibility considerations for Windows

## Dependency Updates

Dependencies are managed by [Renovate](https://docs.renovatebot.com/), configured
in `.github/renovate.json`. It opens PRs against `go.mod`, `frontend/package.json`,
and the GitHub Actions workflows on a weekly schedule (Monday before 6am, US
Eastern), tracked on the repository's dependency dashboard issue.

**Merges itself once CI is green:**

- GitHub Actions digest, patch, and minor bumps.
- npm `devDependencies` patch and minor bumps.
- npm runtime patch bumps, batched into a single PR.

**Always waits for a human:**

- Every major version bump, in every ecosystem.
- Minor bumps to `react`, `react-dom`, `tailwindcss`, `@tailwindcss/vite`, and
  `@dnd-kit/*`. There is no frontend test runner — `tsc` will not catch a
  drag-and-drop or layout regression.
- **Any `github.com/wailsapp/wails/v3` bump.** These arrive labelled
  `wails-alpha` in their own PR. Wails v3 is pre-1.0 and its API changes between
  alpha releases. CI proves only that the code compiles and the unit tests pass;
  it cannot tell you whether the tray icon renders, the window opens and
  restores, or an installation actually launches. **Check those three things on
  Windows before merging.**

### `WAILS_VERSION`, `go.mod` and `@wailsio/runtime` must agree

Three places name a Wails version, and all three have to be the same one:

- the `wails3` CLI (`WAILS_VERSION`), which generates the TypeScript bindings
  and the Windows `.syso` resource;
- `go.mod`, which pins the `wails/v3` library the binary compiles against;
- `@wailsio/runtime` in `frontend/package.json`, the JavaScript half of the
  same IPC protocol as that library.

A CLI/library mismatch gives you bindings from one release against a binary
from another. A runtime/library mismatch is worse, because nothing about it
fails at build time: alpha.66 resolved a binding call only when Go invoked
`window._wails.callResultHandler` via ExecJS, while beta.20 returns the result
in the HTTP response and never calls that handler. Pair the two and every
bound-method promise stays pending forever — the request succeeds, nothing
rejects, no error reaches the UI, and the app simply hangs on its first loading
state. That shipped in a release build once already.

The CLI version lives in exactly one place per workflow — the `WAILS_VERSION`
entry in the `env:` block of `.github/workflows/main-build.yml` and
`.github/workflows/pr-build.yml`. Every `go install ...wails3@` line references
it, a Renovate custom manager bumps it in the same PR as the `go.mod`
requirement, and `.github/scripts/verify-wails-version.sh` fails the build on a
mismatch or on an empty value.

`@wailsio/runtime` is an **exact** version, never a range or a dist-tag: `npm
ci` installs whatever the lockfile holds, so a floating spec lets the two halves
drift apart silently between lockfile regenerations. The same script asserts
both the declared spec and the locked version against `go.mod`, and Renovate
carries the package in the `wails v3` group so it bumps in that one PR.

If you bump Wails by hand, change `go.mod`, both `WAILS_VERSION` entries **and**
`@wailsio/runtime` (then refresh `frontend/package-lock.json`). CI will stop you
if you forget.

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## Support

- **Issues**: Report bugs and request features via [GitHub Issues](https://github.com/Chronicle20/atlas-tray/issues)
- **Discussions**: Join conversations in [GitHub Discussions](https://github.com/Chronicle20/atlas-tray/discussions)
- **Documentation**: Visit the [Wiki](https://github.com/Chronicle20/atlas-tray/wiki) for additional guides

## Acknowledgments

- Built with [Wails v3](https://v3.wails.io/) - Go + Web frontend framework
- UI components powered by [ShadCn UI](https://ui.shadcn.com/)
- Icons provided by [Lucide React](https://lucide.dev/)