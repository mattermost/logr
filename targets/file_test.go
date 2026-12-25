package targets_test

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mattermost/logr/v2"
	"github.com/mattermost/logr/v2/formatters"
	"github.com/mattermost/logr/v2/targets"
	"github.com/mattermost/logr/v2/test"
	"github.com/stretchr/testify/require"
)

func ExampleFile() {
	lgr, _ := logr.New()
	filter := &logr.StdFilter{Lvl: logr.Warn, Stacktrace: logr.Error}
	formatter := &formatters.JSON{}
	opts := targets.FileOptions{
		Filename:   "./logs/test_lumberjack.log",
		MaxSize:    1,
		MaxAge:     2,
		MaxBackups: 3,
		Compress:   false,
	}
	t := targets.NewFileTarget(opts)
	_ = lgr.AddTarget(t, "test", filter, formatter, 1000)

	logger := lgr.NewLogger().With(logr.String("name", "wiggin")).Sugar()

	logger.Errorf("the erroneous data is %s", test.StringRnd(10))
	logger.Warnf("strange data: %s", test.StringRnd(5))
	logger.Debug("XXX")
	logger.Trace("XXX")

	err := lgr.Shutdown()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

func TestFilePlain(t *testing.T) {
	plain := &formatters.Plain{Delim: " | "}
	file(t, plain, "./logs/test_lumberjack_plain.log")
}

func TestFileJSON(t *testing.T) {
	json := &formatters.JSON{}
	file(t, json, "./logs/test_lumberjack_json.log")
}

func file(t *testing.T, formatter logr.Formatter, filename string) {
	opt := logr.OnLoggerError(func(err error) {
		t.Error(err)
	})
	lgr, _ := logr.New(opt)

	fileOpts := targets.FileOptions{
		Filename:   filename,
		MaxSize:    1,
		MaxAge:     2,
		MaxBackups: 3,
		Compress:   false,
	}

	filter := &logr.StdFilter{Lvl: logr.Error, Stacktrace: logr.Error}
	tgt := targets.NewFileTarget(fileOpts)
	_ = lgr.AddTarget(tgt, "test2", filter, formatter, 1000)

	const goodToken = "Woot!"
	const badToken = "XXX!!XXX"

	cfg := test.DoSomeLoggingCfg{
		Lgr:        lgr,
		Goroutines: 10,
		Loops:      50,
		GoodToken:  goodToken,
		BadToken:   badToken,
		Lvl:        logr.Error,
		Delay:      time.Millisecond * 1,
	}
	test.DoSomeLogging(cfg)
	err := lgr.Shutdown()
	if err != nil {
		t.Error(err)
	}

	if !fileContains(t, filename, goodToken) {
		t.Errorf("missing warnings")
	}

	if fileContains(t, filename, badToken) {
		t.Errorf("wrong level(s) enabled")
	}
}

func fileContains(t *testing.T, filename string, text string) bool {
	file, err := os.Open(filename)
	if err != nil {
		t.Error(err)
		return false
	}
	defer func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}()

	const bufSize = 1000 * 1024
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, bufSize), bufSize)
	for scanner.Scan() {
		if strings.Contains(scanner.Text(), text) {
			return true
		}
	}
	if err := scanner.Err(); err != nil {
		t.Error(err)
	}
	return false
}

func TestFileBackups(t *testing.T) {
	for _, compress := range []bool{false, true} {
		t.Run(fmt.Sprintf("compress=%v", compress), func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "test.log")
			tgt := targets.NewFileTarget(targets.FileOptions{Filename: filename, MaxSize: 1, Compress: compress})

			// Two writes of more than half of MaxSize rotate the file once.
			before := time.Now().Truncate(time.Millisecond)
			chunk := []byte(strings.Repeat("x", 600*1024) + "\n")
			for range 2 {
				_, err := tgt.Write(chunk, nil)
				require.NoError(t, err)
			}
			after := time.Now()
			require.NoError(t, tgt.Shutdown())

			var backups []targets.FileBackup
			require.Eventually(t, func() bool {
				var err error
				backups, err = targets.FileBackups(filename)
				return err == nil && len(backups) == 1 && backups[0].Compressed == compress
			}, 10*time.Second, 50*time.Millisecond, "no backup found")

			b := backups[0]
			require.Equal(t, filepath.Dir(filename), filepath.Dir(b.Path))
			require.Equal(t, compress, strings.HasSuffix(b.Path, ".gz"))
			require.False(t, b.Time.Before(before), "backup time %v before rotation at %v", b.Time, before)
			require.False(t, b.Time.After(after), "backup time %v after rotation at %v", b.Time, after)

			// The backup holds the first write, the file the second.
			f, err := os.Open(b.Path)
			require.NoError(t, err)
			defer f.Close()
			var r io.Reader = f
			if compress {
				r, err = gzip.NewReader(f)
				require.NoError(t, err)
			}
			data, err := io.ReadAll(r)
			require.NoError(t, err)
			require.Equal(t, chunk, data)
		})
	}
}
