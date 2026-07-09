FROM golang:alpine
RUN apk add --no-cache git
RUN go install github.com/air-verse/air@v1.65.3
RUN git config --global --add safe.directory /src
WORKDIR /src
ENTRYPOINT ["air"]
