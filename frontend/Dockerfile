FROM node:26.7.0-alpine AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:stable-alpine@sha256:8eb04fe3b385090e9aa02961f77398ad09b6bf33ab07f6669a5bb7acce22c0d3
RUN addgroup -g 10001 app && adduser -D -u 10001 -G app app
COPY --from=build /src/dist /usr/share/nginx/html
# Mount a reviewed nginx.conf and site certificates at deployment time.
# Served exclusively over the shared Unix socket; no listener port is exposed.
