all: grammar.go types_all.go types_generated.go functions/decl/declarations.go

install: all
	cd ..; go install

yyfmt:
	@echo yyfmt -w grammar.y
	@yyfmt < grammar.y > grammar.yx
	@if cmp -s grammar.y grammar.yx; then \
		rm -f grammar.yx; \
	else \
		echo fixed; \
		mv grammar.yx grammar.y; \
	fi

cover:	grammar.go
	@if grep -q //line grammar.go; then \
		mv grammar.go grammar.gox; \
		sed "s,//line,// ," < grammar.gox > grammar.go; \
	fi
	go test -test.coverprofile profile.out
	cover -html=profile.out

auto:
	autocmd --clear \
		grammar.y -- make grammar.go --- \
		.../*.go test_cases/\* -- go test

FAKE=./generators/fake
GENERATE=./generators/generate
TYPES=./generators/types

grammar.go: grammar.y
	@goyacc -o grammar.gox grammar.y
	@sed -e 's,		//,//,' -e 's,line yaccpar,,' < grammar.gox | gofmt > grammar.go
	@rm -f grammar.gox

grammar:
	rm -f grammar.go
	${MAKE} grammar.go

types_all.go: ${TYPES} types.go
	go run ${TYPES} --list < types.go | gofmt > types_all.go

types_generated.go: types.go ${GENERATE} ${FAKE} types_all.go
	@# Create a stub types_generated.go so we can still build the package
	go run ${FAKE} < types.go > types_generated.go
	go run ${GENERATE} > types_generated.gox
	gofmt < types_generated.gox > types_generated.go
	rm -f types_generated.gox

clean:
	rm -f grammar.gox y.output

realclean: clean
	rm -f types_generated.go types_all.go types_generated.gox

autoy:
	autocmd --clear grammar.y -- make grammar.go

autot:
	autocmd --clear .../*.go test_cases/\* -- go test

autotv:
	autocmd --clear .../*.go test_cases/\* -- go test --verbose

test%:
	autocmd --clear .../*.go test_cases/\* -- go test --tests $@

LSLPARSE=$(shell which lslparse)
otest%:
	autocmd --clear ${LSLPARSE} test_cases/$@ -- ${LSLPARSE} test_cases/$@

functions/update/update: functions/update/update.go functions/decl/decl.go
	(cd functions/update && go build)

functions/decl/declarations.go: functions/update/update
	(cd functions/update && ./update --what all --go) > functions/decl/declarations.go

decls:
	rm -f functions/decl/declarations.go
	(cd functions/update && ./update --what all --go) > functions/decl/declarations.go

definitions/lsl_definitions.yaml:
	(cd definitions && curl -O https://raw.githubusercontent.com/secondlife/lsl-definitions/refs/heads/main/lsl_definitions.yaml)
