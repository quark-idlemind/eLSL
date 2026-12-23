# Regenerate lslconst_generated.go from the official lsl_definitions.yaml.
# Run `make -C simulator lslconst` (or `go generate ./simulator/...`) after the
# definitions file changes.  The generated file is committed; it is not rebuilt
# as part of the normal `go build`.

GENERATE = ./generators/lslconst

lslconst_generated.go: generators/lslconst/main.go
	go run ${GENERATE} > lslconst_generated.gox
	gofmt < lslconst_generated.gox > lslconst_generated.go
	rm -f lslconst_generated.gox

# Force regeneration (e.g. after lsl_definitions.yaml updates, which the rule
# above cannot see as a dependency).
lslconst:
	rm -f lslconst_generated.go
	${MAKE} lslconst_generated.go

# How long each library function makes its caller sleep.  Reads the published
# definitions, or the file named by DEFS.
fnsleep:
	go run ./generators/fnsleep ${DEFS} > fnsleep_generated.gox
	gofmt < fnsleep_generated.gox > fnsleep_generated.go
	rm -f fnsleep_generated.gox

.PHONY: lslconst fnsleep
