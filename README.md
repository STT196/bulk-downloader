# Downpour

Downpour is a Go video and subtitle downloader with a native Windows GUI and CLI.

## Features

- Fetches drama names and available episodes from an HTTPS drama URL
- Downloads selected episodes or all available episodes
- Saves video and subtitles in a drama-named folder
- Supports subtitle language selection
- Uses multiple HTTP range connections per file when the source supports them
- Falls back to a normal single connection when range requests are unavailable
- Derives the API origin from the entered URL so domain changes do not require a code change
- Uses only direct, non-DRM media responses; it does not bypass login, CAPTCHA, or protected streams

## Requirements

- Go 1.25 or newer
- Windows MinGW/GCC for building the native Fyne GUI

The current build uses Qt's MinGW toolchain:

```powershell
$env:CGO_ENABLED = "1"
$env:CC = "C:\Qt\Tools\mingw1310_64\bin\gcc.exe"
$env:Path = "C:\Qt\Tools\mingw1310_64\bin;" + $env:Path
```

## Native GUI

Build and launch the native Windows GUI:

```powershell
go build -ldflags "-H=windowsgui" -o downloader-gui.exe ./cmd/downloader
.\downloader-gui.exe
```

Paste a drama URL, fetch episodes, select episodes, choose a subtitle language and output folder, then start the download. The default connection count is 4 per file.

## CLI

List episodes:

```powershell
go run ./cmd/downloader list --url https://kissasia.be/drama/blossom-in-darkness
```

Download selected episodes:

```powershell
go run ./cmd/downloader download `
  --url https://kissasia.be/drama/blossom-in-darkness `
  --episodes 1,3 `
  --subtitle en `
  --output C:\Downloads\Dramas `
  --connections 8
```

Download all available episodes:

```powershell
go run ./cmd/downloader download `
  --url https://kissasia.be/drama/guardians-of-the-dafeng/ `
  --all `
  --subtitle en `
  --output C:\Downloads\Dramas
```

## Verification

```powershell
go test -p 1 ./...
go vet ./...
```
