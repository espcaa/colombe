FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /colombe ./cmd/server

# very empty image
FROM gcr.io/distroless/static
COPY --from=build /colombe /colombe
ENV DB_PATH=/data/colombe.db
VOLUME /data
EXPOSE 8080
CMD ["/colombe"]
