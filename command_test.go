package command_test

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	gloo "github.com/gloo-foo/framework"
	"github.com/gloo-foo/framework/patterns"
	"github.com/spf13/afero"

	command "github.com/gloo-foo/cmd-tee"
)

// run returns the lines and the errors of a command with the given input.
func run(t *testing.T, cmd gloo.Command[[]byte, []byte], in gloo.Stream[[]byte]) ([]string, []error) {
	t.Helper()
	var lines []string
	var errs []error
	for item := range cmd.Execute(t.Context(), in).Chan() {
		if item.Error != nil {
			errs = append(errs, item.Error)
			continue
		}
		lines = append(lines, string(item.Value))
	}
	return lines, errs
}

// input is a stream of 2 lines.
func input() gloo.Stream[[]byte] { return gloo.StreamOf([]byte("a"), []byte("b")) }

// diskFs is a filesystem in memory. It fails for the names that it holds.
type diskFs struct {
	afero.Fs
	open, write, closing map[string]error
	closed               *[]string
}

// diskFile is a file of a diskFs.
type diskFile struct {
	afero.File
	disk diskFs
}

func (d diskFs) OpenFile(name string, flag int, mode fs.FileMode) (afero.File, error) {
	if err := d.open[name]; err != nil {
		return nil, err
	}
	file, err := d.Fs.OpenFile(name, flag, mode)
	return diskFile{File: file, disk: d}, err
}

func (f diskFile) Write(text []byte) (int, error) {
	if err := f.disk.write[f.Name()]; err != nil {
		return 0, err
	}
	return f.File.Write(text)
}

func (f diskFile) Close() error {
	*f.disk.closed = append(*f.disk.closed, f.Name())
	return errors.Join(f.File.Close(), f.disk.closing[f.Name()])
}

