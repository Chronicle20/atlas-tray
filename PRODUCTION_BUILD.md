# Production Build Configuration

This document describes the production build optimizations implemented for the MapleStory Launcher.

## Overview

The production build system provides significant optimizations for size, performance, and security while maintaining full development functionality in debug builds.

## Build Commands

### Production Build
```bash
task build:production
```
This command:
- Enables production build tags (`-tags production`)
- Strips debugging information (`-ldflags="-w -s"`)
- Sets Windows GUI mode (`-H windowsgui`)
- Injects version and build date information
- Optimizes binary for size and performance

### Development Build
```bash
task build
```
Standard development build with debugging symbols and verbose logging.

### Package for Distribution
```bash
task package
```
Creates distributable packages (NSIS installer or MSIX) with production optimizations.

## Production Optimizations

### Frontend (Vite Configuration)
- **Code Splitting**: Separates vendor libraries, UI components, and DnD functionality into separate chunks
- **Minification**: Uses esbuild for fast, efficient minification
- **Tree Shaking**: Eliminates unused code from the final bundle
- **Asset Optimization**: Compresses and optimizes static assets
- **Chunk Size Optimization**: Keeps chunk sizes under 1MB for optimal loading

### Backend (Go Build Configuration)
- **Binary Stripping**: Removes debugging symbols (`-w -s`)
- **Path Trimming**: Removes build paths for smaller binaries (`-trimpath`)
- **Build Info**: Disables VCS info to prevent path leaks (`-buildvcs=false`)
- **Version Injection**: Embeds version and build date at compile time
- **Production Tags**: Enables production-specific optimizations

### Build Tags

#### Production Build (`-tags production`)
- Disables debug logging (redirects to `io.Discard`)
- Removes development-specific features
- Optimizes application startup

#### Development Build (default)
- Maintains all logging and debugging features
- Includes development helpers and verbose output

## File Structure

```
build/
├── config.yml              # Main build configuration
├── windows/
│   ├── Taskfile.yml         # Windows-specific build tasks
│   ├── info.json           # Executable metadata
│   └── icon.ico           # Application icon
└── Taskfile.yml            # Common build tasks
```

## Configuration Files

### build/config.yml
- Application metadata (name, version, description)
- Development mode configuration
- Production build settings
- File association definitions

### build/windows/Taskfile.yml
- Windows-specific build flags and optimizations
- NSIS installer configuration
- MSIX package settings
- Executable metadata generation

### frontend/vite.config.ts
- Mode-specific build configurations
- Code splitting and chunk optimization
- Asset handling and compression
- Development vs production settings

## Build Variables

The following variables are injected at build time:
- `main.version`: Application version (from config.yml)
- `main.buildDate`: ISO 8601 build timestamp

## Asset Handling

### Production Assets
Production builds use embedded filesystem (`embed.FS`) with:
- Aggressive caching headers (1 year for static assets)
- Security headers (X-Content-Type-Options, X-Frame-Options)
- GZIP compression support
- Optimized file serving

### Development Assets
Development builds serve assets directly from filesystem for:
- Hot reloading support
- Source map preservation
- Unminified code for debugging

## Bundle Analysis

Production builds generate the following chunks:
- `vendor`: React and core dependencies (~141KB gzipped)
- `ui`: Radix UI components (~45KB gzipped)
- `dnd`: Drag-and-drop functionality (~45KB gzipped)
- `index`: Main application code (~94KB gzipped)
- `assets`: Stylesheets and static files (~21KB gzipped)

Total compressed size: ~346KB

## Security Features

Production builds include:
- Content Security Policy headers
- Frame options to prevent clickjacking
- Content type sniffing protection
- Referrer policy configuration
- Debug information stripping

## Performance Optimizations

### Startup Time
- Reduced logging overhead
- Optimized asset loading
- Minimized JavaScript bundle size

### Memory Usage
- Eliminated debug allocations
- Optimized image handling
- Efficient chunk loading strategy

### Binary Size
- Stripped debugging symbols
- Optimized Go compiler flags
- Embedded asset compression

## Verification

To verify production build optimizations:

1. **Check binary size**: Production builds should be significantly smaller
2. **Verify logging**: Debug logs should not appear in production
3. **Test performance**: Startup time should be noticeably faster
4. **Inspect assets**: Frontend chunks should be minified and compressed

## Troubleshooting

### Build Failures
- Ensure all dependencies are installed (`npm install`)
- Check Go module cache (`go clean -modcache`)
- Verify build environment variables

### Performance Issues
- Check chunk sizes in build output
- Verify asset compression is working
- Monitor memory usage during startup

### Debug Mode Issues
- Ensure development builds preserve debugging features
- Check logging output in development
- Verify hot reloading functionality