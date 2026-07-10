FROM golang:alpine
# git for build metadata; libstdc++/libgcc are the C++ runtime the Tailwind v4
# standalone CLI (run by bin/build/build.go via air) needs on musl/Alpine.
RUN apk add --no-cache git libstdc++ libgcc
RUN go install github.com/air-verse/air@v1.65.3
RUN git config --global --add safe.directory /src
WORKDIR /src
ENTRYPOINT ["air"]
