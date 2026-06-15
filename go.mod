module github.com/quark-idlemind/elsl

go 1.26.1

require (
	github.com/pborman/getopt/v2 v2.1.0
	github.com/pborman/indent v1.2.1
	github.com/pborman/options v1.5.0
	github.com/quark-idlemind/lslsim v0.0.0-00010101000000-000000000000
	gopkg.in/yaml.v3 v3.0.1
)

replace github.com/quark-idlemind/lslsim => ../lslsim
