package env

import "os"

func init() {
	// Set torrent setting to close mapped files
	_, ok := os.LookupEnv("TORRENT_STORAGE_DEFAULT_FILE_IO")
	if !ok {
		os.Setenv("TORRENT_STORAGE_DEFAULT_FILE_IO", "classic")
	}
}
