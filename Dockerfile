FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api
# The photo folder, owned by the nonroot user so the API can write to it. A
# new volume mounted there copies this ownership.
RUN mkdir -p /out/data/photos

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
COPY --from=build --chown=65532:65532 /out/data /data
ENV PHOTO_DIR=/data/photos
EXPOSE 8080
ENTRYPOINT ["/api"]
