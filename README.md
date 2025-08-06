# MapleStory Launcher

A Windows desktop application built with Go and Wails that provides a system tray interface for launching multiple region-version installations of MapleStory from a unified interface.

## Table of Contents

- [Features](#features)
- [Installation](#installation)
- [Usage](#usage)
- [Configuration](#configuration)
- [Development](#development)
  - [CI/CD Pipeline](#cicd-pipeline)
- [Platform Support](#platform-support)
- [Troubleshooting](#troubleshooting)

## Features

### Core Functionality
- **System Tray Integration**: Runs in background with tray icon
  - Left-click: Show/hide main window
  - Right-click: Context menu (Open Launcher, Exit)
- **Region-Based Organization**: Collapsible, alphabetically sorted regions
- **Installation Management**: Add, edit, delete installation entries
- **Concurrent Launching**: Support multiple versions and instances simultaneously
- **Custom Icons**: Upload PNG icons or extract from executables (32x32 display)
- **Drag-and-Drop**: Reorder entries within regions with persistence
- **Window State Management**: Remembers size, position, and minimize-to-tray preference

### User Interface
- Clean, modern React frontend with Tailwind CSS
- Scrollable installation list with visual feedback
- Modal dialogs for CRUD operations
- Icon display with fallback system
- Responsive design optimized for desktop use

## Installation

### Prerequisites
- Windows 10 or later (64-bit recommended)
- Administrative privileges for initial installation (if using installer)

### Download and Install

#### Option 1: Standalone Executable
1. Download the latest `atlas-tray.exe` from the [Releases](../../releases) page
2. Create a folder for the application (e.g., `C:\Program Files\MapleStory Launcher\`)
3. Place the executable in your chosen folder
4. Run `atlas-tray.exe` to start the application

#### Option 2: Build from Source
See [Development](#development) section for building instructions.

### First Run
On first launch, the application will:
1. Create configuration directory at `%APPDATA%\MapleLauncher\`
2. Initialize default `settings.json` and `config.json` files
3. Display the main window for initial setup
4. Create system tray icon

## Usage

### Basic Operations

#### Adding an Installation
1. Right-click tray icon → "Open Launcher" (or left-click if window is hidden)
2. Click "Add Installation" or use the + button
3. Fill out the dialog:
   - **Region**: Select existing or enter new region name
   - **Name**: Display name for this installation (e.g., "v97", "1.2.347")
   - **Executable Path**: Browse to your MapleStory.exe file
   - **Custom Icon**: (Optional) Upload a PNG icon
   - **Arguments**: (Optional) Command-line arguments (e.g., "-windowed")
4. Click "Save" to add the installation

#### Launching a Game
- Click any installation entry in the main window
- Or double-click for immediate launch
- Multiple instances can be launched concurrently

#### Editing an Installation
1. Right-click on an installation entry
2. Select "Edit" from the context menu
3. Modify any field including region assignment
4. Click "Save" to apply changes

#### Deleting an Installation
1. Right-click on an installation entry
2. Select "Delete" from the context menu
3. Confirm deletion in the dialog
4. Empty regions are automatically removed

#### Reordering Installations
- Drag and drop entries within the same region
- Order is automatically saved to configuration
- Cross-region dragging is not supported

#### Managing Regions
- **Rename**: Right-click region header → "Rename Region"
- **Auto-cleanup**: Empty regions are automatically deleted
- **Sorting**: Regions are always sorted alphabetically

### System Tray Behavior
- **Left-click**: Toggle main window visibility
- **Right-click**: Show context menu
  - "Open Launcher": Show main window
  - "Exit": Close application completely
- **Window Close**: Minimizes to tray (configurable in settings)

### Keyboard Shortcuts
- `Ctrl+N`: Add new installation
- `F5`: Refresh configuration
- `Escape`: Close dialogs or minimize window

## Configuration

The application uses two JSON configuration files stored in `%APPDATA%\MapleLauncher\`:

### settings.json
Application metadata and preferences:

```json
{
  "configPath": "C:\\Users\\Username\\AppData\\Roaming\\MapleLauncher\\config.json",
  "window": {
    "x": 100,
    "y": 100,
    "width": 800,
    "height": 600
  },
  "minimizeToTrayOnClose": true
}
```

**Fields:**
- `configPath`: Full path to the installations configuration file
- `window`: Last saved window position and dimensions
- `minimizeToTrayOnClose`: Whether closing minimizes to tray vs exits (default: true)

### config.json
Installation definitions organized by region:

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

**Entry Fields:**
- `name`: Display name shown in the launcher
- `path`: Full path to the executable file
- `icon`: (Optional) Path to custom PNG icon file
- `args`: (Optional) Command-line arguments passed to the executable

### Manual Configuration
Both files can be manually edited while the application is closed. The application will reload configuration on startup and validate file integrity.

## Development

This project uses Wails v3 alpha with a React TypeScript frontend and Go backend.

### Prerequisites
- [Go 1.21+](https://golang.org/dl/)
- [Node.js 18+](https://nodejs.org/) with npm
- [Wails CLI v3](https://v3alpha.wails.io/getting-started/installation/)

### Setup
1. Clone the repository:
   ```bash
   git clone <repository-url>
   cd atlas-tray
   ```

2. Install Go dependencies:
   ```bash
   go mod tidy
   ```

3. Install frontend dependencies:
   ```bash
   cd frontend
   npm install
   cd ..
   ```

### Development Commands

#### Live Development
Run with hot reload and development server:
```bash
wails dev
```

This starts:
- Vite development server with hot module replacement
- Development server at http://localhost:34115 for browser testing
- Live Go backend recompilation

#### Building for Production
Create a distributable executable:
```bash
wails build
```

Output will be in the `build/bin/` directory.

#### Testing
Run Go unit tests:
```bash
go test ./...
```

Run frontend tests:
```bash
cd frontend
npm test
cd ..
```

#### Code Formatting
Format Go code:
```bash
go fmt ./...
```

Format TypeScript/React code:
```bash
cd frontend
npm run format
cd ..
```

### CI/CD Pipeline

This project uses GitHub Actions for continuous integration and deployment:

#### Pull Request Validation
- **Workflow**: `.github/workflows/ci.yml`
- **Triggers**: Pull requests to `main`/`master` branches
- **Actions**:
  - Install Go 1.21+ and Node.js 18+
  - Install dependencies and Wails CLI
  - Run all tests (Go backend + frontend)
  - Check code formatting (`gofmt`, `go vet`)
  - Test build compilation
  - Upload build artifacts for verification

#### Release Process
- **Workflow**: `.github/workflows/release.yml`
- **Triggers**: 
  - Git tags matching `v*` pattern (e.g., `v1.0.0`)
  - Manual workflow dispatch
- **Actions**:
  - Run full test suite
  - Build optimized release binary
  - Generate checksums (SHA256)
  - Create GitHub release with changelog
  - Upload signed binaries and checksums

#### Creating a Release
1. **Tag a release**:
   ```bash
   git tag v1.0.0
   git push origin v1.0.0
   ```

2. **Or trigger manually** via GitHub Actions web interface

3. **Release artifacts** will be automatically uploaded to the GitHub Releases page:
   - `atlas-tray-v1.0.0-windows-amd64.exe` - Main executable
   - `atlas-tray-v1.0.0-windows-amd64.exe.sha256` - Checksum file

#### Branch Protection
It's recommended to enable branch protection rules for `main`/`master`:
- Require pull request reviews
- Require status checks to pass (CI workflow)
- Require branches to be up to date before merging

### Project Structure
```
atlas-tray/
├── app.go                 # Main application interface
├── main.go               # Application entry point
├── internal/             # Go backend packages
│   ├── config/          # Configuration management
│   ├── icon/            # Icon extraction utilities
│   ├── launcher/        # Process launching
│   └── tray/            # System tray management
├── frontend/            # React TypeScript frontend
│   ├── src/
│   │   ├── components/  # React components
│   │   ├── services/    # API communication
│   │   └── types/       # TypeScript definitions
│   └── dist/           # Built frontend assets
└── build/              # Build output directory
```

### Architecture Notes

#### Backend (Go)
- **app.go**: Exposes API methods to the frontend
- **config/**: Handles JSON file operations and validation
- **icon/**: Extracts icons from executables using Windows APIs
- **launcher/**: Manages child process execution
- **tray/**: System tray integration with context menus

#### Frontend (React + TypeScript)
- **Components**: Modular React components with TypeScript
- **Tailwind CSS**: Utility-first styling framework
- **Wails Runtime**: Communication bridge to Go backend
- **Vite**: Fast development server and build tool

#### Communication
- Frontend calls Go methods through Wails runtime bindings
- Automatic TypeScript definitions generated from Go structs
- Event-driven updates for configuration changes

## Platform Support

### Windows (Primary Target)
- **Requirements**: Windows 10 or later
- **Features**: Full functionality including:
  - Native executable icon extraction
  - System tray integration
  - File dialogs and system notifications
  - Windows-style UI patterns

### Cross-Platform Considerations
While the application is designed for Windows, the core architecture could support other platforms with modifications:
- **macOS**: Would require menu bar implementation instead of system tray
- **Linux**: Would need X11/Wayland system tray integration

Currently, only Windows builds are tested and supported.

## Troubleshooting

### Common Issues

#### Application Won't Start
1. **Missing dependencies**: Ensure all Visual C++ redistributables are installed
2. **Antivirus blocking**: Add atlas-tray.exe to antivirus whitelist
3. **Permissions**: Try running as administrator once, then normally
4. **Corrupted config**: Delete `%APPDATA%\MapleLauncher\` folder to reset

#### Configuration Problems
1. **Invalid JSON**: Use a JSON validator to check `config.json` syntax
2. **File paths**: Ensure all executable paths use forward slashes or escaped backslashes
3. **Missing files**: Verify all referenced executables and icons exist
4. **Permissions**: Ensure write access to `%APPDATA%\MapleLauncher\`

#### Launch Failures
1. **Executable not found**: Verify the path in the installation entry
2. **Missing dependencies**: Ensure game files are complete and properly installed
3. **Admin privileges**: Some games may require elevated permissions
4. **Conflicting processes**: Close other instances or conflicting software

#### Icon Issues
1. **Custom icons not showing**: Ensure PNG format and reasonable file size (<1MB)
2. **Extraction failures**: Some executables don't contain extractable icons
3. **Display problems**: Icons are resized to 32x32, original aspect ratio may change

### Debug Mode
For troubleshooting, you can run the development version which provides console output:
```bash
wails dev
```

Check the console for detailed error messages and stack traces.

### Reporting Issues
When reporting bugs, please include:
1. Windows version and architecture (32/64-bit)
2. Application version or build date
3. Contents of `%APPDATA%\MapleLauncher\settings.json` (remove personal paths)
4. Steps to reproduce the issue
5. Any error messages or screenshots

For feature requests or bug reports, please use the [GitHub Issues](../../issues) page.

---

## License

This project is licensed under the MIT License - see the LICENSE file for details.

## Contributing

Contributions are welcome! Please read the contributing guidelines and submit pull requests for any improvements.

## Acknowledgments

- Built with [Wails](https://wails.io) - Go + Web frontend framework
- Icons and UI components styled with [Tailwind CSS](https://tailwindcss.com)
- React frontend for modern, responsive user interface