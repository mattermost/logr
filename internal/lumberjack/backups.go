package lumberjack

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
)

// Backup is a backup a Logger made of its file when rotating it.
type Backup struct {
	// Path is the backup's path.
	Path string
	// Time is the time in the backup's name, when the file was rotated.
	Time time.Time
	// Compressed reports whether the backup is gzip compressed.
	Compressed bool
}

// Backups returns the backups of filename that a Logger with that Filename and
// LocalTime made, newest first. While a backup exists both uncompressed and
// compressed, as it does while it is being compressed, only the uncompressed
// copy is returned, since only it is known to be complete. Temp files left by
// compression and files that aren't backups are ignored.
func Backups(filename string, localTime bool) ([]Backup, error) {
	if filename == "" {
		return nil, errors.New("filename cannot be empty")
	}
	l := &Logger{Filename: filename, LocalTime: localTime}
	files, err := l.oldLogFiles()
	if err != nil {
		return nil, err
	}

	dir := l.dir()
	prefix, ext := l.prefixAndExt()
	backups := make([]Backup, 0, len(files))
	// index maps a backup's uncompressed name to its position in backups.
	index := make(map[string]int, len(files))
	for _, f := range files {
		if !f.Mode().IsRegular() {
			continue
		}
		name := f.Name()
		// Classified as oldLogFiles does: a name that parses with the file's own
		// extension is uncompressed, even when that extension is compressSuffix.
		base := name
		_, err := l.timeFromName(name, prefix, ext)
		compressed := err != nil
		if compressed {
			base = strings.TrimSuffix(name, compressSuffix)
		}
		b := Backup{Path: filepath.Join(dir, name), Time: f.timestamp, Compressed: compressed}
		if i, ok := index[base]; ok {
			if backups[i].Compressed && !compressed {
				backups[i] = b
			}
			continue
		}
		index[base] = len(backups)
		backups = append(backups, b)
	}
	return backups, nil
}
