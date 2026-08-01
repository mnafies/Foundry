FROM golang:1.25-bookworm AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/foundry-web ./web/server

FROM scratch

WORKDIR /workspace
ENV FOUNDRY_ROOT=/workspace
ENV PORT=8080
COPY --from=build /out/foundry-web /foundry-web
COPY web/static /web/static
ENV FOUNDRY_WEB_STATIC=/web/static

EXPOSE 8080
ENTRYPOINT ["/foundry-web"]
