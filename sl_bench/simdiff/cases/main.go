// cases DIR FILE... writes the INPUT of every compiler test that has a RESULT
// to DIR, one eLSL file a case, for casediff.py to compile and run.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/quark-idlemind/elsl/script"
)

func main() {
	for _, file := range os.Args[2:] {
		data, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		tests, err := script.DecodeTest(data)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", file, err)
			continue
		}
		for i, t := range tests {
			if t.Result == "" || t.Skip {
				continue
			}
			name := filepath.Join(os.Args[1], fmt.Sprintf("%s.%d.elsl", filepath.Base(file), i+1))
			if err := os.WriteFile(name, []byte(t.Input), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
	}
}
