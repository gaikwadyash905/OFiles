PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
DATADIR ?= $(PREFIX)/share
# Keep these defaults aligned with os.UserConfigDir() in the application.
UNAME_S ?= $(shell uname -s 2>/dev/null)
ifeq ($(UNAME_S),Darwin)
CONFIG_DIR ?= $(HOME)/Library/Application Support/ofiles
else
CONFIG_DIR ?= $(if $(XDG_CONFIG_HOME),$(XDG_CONFIG_HOME),$(HOME)/.config)/ofiles
endif
BUILD_DIR ?= .build
GO ?= go

.PHONY: build run install install-config test race vet pty-smoke pty-smoke-terminals clean

build:
	mkdir -p "$(BUILD_DIR)"
	$(GO) build -o "$(BUILD_DIR)/ofiles" ./cmd/explorer

run: build
	"$(BUILD_DIR)/ofiles"

install: build
	mkdir -p "$(DESTDIR)$(BINDIR)" "$(DESTDIR)$(DATADIR)/applications" "$(DESTDIR)$(DATADIR)/ofiles/config/themes" "$(DESTDIR)$(DATADIR)/ofiles/config/profiles"
	install -m 755 "$(BUILD_DIR)/ofiles" "$(DESTDIR)$(BINDIR)/ofiles"
	install -m 644 ofiles.desktop "$(DESTDIR)$(DATADIR)/applications/ofiles.desktop"
	install -m 644 config/init.lua "$(DESTDIR)$(DATADIR)/ofiles/config/init.lua"
	for theme in config/themes/*.lua; do \
		install -m 644 "$$theme" "$(DESTDIR)$(DATADIR)/ofiles/config/themes/$$(basename "$$theme")"; \
		done
	for profile in config/profiles/*.lua; do \
		install -m 644 "$$profile" "$(DESTDIR)$(DATADIR)/ofiles/config/profiles/$$(basename "$$profile")"; \
		done

# Seed a personal Lua config without replacing anything the user has edited.
install-config: install
	mkdir -p "$(CONFIG_DIR)/themes" "$(CONFIG_DIR)/profiles"
	if [ ! -e "$(CONFIG_DIR)/init.lua" ] && [ ! -L "$(CONFIG_DIR)/init.lua" ]; then install -m 644 "$(DESTDIR)$(DATADIR)/ofiles/config/init.lua" "$(CONFIG_DIR)/init.lua"; fi
	for theme in "$(DESTDIR)$(DATADIR)"/ofiles/config/themes/*.lua; do \
		name=$$(basename "$$theme"); \
		if [ ! -e "$(CONFIG_DIR)/themes/$$name" ] && [ ! -L "$(CONFIG_DIR)/themes/$$name" ]; then install -m 644 "$$theme" "$(CONFIG_DIR)/themes/$$name"; fi; \
		done
	for profile in "$(DESTDIR)$(DATADIR)"/ofiles/config/profiles/*.lua; do \
		name=$$(basename "$$profile"); \
		if [ ! -e "$(CONFIG_DIR)/profiles/$$name" ] && [ ! -L "$(CONFIG_DIR)/profiles/$$name" ]; then install -m 644 "$$profile" "$(CONFIG_DIR)/profiles/$$name"; fi; \
		done

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

pty-smoke: build
	python3 scripts/pty_smoke.py "$(BUILD_DIR)/ofiles"

pty-smoke-terminals: build
	OFILES_TEST_TERM=screen-256color python3 scripts/pty_smoke.py "$(BUILD_DIR)/ofiles"
	OFILES_TEST_TERM=tmux-256color python3 scripts/pty_smoke.py "$(BUILD_DIR)/ofiles"

clean:
	rm -rf $(BUILD_DIR)
