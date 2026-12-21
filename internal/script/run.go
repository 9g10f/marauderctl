package script

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"codeberg.org/9g10f/marauderctl/internal/cstructs"
	"codeberg.org/9g10f/marauderctl/internal/logging"
	"github.com/buildkite/shellwords"
)

func IsInInstallDirectory(path string, installDirectory string) (bool, error) {
	installDirectoryAbs, err := filepath.Abs(installDirectory)
	if err != nil {
		return false, fmt.Errorf("IsInInstallDirectory: Unable to get absolute representation of the path: '%v'", installDirectory)
	}

	pathAbs, err := filepath.Abs(path)
	if err != nil {
		return false, fmt.Errorf("IsInInstallDirectory: Unable to get absolute representation of the path: '%v'", path)
	}

	rel, err := filepath.Rel(installDirectoryAbs, pathAbs)
	if err != nil {
		return false, fmt.Errorf("IsInInstallDirectory: Failed to get relative of the paths: '%v' & '%v'", installDirectoryAbs, pathAbs)
	}

	if rel == "." {
		return true, nil
	}

	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false, nil
	}

	return true, nil
}

// Runs the versioned script
func RunScript(script []string, installFlags cstructs.InstallFlags, gameMeta cstructs.GameMeta) error {
	st := time.Now()

	// Log the installation to a file
	logfile, err := logging.GetInstallLogFile(st, gameMeta)
	if err != nil {
		return fmt.Errorf("RunScript: %v", err)
	}
	defer logfile.Close()

	torrentLogger := logging.Logger{
		File:     logfile,
		Location: "torrent",
	}

	unzipLogger := logging.Logger{
		File:     logfile,
		Location: "7z",
	}

	// Resume progress (if the previous installation was exited early)
	progress, err := GetProgress(gameMeta)
	if err != nil {
		progress = 0
	} else {
		installFlags.ResumeLine = progress + 1
	}

	err = WriteProgress(progress, gameMeta)
	if err != nil {
		return fmt.Errorf("RunScript: %v", err)
	}

	for linen, line := range script {
		if linen+1 < installFlags.ResumeLine {
			continue
		}

		command, err := shellwords.SplitPosix(line)
		if err != nil {
			return fmt.Errorf("RunScript: Unable to split command: '%v'", line)
		}

		if len(command) > 0 { // Skip blank lines
			// Allow comments
			if command[0][0] == '#' {
				progress++

				err := WriteProgress(progress, gameMeta)
				if err != nil {
					return fmt.Errorf("RunScript: %v", err)
				}

				continue
			}

			switch command[0] {
			case "set":
				// Variables are handled by ParseScriptVariables
				progress++

				err := WriteProgress(progress, gameMeta)
				if err != nil {
					return fmt.Errorf("RunScript: %v", err)
				}

				continue
			case "download":
				// The download command can take various arguments (URLs), of clearnet, BitTorrent and in the future Tor files
				// It downloads all files onto 'installPath' with the name on the URL
				for i, downloadURL := range command {
					if i == 0 {
						continue
					}

					if installFlags.OutputStyle == "default" {
						fmt.Printf("\r\033[2KDownloading game files ... \t0%% (0 / 0 bytes) @ 0 MiB/s ETA 0:00:00")
					} else if installFlags.OutputStyle == "json" {
						fmt.Printf("\r\033[2K{\"task\": \"Downloading game files\", \"details\": \"Downloading %v\", \"progress\": 0, \"eta\": 0}", downloadURL)
					}

					if strings.HasPrefix(downloadURL, "magnet:") {
						err := DownloadTorrentMagnet(downloadURL, torrentLogger, installFlags, gameMeta)
						if err != nil {
							return fmt.Errorf("RunScript: %v", err)
						}
					} else {
						err := Download(downloadURL, installFlags, gameMeta)
						if err != nil {
							return fmt.Errorf("RunScript: %v", err)
						}
					}

					if installFlags.OutputStyle == "default" {
						fmt.Printf("\r\033[2KDownloading game files ... \t100%% (0 / 0 bytes) @ 0 MiB/s ETA 0:00:00\n")
					} else if installFlags.OutputStyle == "json" {
						fmt.Printf("\r\033[2K{\"task\": \"Downloading game files\", \"details\": \"Downloading %v\", \"progress\": 100, \"eta\": 0}\n", downloadURL)
					}
				}
			case "unzip":
				// The unzip command can take various arguments (paths) and uses 7-Zip (a dependency) to unzip all files
				// The files are unziped directly to their current directory
				for i, rawFilepath := range command {
					if i == 0 {
						continue
					}

					trueFilepath := GetProcessedFilePath(rawFilepath, gameMeta)

					trueFilepathGlob, err := filepath.Glob(trueFilepath)
					if err != nil {
						return fmt.Errorf("RunScript: unzip: Invalid glob syntax: '%v'", trueFilepath)
					}

					if trueFilepathGlob == nil {
						return fmt.Errorf("RunScript: unzip: No matches for glob: '%v'", trueFilepath)
					}

					for _, source := range trueFilepathGlob {
						if !installFlags.Unsafe {
							isInInstallDirectory, err := IsInInstallDirectory(source, gameMeta.GetDirectory())
							if err != nil {
								return fmt.Errorf("RunScript: %v", err)
							}

							if !isInInstallDirectory {
								return fmt.Errorf("RunScript: unzip: Path is outside game directory: '%v'", source)
							}
						}

						if installFlags.OutputStyle == "default" {
							fmt.Printf("\r\033[2KUnzipping game files ... \t0%% @ 0 %%/s ETA 0:00:00")
						} else if installFlags.OutputStyle == "json" {
							fmt.Printf("\r\033[2K{\"task\": \"Unzipping game files\", \"details\": \"Unzipping %v\", \"progress\": 0, \"eta\": 0}", source)
						}

						err := Unzip(source, unzipLogger, installFlags)
						if err != nil {
							return fmt.Errorf("RunScript: %v", err)
						}

						if installFlags.OutputStyle == "default" {
							fmt.Printf("\r\033[2KUnzipping game files ... \t100%% @ 0 %%/s ETA 0:00:00\n")
						} else if installFlags.OutputStyle == "json" {
							fmt.Printf("\r\033[2K{\"task\": \"Unzipping game files\", \"details\": \"Unzipping %v\", \"progress\": 100, \"eta\": 0}\n", source)
						}
					}
				}
			case "rm":
				// The rm command can take various arguments (paths) and removes all files/directories
				for i, rawFilepath := range command {
					if i == 0 {
						continue
					}

					trueFilepath := GetProcessedFilePath(rawFilepath, gameMeta)

					trueFilepathGlob, err := filepath.Glob(trueFilepath)
					if err != nil {
						return fmt.Errorf("RunScript: rm: Invalid glob syntax: '%v'", trueFilepath)
					}

					if trueFilepathGlob == nil {
						return fmt.Errorf("RunScript: rm: No matches for glob: '%v'", trueFilepath)
					}

					for _, source := range trueFilepathGlob {
						if !installFlags.Unsafe {
							isInInstallDirectory, err := IsInInstallDirectory(source, gameMeta.GetDirectory())
							if err != nil {
								return fmt.Errorf("RunScript: rm: %v", err)
							}

							if !isInInstallDirectory {
								return fmt.Errorf("RunScript: rm: Path is outside game directory: '%v'", source)
							}
						}

						if installFlags.OutputStyle == "default" {
							fmt.Printf("\r\033[2KRemoving files ... \t0%% (0 / 0 bytes) @ 0 MiB/s ETA 0:00:00")
						} else if installFlags.OutputStyle == "json" {
							fmt.Printf("\r\033[2K{\"task\": \"Removing files\", \"details\": \"Removing %v\", \"progress\": 0, \"eta\": 0}", source)
						}

						err := os.RemoveAll(source)
						if err != nil {
							return fmt.Errorf("RunScript: rm: Unable to remove path: %v", err)
						}

						if installFlags.OutputStyle == "default" {
							fmt.Printf("\r\033[2KRemoving files ... \t100%% (0 / 0 bytes) @ 0 MiB/s ETA 0:00:00\n")
						} else if installFlags.OutputStyle == "json" {
							fmt.Printf("\r\033[2K{\"task\": \"Removing files\", \"details\": \"Removing %v\", \"progress\": 100, \"eta\": 0}\n", source)
						}
					}
				}
			case "rsynca":
				// The rsynca command can take various pairs of arguments (path|path) separated by the '|' character and merges two folders overwriting the second one (destination)
				// It runs very similar to 'rsync -a', but we decided not to include rsync as a dependency for Windows users
				for i, rawFilepaths := range command {
					if i == 0 {
						continue
					}

					rawFilepathSource := strings.Split(rawFilepaths, "|")[0]
					rawFilepathDestination := strings.Split(rawFilepaths, "|")[1]

					filepathSource := GetProcessedFilePath(rawFilepathSource, gameMeta)
					filepathDestination := GetProcessedFilePath(rawFilepathDestination, gameMeta)

					filepathSourceGlob, err := filepath.Glob(filepathSource)
					if err != nil {
						return fmt.Errorf("RunScript: rsynca: Invalid glob syntax: '%v'", filepathSource)
					}

					if filepathSourceGlob == nil {
						return fmt.Errorf("RunScript: rsynca: No matches for glob: '%v'", filepathSource)
					}

					filepathDestinationGlob, err := filepath.Glob(filepathDestination)
					if err != nil {
						return fmt.Errorf("RunScript: rsynca: Invalid glob syntax: '%v'", filepathDestination)
					}

					if filepathDestinationGlob == nil {
						return fmt.Errorf("RunScript: rsynca: No matches for glob: '%v'", filepathDestination)
					}

					if len(filepathDestinationGlob) != 1 {
						return fmt.Errorf("RunScript: rsynca: More than one destination for glob: '%v'", filepathDestination)
					}

					sources := filepathSourceGlob
					destination := filepathDestinationGlob[0]

					for _, source := range sources {
						if !installFlags.Unsafe {
							isInInstallDirectory, err := IsInInstallDirectory(source, gameMeta.GetDirectory())
							if err != nil {
								return fmt.Errorf("RunScript: %v", err)
							}

							if !isInInstallDirectory {
								return fmt.Errorf("RunScript: rsynca: Path is outside game directory: '%v'", source)
							}

							isInInstallDirectory, err = IsInInstallDirectory(destination, gameMeta.GetDirectory())
							if err != nil {
								return fmt.Errorf("RunScript: %v", err)
							}

							if !isInInstallDirectory {
								return fmt.Errorf("RunScript: rsynca: Path is outside game directory: '%v'", destination)
							}
						}

						if installFlags.OutputStyle == "default" {
							fmt.Printf("\r\033[2KPatching game files ... \t0%% (0 / 0 bytes) @ 0 MiB/s ETA 0:00:00")
						} else if installFlags.OutputStyle == "json" {
							fmt.Printf("\r\033[2K{\"task\": \"Patching game files\", \"details\": \"Patching %v on %v\", \"progress\": 0, \"eta\": 0}", source, destination)
						}

						err := RsyncA(source, destination)
						if err != nil {
							return fmt.Errorf("RunScript: %v", err)
						}

						if installFlags.OutputStyle == "default" {
							fmt.Printf("\r\033[2KPatching game files ... \t100%% (0 / 0 bytes) @ 0 MiB/s ETA 0:00:00\n")
						} else if installFlags.OutputStyle == "json" {
							fmt.Printf("\r\033[2K{\"task\": \"Patching game files\", \"details\": \"Patching %v on %v\", \"progress\": 100, \"eta\": 0}\n", source, destination)
						}
					}
				}
			case "mv":
				// The mv command can take various pairs of arguments (path|path) separated by the '|' character and moves a file or a directory
				// Mostly identical to the Unix mv command
				for i, rawFilepaths := range command {
					if i == 0 {
						continue
					}

					rawFilepathSource := strings.Split(rawFilepaths, "|")[0]
					rawFilepathDestination := strings.Split(rawFilepaths, "|")[1]

					filepathSource := GetProcessedFilePath(rawFilepathSource, gameMeta)
					filepathDestination := GetProcessedFilePath(rawFilepathDestination, gameMeta)

					filepathSourceGlob, err := filepath.Glob(filepathSource)
					if err != nil {
						return fmt.Errorf("RunScript: mv: Invalid glob syntax: '%v'", filepathSource)
					}

					if filepathSourceGlob == nil {
						return fmt.Errorf("RunScript: mv: No matches for glob: '%v'", filepathSource)
					}

					filepathDestinationGlob, err := filepath.Glob(filepathDestination)
					if err != nil {
						return fmt.Errorf("RunScript: mv: Invalid glob syntax: '%v'", filepathDestination)
					}

					if filepathDestinationGlob == nil {
						return fmt.Errorf("RunScript: mv: No matches for glob: '%v'", filepathDestination)
					}

					if len(filepathDestinationGlob) != 1 {
						return fmt.Errorf("RunScript: mv: More than one destination for glob: '%v'", filepathDestination)
					}

					sources := filepathSourceGlob
					destination := filepathDestinationGlob[0]

					destinationInfo, err := os.Stat(destination)
					if os.IsNotExist(err) {
						if !installFlags.Unsafe {
							isInInstallDirectory, err := IsInInstallDirectory(sources[0], gameMeta.GetDirectory())
							if err != nil {
								return fmt.Errorf("RunScript: %v", err)
							}

							if !isInInstallDirectory {
								return fmt.Errorf("RunScript: mv: Path is outside game directory: '%v'", sources[0])
							}

							isInInstallDirectory, err = IsInInstallDirectory(destination, gameMeta.GetDirectory())
							if err != nil {
								return fmt.Errorf("RunScript: %v", err)
							}

							if !isInInstallDirectory {
								return fmt.Errorf("RunScript: mv: Path is outside game directory: '%v'", destination)
							}
						}

						if installFlags.OutputStyle == "default" {
							fmt.Printf("\r\033[2KMoving files ... \t0%% (0 / 0 bytes) @ 0 MiB/s ETA 0:00:00")
						} else if installFlags.OutputStyle == "json" {
							fmt.Printf("\r\033[2K{\"task\": \"Moving files\", \"details\": \"Moving %v to %v\", \"progress\": 0, \"eta\": 0}", sources[0], destination)
						}

						err := os.Rename(sources[0], destination)
						if err != nil {
							return fmt.Errorf("RunScript: mv: Unable to rename paths: '%v' -> '%v': %v", sources[0], destination, err)
						}

						if installFlags.OutputStyle == "default" {
							fmt.Printf("\r\033[2KMoving files ... \t100%% (0 / 0 bytes) @ 0 MiB/s ETA 0:00:00\n")
						} else if installFlags.OutputStyle == "json" {
							fmt.Printf("\r\033[2K{\"task\": \"Moving files\", \"details\": \"Moving %v to %v\", \"progress\": 100, \"eta\": 0}\n", sources[0], destination)
						}

						continue
					} else if err != nil {
						return fmt.Errorf("RunScript: mv: Unable to inspect path: '%v'", destination)
					}

					if !destinationInfo.IsDir() {
						return fmt.Errorf("RunScript: mv: Destination is not a directory")
					}

					for _, source := range sources {
						target := filepath.Join(destination, filepath.Base(source))

						if !installFlags.Unsafe {
							isInInstallDirectory, err := IsInInstallDirectory(source, gameMeta.GetDirectory())
							if err != nil {
								return fmt.Errorf("RunScript: %v", err)
							}

							if !isInInstallDirectory {
								return fmt.Errorf("RunScript: mv: Path is outside game directory: '%v'", source)
							}

							isInInstallDirectory, err = IsInInstallDirectory(target, gameMeta.GetDirectory())
							if err != nil {
								return fmt.Errorf("RunScript: %v", err)
							}

							if !isInInstallDirectory {
								return fmt.Errorf("RunScript: mv: Path is outside game directory: '%v'", target)
							}
						}

						if installFlags.OutputStyle == "default" {
							fmt.Printf("\r\033[2KMoving files ... \t0%% (0 / 0 bytes) @ 0 MiB/s ETA 0:00:00")
						} else if installFlags.OutputStyle == "json" {
							fmt.Printf("\r\033[2K{\"task\": \"Moving files\", \"details\": \"Moving %v to %v\", \"progress\": 0, \"eta\": 0}", source, target)
						}

						err = os.Rename(source, target)
						if err != nil {
							return fmt.Errorf("RunScript: mv: Unable to rename paths: '%v' -> '%v': %v", source, target, err)
						}

						if installFlags.OutputStyle == "default" {
							fmt.Printf("\r\033[2KMoving files ... \t100%% (0 / 0 bytes) @ 0 MiB/s ETA 0:00:00\n")
						} else if installFlags.OutputStyle == "json" {
							fmt.Printf("\r\033[2K{\"task\": \"Moving files\", \"details\": \"Moving %v to %v\", \"progress\": 100, \"eta\": 0}\n", source, target)
						}
					}
				}
			}
		}

		progress++

		err = WriteProgress(progress, gameMeta)
		if err != nil {
			return fmt.Errorf("RunScript: %v", err)
		}
	}

	return nil
}
