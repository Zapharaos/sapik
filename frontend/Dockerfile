# Build stage: the production bundle of the app
FROM node:22-alpine AS build

WORKDIR /app

# Dependencies first, for better layer caching
COPY package.json package-lock.json ./
RUN npm ci

COPY . .
RUN npx ng build --configuration production

# Serve stage: a slim Node runtime that serves the app and forwards /api (server.mjs, no dependencies)
FROM node:22-alpine AS production
# API_PROXY_TARGET: the backend that /api is forwarded to
ENV NODE_ENV=production PORT=4000 API_PROXY_TARGET=http://backend:3000
WORKDIR /app
COPY server.mjs ./
COPY --from=build /app/dist/sapik-ui/browser ./browser
USER node
EXPOSE 4000
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=5 \
    CMD wget -q -O /dev/null "http://127.0.0.1:${PORT}/" || exit 1
CMD ["node", "server.mjs"]
