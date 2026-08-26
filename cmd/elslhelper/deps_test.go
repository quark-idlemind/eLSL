package main

import (
	"reflect"
	"testing"
)

func TestSplitDeps(t *testing.T) {
	for _, tt := range []struct {
		name     string
		in       string
		wantDeps []string
		wantSize bool
		wantRest string
	}{
		{
			name:     "none",
			in:       "default { state_entry() { } }\n",
			wantDeps: nil,
			wantRest: "default { state_entry() { } }\n",
		},
		{
			name:     "leading markers stripped",
			in:       "//# depend: /a/lib.h\n//# depend: /b/util.h\ndefault{}\n",
			wantDeps: []string{"/a/lib.h", "/b/util.h"},
			wantRest: "default{}\n",
		},
		{
			name:     "marker with extra spacing",
			in:       "//# depend:    /a/lib.h  \ncode\n",
			wantDeps: []string{"/a/lib.h"},
			wantRest: "code\n",
		},
		{
			name:     "wrapped source line is not a marker",
			in:       "// //# depend: /not/a/marker\ncode\n",
			wantDeps: nil,
			wantRest: "// //# depend: /not/a/marker\ncode\n",
		},
		{
			name:     "non-depend marker stripped but not collected",
			in:       "//# note: hello\n//# depend: /a/lib.h\ncode\n",
			wantDeps: []string{"/a/lib.h"},
			wantRest: "code\n",
		},
		{
			name:     "comment-block fences survive",
			in:       "//# depend: /a/lib.h\n//##-- Start of original code.  Do not edit.\n// body\n//##-- End of original code.  Do not edit.\ncode\n",
			wantDeps: []string{"/a/lib.h"},
			wantRest: "//##-- Start of original code.  Do not edit.\n// body\n//##-- End of original code.  Do not edit.\ncode\n",
		},
		{
			name:     "show-size marker collected and stripped",
			in:       "//# depend: /a/lib.h\n//# show-size\ncode\n",
			wantDeps: []string{"/a/lib.h"},
			wantSize: true,
			wantRest: "code\n",
		},
		{
			name:     "show-size alone",
			in:       "//# show-size\ncode\n",
			wantSize: true,
			wantRest: "code\n",
		},
		{
			name:     "wrapped show-size is not a marker",
			in:       "// //# show-size\ncode\n",
			wantRest: "// //# show-size\ncode\n",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			deps, showSize, rest := splitDeps([]byte(tt.in))
			if !reflect.DeepEqual(deps, tt.wantDeps) {
				t.Errorf("deps = %v, want %v", deps, tt.wantDeps)
			}
			if showSize != tt.wantSize {
				t.Errorf("showSize = %v, want %v", showSize, tt.wantSize)
			}
			if string(rest) != tt.wantRest {
				t.Errorf("rest = %q, want %q", rest, tt.wantRest)
			}
		})
	}
}
