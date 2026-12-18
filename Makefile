.PHONY: build run demo test tidy check-windows install-linux-deps

BINARY := gosapp

build:
	go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/gosapp

run: build
	./$(BINARY)

demo: build
	./$(BINARY) --demo

test:
	go test -race ./...

tidy:
	go mod tidy

# Cross-compile pure-Go Windows binary (requires no CGO/C headers)
check-windows:
	GOOS=windows CGO_ENABLED=0 go build ./cmd/gosapp

# Required Linux development headers for Gio (Wayland + X11 + EGL + Vulkan)
install-linux-deps:
	sudo apt-get update && sudo apt-get install -y \
		pkg-config \
		libwayland-dev \
		libx11-dev \
		libx11-xcb-dev \
		libxkbcommon-dev \
		libxkbcommon-x11-dev \
		libgles2-mesa-dev \
		libegl1-mesa-dev \
		libffi-dev \
		libxcursor-dev \
		libxfixes-dev \
		libvulkan-dev
