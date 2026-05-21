module github.com/quark-idlemind/elsl

go 1.26.1

require (
	github.com/pborman/getopt/v2 v2.1.0
	github.com/pborman/indent v1.2.1
	github.com/pborman/options v1.4.2
	github.com/quark-idlemind/lslsim v0.0.0-00010101000000-000000000000
	golang.org/x/net v0.0.0-20210805182204-aaa1db679c0d
	gopkg.in/yaml.v3 v3.0.1
)

require github.com/clbanning/mxj v1.8.4

replace github.com/quark-idlemind/lslsim => ../lslsim