// newDisk returns a diskFs with the file "old" that holds "x".
func newDisk(t *testing.T) diskFs {
	t.Helper()
	disk := diskFs{Fs: afero.NewMemMapFs(), closed: new([]string)}
	if err := afero.WriteFile(disk, "old", []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	*disk.closed = nil
	return disk
}

// text returns the text of a file.
func text(t *testing.T, disk afero.Fs, name command.TeeFile) string {
	t.Helper()
	got, err := afero.ReadFile(disk, string(name))
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func TestTee(t *testing.T) {
	for _, tt := range []struct {
		name    string
		want    string
		file    command.TeeFile
		options []command.Option
		isEmpty bool
	}{
		{name: "T3 a new file", file: "new", want: "a\nb\n"},
		{name: "T2 an old file", file: "old", want: "a\nb\n"},
		{name: "T2 append", file: "old", options: []command.Option{command.TeeAppend}, want: "x\na\nb\n"},
		{name: "T2 append to a new file", file: "new", options: []command.Option{command.TeeAppend}, want: "a\nb\n"},
		{name: "T2 truncate", file: "old", options: []command.Option{command.TeeAppend, command.TeeTruncate}, want: "a\nb\n"},
		{name: "T2 a new file without input", file: "new", isEmpty: true},
		{name: "T2 an old file without input", file: "old", isEmpty: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			disk := newDisk(t)
			in, want := input(), []string{"a", "b"}
			if tt.isEmpty {
				in, want = gloo.StreamOf[[]byte](), nil
			}
			got, errs := run(t, command.Tee(append(tt.options, command.TeeFs{Fs: disk}, tt.file)...), in)
			if !slices.Equal(got, want) || errs != nil {
				t.Errorf("T1: got %q, %v, want %q", got, errs, want)
			}
			if got := text(t, disk, tt.file); got != tt.want {
				t.Errorf("got the file %q, want %q", got, tt.want)
			}
			if want := []string{string(tt.file)}; !slices.Equal(*disk.closed, want) {
				t.Errorf("T5: got the closed files %q, want %q", *disk.closed, want)
			}
		})
	}
}

func TestTee_EachDestination(t *testing.T) {
	disk := newDisk(t)
	var first, second strings.Builder
	cmd := command.Tee(
		command.TeeFile(
			"f",
		),
		command.TeeFile("g"),
		command.TeeTo(&first),
		command.TeeTo(&second),
		command.TeeFs{Fs: disk},
	)
	for i := range 2 { // a command can run again
		run(t, cmd, input())
		want := "a\nb\n"
		if f, g := text(t, disk, "f"), text(t, disk, "g"); f != want || g != want {
			t.Errorf("got the files %q and %q, want %q", f, g, want)
		}
		want = strings.Repeat(want, i+1)
		if first.String() != want || second.String() != want {
			t.Errorf("got the writers %q and %q, want %q", first.String(), second.String(), want)
		}
	}
}

func TestTee_OptionsDoNotShare(t *testing.T) {
	disk := newDisk(t)
	var a, b, c strings.Builder
	base := gloo.Configure(
		command.Settings{}, command.TeeFs{Fs: disk},
		command.TeeTo(&a), command.TeeTo(&a), command.TeeTo(&a),
		command.TeeFile("a"), command.TeeFile("a"), command.TeeFile("a"),
	)
	left := command.TeeFile("b").Configure(command.TeeTo(&b).Configure(base))
	command.TeeFile("c").Configure(command.TeeTo(&c).Configure(base))
	run(t, command.Tee(fixed(left)), input())
	if b.String() != "a\nb\n" || c.Len() != 0 {
		t.Errorf("got the writers %q and %q, want text only in the first", b.String(), c.String())
	}
	if isThere, err := afero.Exists(disk, "c"); isThere || err != nil || text(t, disk, "b") != "a\nb\n" {
		t.Errorf("got the file c: %v, %v, want only the file b", isThere, err)
	}
}

func TestTee_OperatingSystem(t *testing.T) {
	path := command.TeeFile(filepath.Join(t.TempDir(), "f"))
	if _, errs := run(t, command.Tee(path), input()); errs != nil {
		t.Fatal(errs)
	}
	if got := text(t, afero.NewOsFs(), path); got != "a\nb\n" {
		t.Errorf("got the file %q, want each line", got)
	}
}

// fixed is an option that replaces the settings.
type fixed command.Settings

func (f fixed) Configure(command.Settings) command.Settings { return command.Settings(f) }

func TestTee_Errors(t *testing.T) {
	cause := errors.New("cause")
	failing := map[string]error{"bad": cause}
	for _, tt := range []struct {
		want   error
		name   string
		disk   diskFs
		closed []string
	}{
		{name: "open", disk: diskFs{open: failing}, want: command.ErrOpenFile, closed: []string{"f"}},
		{name: "write", disk: diskFs{write: failing}, want: command.ErrWrite, closed: []string{"bad", "f"}},
		{name: "close", disk: diskFs{closing: failing}, want: command.ErrWrite, closed: []string{"bad", "f"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			disk := tt.disk
			disk.Fs, disk.closed = afero.NewMemMapFs(), new([]string)
			got, errs := run(
				t,
				command.Tee(command.TeeFs{Fs: disk}, command.TeeFile("bad"), command.TeeFile("f")),
				input(),
			)
			if !slices.Equal(got, []string{"a", "b"}) || text(t, disk, "f") != "a\nb\n" {
				t.Errorf("T4: got %q and the file %q, want each line in both", got, text(t, disk, "f"))
			}
			if len(errs) != 1 || !errors.Is(errs[0], tt.want) || !errors.Is(errs[0], cause) {
				t.Errorf("T4: got %v, want one %v with its cause", errs, tt.want)
			}
			if !slices.Equal(*disk.closed, tt.closed) {
				t.Errorf("T5: got the closed files %q, want %q", *disk.closed, tt.closed)
			}
		})
	}
}

func TestTee_InputError(t *testing.T) {
	cause := errors.New("cause")
	in := gloo.Generate(t.Context(), func(_ context.Context, send func([]byte) bool, sendErr func(error)) {
		send([]byte("a"))
		sendErr(cause)
		send([]byte("b"))
	})
	var copied strings.Builder
	got, errs := run(t, command.Tee(command.TeeTo(&copied)), in)
	if !slices.Equal(got, []string{"a", "b"}) || !slices.Equal(errs, []error{cause}) || copied.String() != "a\nb\n" {
		t.Errorf("got %q, %v and the copy %q, want both lines and the error", got, errs, copied.String())
	}
}

func TestTee_StopsWithItsConsumer(t *testing.T) {
	many := gloo.StreamOf(slices.Repeat([][]byte{[]byte("a")}, 1000)...)
	done := make(chan struct{})
	signal := closeSignal{Fs: afero.NewMemMapFs(), done: done}
	cmd := gloo.Pipe(command.Tee(command.TeeFs{Fs: signal}, command.TeeFile("f")), patterns.Take[[]byte](1))
	if got, errs := run(t, cmd, many); !slices.Equal(got, []string{"a"}) || errs != nil {
		t.Errorf("got %q, %v, want one line", got, errs)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Error("T5: the file is still open")
	}
	if copied := len(text(t, signal.Fs, "f")); copied >= 2000 {
		t.Errorf("got %d bytes in the file, want less than the input", copied)
	}
}

// closeSignal is a filesystem that closes done when its file is closed.
type closeSignal struct {
	afero.Fs
	done chan struct{}
}

type signalFile struct {
	afero.File
	done chan struct{}
}

func (c closeSignal) OpenFile(name string, flag int, mode fs.FileMode) (afero.File, error) {
	file, err := c.Fs.OpenFile(name, flag, mode)
	return signalFile{File: file, done: c.done}, err
}

func (f signalFile) Close() error {
	defer close(f.done)
	return f.File.Close()
}
