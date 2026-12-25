FROM --platform=$BUILDPLATFORM node:26-alpine AS ui
WORKDIR /ui
COPY web/package*.json ./
RUN npm ci
COPY web/ .
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY --from=ui /ui/dist ./web/dist
ARG TARGETARCH
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /vpm .

FROM alpine:3.25
RUN apk add --no-cache ca-certificates && mkdir /data && chown 10001 /data
COPY --from=build /vpm /vpm
WORKDIR /data
USER 10001:10001
ENV LISTEN=0.0.0.0:8787
EXPOSE 8787
ENTRYPOINT ["/vpm"]
