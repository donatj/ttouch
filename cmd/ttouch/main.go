package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"

	"github.com/donatj/ttouch"
)

type EnvFlags struct {
	Executable bool
	Overwrite  bool
	Stdout     bool
	Files      []string
}

var envf = EnvFlags{}

func init() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [flags] <file>...\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.BoolVar(&envf.Executable, "e", false, "mark the out file(s) executable")
	flag.BoolVar(&envf.Overwrite, "f", false, "overwrite the file(s) if they exists")
	flag.BoolVar(&envf.Stdout, "c", false, "write output to stdout instead of creating a file")
}

func main() {
	// Parsing lives here rather than in init so that the test binary for
	// this package can install its own flags without being rejected.
	flag.Parse()

	envf.Files = flag.Args()
	if len(envf.Files) == 0 {
		fmt.Fprintln(os.Stderr, "error: at least one <file> is required")
		flag.Usage()
		os.Exit(1)
	}

	if envf.Stdout && len(envf.Files) > 1 {
		fmt.Fprintln(os.Stderr, "error: the -c flag accepts only a single <file>")
		flag.Usage()
		os.Exit(1)
	}

	tmpr := ttouch.New(envf)

	for _, f := range tmpr.Flags.Files {
		// In stdout mode the file is never touched, so its
		// existence is irrelevant and should not skip the template.
		if !tmpr.Flags.Stdout {
			stat, err := os.Stat(f)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				fmt.Fprintf(os.Stderr, "error: file %q - %v\n", f, err)
				os.Exit(1)
			}

			if stat != nil && !tmpr.Flags.Overwrite {
				fmt.Fprintf(os.Stderr, "warning: file %q exists, skipped (use -f to overwrite)\n", f)
				continue
			}
		}

		t, err := tmpr.GetTemplate(f)
		if err != nil && !errors.Is(err, ttouch.ErrTemplateNotFound) {
			fmt.Fprintf(os.Stderr, "error: file %q - %v\n", f, err)
			os.Exit(3)
		}

		if tmpr.Flags.Stdout {
			if _, err := fmt.Fprint(os.Stdout, t); err != nil {
				fmt.Fprintf(os.Stderr, "error: stdout - %v\n", err)
				os.Exit(2)
			}
			continue
		}

		mode := os.FileMode(0644)
		if tmpr.Flags.Executable {
			mode = os.FileMode(0755)
		}

		err = os.WriteFile(f, []byte(t), mode)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: file %q - %v\n", f, err)
			os.Exit(2)
		}

	}
}
