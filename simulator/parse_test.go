package simulator

import (
	"os"

	"github.com/quark-idlemind/elsl/script"
)

func lslParse(path string, data []byte) script.Result {
	return script.New(nil).Parse(os.Stdout, "test", data)
}
