.PHONY: clean install test

MODULE_NAME ?= mod_hello_world
GO_BINARY ?= go
FREESWITCH_DIR ?= /usr/local/freeswitch
FREESWITCH_LIB_DIR ?= $(FREESWITCH_DIR)/lib
FREESWITCH_INCLUDE_DIR ?= $(FREESWITCH_DIR)/include/freeswitch
FREESWITCH_MOD_DIR ?= $(FREESWITCH_DIR)/mod

CFLAGS ?= -I$(FREESWITCH_INCLUDE_DIR)
LDFLAGS ?= -L$(FREESWITCH_LIB_DIR) -lfreeswitch -Wl,-rpath=$(FREESWITCH_LIB_DIR)

$(MODULE_NAME).so: $(filter-out $(MODULE_NAME).h %_test.go,$(wildcard *.go *.c *.h freeswitch/*.go freeswitch/*.c freeswitch/*.h)) go.mod
	CGO_CFLAGS="$(CGO_CFLAGS) $(CFLAGS)" \
	CGO_LDFLAGS="$(CGO_LDFLAGS) $(LDFLAGS)" \
		$(GO_BINARY) build -buildmode=c-shared -o $@

test:
	CGO_ENABLED=0 $(GO_BINARY) test -v ./...

clean:
	rm -f $(MODULE_NAME).so $(MODULE_NAME).h

install: $(MODULE_NAME).so
	install -m 0755 -t $(FREESWITCH_MOD_DIR) $<
