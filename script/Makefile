# These targets are commands, not files.  (The file targets below -- grammar.go,
# types_all.go, types_generated.go, side-effect.go -- are real and must stay off
# this list so their timestamps still decide when to regenerate.)
.PHONY: all install yyfmt cover auto grammar clean realclean autoy autot autotv

all: side-effect.go grammar.go types_all.go types_generated.go

install: all
	cd ..; go install

yyfmt:	../yyfmt/yyfmt
	@echo yyfmt -w grammar.y
	@../yyfmt/yyfmt < grammar.y > grammar.yx
	@if cmp -s grammar.y grammar.yx; then \
		rm -f grammar.yx; \
	else \
		echo fixed; \
		mv grammar.yx grammar.y; \
	fi

../yyfmt/yyfmt: ../yyfmt/yyfmt.go
	(cd ../yyfmt && go build)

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

FAKE=./generators/fake/fake.go
GENERATE=./generators/generate/generate.go
TYPES=./generators/types/types.go

# goyacc is PINNED, and not taken from $PATH.  A goyacc older than x/tools
# v0.10 emits `[...]int' parser tables where a current one emits `[...]int16';
# both work, but regenerating with the wrong one rewrites 300 lines of tables
# that have nothing to do with the grammar change being made.  That is how an
# edit to grammar.y becomes unreviewable, and it is why the $char(0) hole in a
# $const initializer went unfixed once already -- see C14.
#
# Verified 2026-08-04: this command reproduces the committed grammar.go byte for
# byte from an unchanged grammar.y.
GOYACC = go run golang.org/x/tools/cmd/goyacc@v0.48.0

grammar.go: grammar.y
	@$(GOYACC) -o grammar.gox grammar.y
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

auto/test%:
	autocmd --clear .../*.go test_cases/\* -- go test --tests $(@F)

test%:
	go test --tests $@

ELSLC=$(shell which elslc)
otest%:
	autocmd --clear ${ELSLC} test_cases/$@ -- ${ELSLC} test_cases/$@

side-effect.go: NoSideEffect.txt HasSideEffect.txt side-effect.sh
	./side-effect.sh > side-effect.go
