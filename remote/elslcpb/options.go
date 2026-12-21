package elslcpb

import "github.com/quark-idlemind/elsl/internal/elslc"

// NewOptions returns the Options that describe flags, whose preambles are the
// files preambles maps them to (see elslc.ExpandPreambles).  The server turns
// them back into elslc.Flags.
func NewOptions(flags *elslc.Flags, preambles map[string]string) *Options {
	o := &Options{
		Verbose:     flags.Verbose,
		Include:     flags.Include,
		Define:      flags.Define,
		Pragma:      flags.Pragma,
		NoCode:      flags.NoCode,
		Comment:     flags.Comment,
		Errors:      flags.Errors,
		Elides:      flags.Elides,
		Cxref:       flags.CXRef,
		Encode:      flags.Encode,
		Decode:      flags.Decode,
		Info:        flags.Info,
		Standard:    flags.Standard,
		NoOpt:       flags.NoOpt,
		PrettyPrint: flags.PrettyPrint,
		Attribute:   flags.Attribute,
		Walks:       flags.Walks,
		Deps:        flags.Deps,
	}
	for _, p := range flags.Preamble {
		file, ok := preambles[p]
		if !ok {
			file = p
		}
		o.Preamble = append(o.Preamble, &Preamble{Name: p, File: file})
	}
	return o
}
