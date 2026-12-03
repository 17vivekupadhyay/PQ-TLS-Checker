# 1. Frontend
FROM node:lts AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2. Go binary with the frontend embedded
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist/app ./web/dist/app
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# 3. Runtime: just the binary, its CA roots, and the latest report
FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/server /server
COPY data/report.json /data/report.json
ENV REPORT_PATH=/data/report.json PORT=8080
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/server"]
