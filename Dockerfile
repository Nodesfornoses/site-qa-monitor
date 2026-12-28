# syntax=docker/dockerfile:1
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/site-qa-monitor .

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/site-qa-monitor /site-qa-monitor
COPY sites.txt /sites.txt
ENTRYPOINT ["/site-qa-monitor"]
CMD ["-sites-file", "/sites.txt"]
