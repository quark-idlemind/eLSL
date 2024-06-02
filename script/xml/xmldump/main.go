package main

import (
	"os"

	"github.com/quark-idlemind/elsl/script/xml"
)

func main() {
	d, err := xml.NewDecoder(os.Stdin)
	if err != nil {
		panic(err)
	}
	tree, err := d.Decode()
	if err != nil {
		panic(err)
	}
	tree.Print(os.Stdout, "")
}
