package tee_test

import (
	"fmt"
	"os"

	gloo "github.com/gloo-foo/framework"
	"github.com/spf13/afero"

	command "github.com/gloo-foo/cmd-tee"
)

// ExampleTee_file shows tee writing each line to a file and to its output.
func ExampleTee_file() {
	// printf 'one\ntwo\n' | tee out.txt
	fs := afero.NewMemMapFs()
	lines := gloo.SliceSource([][]byte{[]byte("one"), []byte("two")})
	tee := command.Tee(command.TeeFile("out.txt"), command.TeeFs{Fs: fs})
	if _, err := gloo.Run(lines, gloo.ByteWriteTo(os.Stdout), tee); err != nil {
		panic(err)
	}
	data, err := afero.ReadFile(fs, "out.txt")
	if err != nil {
		panic(err)
	}
	fmt.Printf("file: %q\n", data)
	// Output:
	// one
	// two
	// file: "one\ntwo\n"
}
