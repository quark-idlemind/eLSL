# auto re-installs lslparse if anything changes

lslparse:
	(cd script && make)
	go build -buildvcs=false

install:
	(cd script && make)
	go install -buildvcs=false

# The editor helper bridges lslparse into the SL viewer's external editor.
helper:
	go build -buildvcs=false ./cmd/lslhelper

helper/install:
	go install -buildvcs=false ./cmd/lslhelper

sample:
	autocmd --clear sample.lsl lslparse -- lslparse sample.lsl

auto:
	autocmd --clear \
		script/grammar.y -- make grammar.go --- \
		.../*.go test_cases/\* -- go install

auto/test:
	cd script; autocmd --clear \
		grammar.y -- make grammar.go --- \
		.../*.go test_cases/\* -- go test

grammar.go: grammar.y
	cd script make grammar.go

autoi:
	autocmd --clear .../*.go ../code/\*.go -- go install -buildvcs=false

autob:
	autocmd --clear .../*.go ../code/\*.go -- go build -buildvcs=false

clean:
	(cd script && make clean)
	rm -f lslparse

realclean: clean
	(cd script && make realclean)

autoy:
	cd script && autocmd --clear grammar.y -- make grammar.go

autot:
	cd script && autocmd --clear .../*.go test_cases/\* -- go test

LSLPARSE=$(shell which lslparse)
atest%:
	autocmd --clear \
		script/grammar.y -- make grammar.go --- \
		.../*.go test_cases/\* -- go install --- \
		${LSLPARSE} script/test_cases/$@ -- ${LSLPARSE} script/test_cases/$@

xtest:
	autocmd --clear ./lslparse -- ./lslparse -c ./tt.lsl
