// Package alias provides unprefixed names for the tee command and its options.
//
//	import tee "github.com/gloo-foo/cmd-tee/alias"
//	tee.Tee(tee.File("out.txt"), tee.Append)
package alias

import (
	"io"

	gloo "github.com/gloo-foo/framework"

	command "github.com/gloo-foo/cmd-tee"
)

// Option is one setting of [Tee].
type Option = command.Option

// Tee copies its input to files; see the command package for the option set.
func Tee(options ...Option) gloo.Command[[]byte, []byte] { return command.Tee(options...) }

// File is the path of a file that gets a copy.
type File = command.TeeFile

// To adds a writer that gets a copy.
func To(w io.Writer) Option { return command.TeeTo(w) }

// Fs is the filesystem of the files.
type Fs = command.TeeFs

// Append keeps the text of each file and writes after it (-a flag).
const Append = command.TeeAppend

// Truncate replaces the text of each file (default).
const Truncate = command.TeeTruncate
