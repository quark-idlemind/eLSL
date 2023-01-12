// Program yyfmt runs gofmt on the Go sections of goyacc source.  Sections of
// code must start with "\n\t{" and must end with "\n\t}\n".  Comments are not
// honored.
package main

import (
	"bytes"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
)

func main() {
	if len(os.Args) < 2 {
		data, err := ioutil.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(1)
		}
		os.Stdout.Write(yyfmt(data))
		return
	}
	for _, path := range os.Args[1:] {
		data, err := ioutil.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
		} else {
			os.Stdout.Write(yyfmt(data))
		}
	}
}

func yyfmt(data []byte) []byte {
	var b bytes.Buffer
	if len(data) < 5 {
		return data
	}
	if string(data[:3]) == "%{\n" {
		fmt.Fprintf(os.Stderr, "Found preamble\n")
		x := bytes.Index(data, []byte("\n%}\n"))
		if x > 0 {
			b.Write(gofmt(data[3:x]))
			data = data[x+4:]
		}
	} else {
		fmt.Fprintf(os.Stderr, "didn't find preamble\n")
	}
	for {
		x := bytes.Index(data, []byte("\n\t{\n"))
		if x < 0 {
			b.Write(data)
			return b.Bytes()
		}
		b.Write(data[:x+1])
		data = data[x+1:]
		x = bytes.Index(data, []byte("\n\t}\n"))
		if x < 0 {
			b.Write(data)
			return b.Bytes()
		}
		b.Write(gofmt(data[:x+4]))
		data = data[x+4:]
	}
}

var dollar = []byte{'$'}

func gofmt(data []byte) []byte {
	hist := map[byte]bool{}
	for _, b := range data {
		hist[b] = true
	}
	var rep []byte
	for _, c := range []byte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		if !hist[c] {
			rep = []byte{c}
			break
		}
	}
	if rep == nil {
		rep = []byte("ZzZ")
	}
	data = bytes.Replace(data, dollar, rep, -1)
	cmd := exec.Command("/usr/local/go/bin/gofmt")
	cmd.Stdin = bytes.NewReader(data)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if cmd.Run() == nil {
		data = out.Bytes()
	}
	data = bytes.Replace(data, rep, dollar, -1)
	out.Reset()
	for {
		x := bytes.Index(data, []byte("$ < "))
		if x < 0 {
			out.Write(data)
			return out.Bytes()
		}
		out.Write(data[:x])
		out.Write([]byte("$<"))
		data = data[x+4:]
		x = bytes.Index(data, []byte{'\n'})
		if x < 0 {
			x = len(data)
		}
		y := bytes.Index(data[:x], []byte(" > "))
		if y < 0 {
			continue
		}
		out.Write(data[:y])
		out.Write([]byte(">"))
		data = data[y+3:]
	}
}
