package command

import (
	"io"
	"slices"

	gloo "github.com/gloo-foo/framework"
	"github.com/spf13/afero"
)

// Option is one setting of [Tee]. The options are [TeeFile], [TeeTo], [TeeAppend] and
// [TeeFs].
type Option = gloo.Option[Settings]

// TeeFile is the path of a file that gets a copy. Each TeeFile adds one file.
type TeeFile gloo.File

// destination is a writer that gets a copy.
type destination struct{ io.Writer }

// TeeTo adds a writer that gets a copy.
func TeeTo(w io.Writer) Option { return destination{w} }

// TeeFs is the filesystem of the files. Default: the one of the operating system.
type TeeFs struct{ afero.Fs }

type teeAppendFlag bool

const (
	// TeeAppend keeps the text of each file and writes after it (-a).
	TeeAppend teeAppendFlag = true
	// TeeTruncate is the default: replace the text of each file.
	TeeTruncate teeAppendFlag = false
)

// Settings is what the options of one [Tee] call select.
type Settings struct {
	fs       afero.Fs
	files    []TeeFile
	writers  []io.Writer
	isAppend teeAppendFlag
}

// Configure adds the file.
func (v TeeFile) Configure(s Settings) Settings {
	s.files = slices.Concat(s.files, []TeeFile{v})
	return s
}

// Configure adds the writer.
func (v destination) Configure(s Settings) Settings {
	s.writers = slices.Concat(s.writers, []io.Writer{v.Writer})
	return s
}

// Configure sets the filesystem.
func (v TeeFs) Configure(s Settings) Settings { s.fs = v.Fs; return s }

// Configure selects whether the files keep their text.
func (v teeAppendFlag) Configure(s Settings) Settings { s.isAppend = v; return s }
