FROM golang:1.26-alpine AS build
# Build stage

WORKDIR /app

# Install make for the build process
RUN apk --no-cache add make

# Copy go.mod and go.sum files first (for better layer caching)
COPY go.mod go.sum ./
RUN go mod download && go mod verify

# Copy the rest of the application to the build stage
COPY . .

# Build the application using the Makefile
# Set default build args which can be overridden at build time
ARG TAG=v1.0.0
ARG BUILD=0
RUN make build TAG=${TAG} BUILD=${BUILD}

FROM alpine:latest
# Use alpine for a lightweight base with shell utilities

# Timezone data and CA certificates for the exchange rate providers
# su-exec: the entrypoint leaves root for the sapik user
RUN apk --no-cache add tzdata ca-certificates su-exec && adduser -D -H -u 1000 sapik && chmod 755 /root

WORKDIR /root/

# Create logs and data directories
RUN mkdir -p /root/logs /root/data

# Copy the binary from the build stage
COPY --from=build /app/bin/sapik-backend .

# Copy config files from the build stage
COPY --from=build /app/config ./config
COPY docker-entrypoint.sh /usr/local/bin/

# Volumes for logs, and for the database and pictures
VOLUME /root/logs
VOLUME /root/data

# Expose the port the app runs on
EXPOSE 3000

# Command to run, as the sapik user
ENTRYPOINT ["sh", "/usr/local/bin/docker-entrypoint.sh"]
CMD ["./sapik-backend"]
