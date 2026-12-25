package lumberjack

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackups(t *testing.T) {
	// writeBackup creates the backup a Logger writing to filename, in local time,
	// makes when rotating it at ts, with suffix appended to its name.
	writeBackup := func(t *testing.T, filename string, ts time.Time, suffix string) string {
		t.Helper()
		ext := filepath.Ext(filename)
		path := filename[:len(filename)-len(ext)] + "-" + ts.Local().Format(backupTimeFormat) + ext + suffix
		isNil(os.WriteFile(path, []byte("backup"), 0600), t)
		return path
	}
	// Names keep the time to the millisecond, in local time.
	base := time.Now().Truncate(time.Millisecond).In(time.Local)

	t.Run("empty filename", func(t *testing.T) {
		_, err := Backups("", true)
		notNil(err, t)
	})

	t.Run("missing directory", func(t *testing.T) {
		_, err := Backups(filepath.Join(t.TempDir(), "missing", "foo.log"), true)
		notNil(err, t)
	})

	t.Run("no backups", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "foo.log")
		isNil(os.WriteFile(filename, []byte("current"), 0600), t)

		backups, err := Backups(filename, true)
		isNil(err, t)
		equals(0, len(backups), t)
	})

	t.Run("compressed and uncompressed, newest first", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "foo.log")
		isNil(os.WriteFile(filename, []byte("current"), 0600), t)
		oldest := writeBackup(t, filename, base.Add(-3*time.Hour), compressSuffix)
		middle := writeBackup(t, filename, base.Add(-2*time.Hour), "")
		newest := writeBackup(t, filename, base.Add(-time.Hour), compressSuffix)

		backups, err := Backups(filename, true)
		isNil(err, t)
		equals(3, len(backups), t)
		equals(Backup{Path: newest, Time: base.Add(-time.Hour), Compressed: true}, backups[0], t)
		equals(Backup{Path: middle, Time: base.Add(-2 * time.Hour), Compressed: false}, backups[1], t)
		equals(Backup{Path: oldest, Time: base.Add(-3 * time.Hour), Compressed: true}, backups[2], t)
	})

	t.Run("log file named .gz", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "foo.gz")
		isNil(os.WriteFile(filename, []byte("current"), 0600), t)
		older := writeBackup(t, filename, base.Add(-2*time.Hour), "")
		newer := writeBackup(t, filename, base.Add(-time.Hour), "")
		// both copies of the older backup, placed by another process
		writeBackup(t, filename, base.Add(-2*time.Hour), compressSuffix)

		backups, err := Backups(filename, true)
		isNil(err, t)
		equals(2, len(backups), t)
		equals(Backup{Path: newer, Time: base.Add(-time.Hour), Compressed: false}, backups[0], t)
		equals(Backup{Path: older, Time: base.Add(-2 * time.Hour), Compressed: false}, backups[1], t)
	})

	t.Run("both copies while compressing", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "foo.log")
		// Several backups with both copies, so a result that depended on the
		// order the copies are sorted in would show.
		var want []Backup
		for i := 1; i <= 5; i++ {
			ts := base.Add(-time.Duration(i) * time.Hour)
			writeBackup(t, filename, ts, compressSuffix)
			want = append(want, Backup{Path: writeBackup(t, filename, ts, ""), Time: ts})
		}
		older := base.Add(-6 * time.Hour)
		want = append(want, Backup{Path: writeBackup(t, filename, older, compressSuffix), Time: older, Compressed: true})

		backups, err := Backups(filename, true)
		isNil(err, t)
		equals(want, backups, t)
	})

	t.Run("ignores files that aren't backups", func(t *testing.T) {
		dir := t.TempDir()
		filename := filepath.Join(dir, "foo.log")
		isNil(os.WriteFile(filename, []byte("current"), 0600), t)
		backup := writeBackup(t, filename, base.Add(-time.Hour), "")

		// A compression temp file.
		writeBackup(t, filename, base, compressSuffix+tempInfix+"123456")
		// A directory named like a backup.
		isNil(os.Mkdir(filepath.Join(dir, "foo-"+base.Format(backupTimeFormat)+".log"), 0700), t)
		// A symlink named like a backup.
		isNil(os.Symlink(backup, filepath.Join(dir, "foo-"+base.Add(time.Minute).Format(backupTimeFormat)+".log")), t)
		for _, name := range []string{
			"bar-" + base.Format(backupTimeFormat) + ".log", // another file's backup
			"foo-" + base.Format(backupTimeFormat) + ".txt", // another extension
			"foo-" + base.Format(backupTimeFormat) + ".log.zip",
			"foo-not-a-time.log",
			"foo-" + base.Format(time.RFC3339) + ".log", // another time format
			"foo.log.1",
		} {
			isNil(os.WriteFile(filepath.Join(dir, name), []byte("other"), 0600), t)
		}

		backups, err := Backups(filename, true)
		isNil(err, t)
		equals([]Backup{{Path: backup, Time: base.Add(-time.Hour)}}, backups, t)
	})

	t.Run("UTC names", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "foo.log")
		ts := base.Add(-time.Hour).UTC()
		path := filepath.Join(filepath.Dir(filename), "foo-"+ts.Format(backupTimeFormat)+".log")
		isNil(os.WriteFile(path, []byte("backup"), 0600), t)

		backups, err := Backups(filename, false)
		isNil(err, t)
		equals([]Backup{{Path: path, Time: ts}}, backups, t)
	})
}
