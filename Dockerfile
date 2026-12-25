# ---- build stage ----
FROM golang:1.22-alpine AS build

WORKDIR /src

# Cache deps (no external deps today, but keeps the pattern)
COPY go.mod ./
RUN go mod download

COPY main.go ./

# Static binary so it runs on scratch/alpine
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server .

# ---- runtime stage ----
FROM alpine:3.20

RUN adduser -D -H -u 10001 app
USER app
WORKDIR /app

COPY --from=build /out/server /app/server

ENV PORT=8080
ENV MUNICIPALITIES_DATA_FILE=/data/tn_municipalities.json

EXPOSE 8080
ENTRYPOINT ["/app/server"]