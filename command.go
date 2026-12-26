// Package command provides tee, which copies its input to files.
package command

import (
	"context"
	"io"
	"os"
	"slices"

	gloo "github.com/gloo-foo/framework"
	"github.com/spf13/afero"
)

const (
	// ErrOpenFile is the error of a run that cannot open the file of a TeeFile.
	ErrOpenFile gloo.Error = "tee: cannot open file"
	// ErrWrite is the error of a run that cannot write a line, or close a file.
	ErrWrite gloo.Error = "tee: write failed"
)

// Tee outputs its input and copies it to each destination, as GNU tee does.
//
//   - T1: The output is the input.
//   - T2: Each TeeFile is created, or cut to no text, before the first line. TeeAppend
//     (-a) keeps the text of the files and writes after it.
//   - T3: Each line goes with a newline to each destination before it is an output.
//   - T4: A destination that fails gets no more lines. The output and the other
//     destinations are complete. The errors, ErrOpenFile and ErrWrite, come after the
//     last line.
//   - T5: The files are closed when the run ends. The writers of TeeTo stay open.
func Tee(options ...Option) gloo.Command[[]byte, []byte] {
	s := gloo.Configure(Settings{fs: afero.NewOsFs()}, options...)
	return gloo.FuncCommand[[]byte, []byte](func(ctx context.Context, in gloo.Stream[[]byte]) gloo.Stream[[]byte] {
		return gloo.GenerateFrom(ctx, in, func(_ context.Context, send func([]byte) bool, sendErr func(error)) {
			files, errs := s.open()
			errs = append(errs, copyLines(in, destinations(files, s.writers), send, sendErr)...)
			for _, err := range append(errs, closeAll(files)...) {
				sendErr(err)
			}
		})
	})
}

// open opens each file. It returns the open files, and an error for each other one.
func (s Settings) open() ([]afero.File, []error) {
	var files []afero.File
	var errs []error
	for _, name := range s.files {
		file, err := s.fs.OpenFile(string(name), s.mode(), 0o666)
		if err != nil {
			errs = append(errs, ErrOpenFile.With(err, "file", string(name)))
			continue
		}
		files = append(files, file)
	}
	return files, errs
}

// mode is how the files are opened.
func (s Settings) mode() int {
	if s.isAppend {
		return os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	return os.O_CREATE | os.O_WRONLY | os.O_TRUNC
}

// destinations returns the files and the writers in one list.
func destinations(files []afero.File, writers []io.Writer) []io.Writer {
	all := make([]io.Writer, 0, len(files)+len(writers))
	for _, file := range files {
		all = append(all, file)
	}
	return append(all, writers...)
}

// copyLines sends each line to the destinations and to the output. It returns the
// errors of the destinations.
func copyLines(in gloo.Stream[[]byte], to []io.Writer, send func([]byte) bool, sendErr func(error)) []error {
	var errs []error
	for item := range in.Chan() {
		if item.Error != nil {
			sendErr(item.Error)
			continue
		}
		var failed []error
		to, failed = write(slices.Concat(item.Value, []byte{'\n'}), to)
		errs = append(errs, failed...)
		if !send(item.Value) {
			break
		}
	}
	return errs
}

// write writes the text to each destination. It returns the ones that did not fail, and
// the errors.
func write(text []byte, to []io.Writer) (open []io.Writer, errs []error) {
	for _, w := range to {
		if _, err := w.Write(text); err != nil {
			errs = append(errs, ErrWrite.With(err))
			continue
		}
		open = append(open, w)
	}
	return open, errs
}

// closeAll closes the files and returns the errors.
func closeAll(files []afero.File) []error {
	var errs []error
	for _, file := range files {
		if err := file.Close(); err != nil {
			errs = append(errs, ErrWrite.With(err, "file", file.Name()))
		}
	}
	return errs
}
