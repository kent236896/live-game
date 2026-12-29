FROM node:24-alpine AS ui
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY admin-web ./admin-web
RUN npm run admin:build -- --base=/admin/

FROM nginx:1.28-alpine
COPY deploy/nginx/default.conf /etc/nginx/conf.d/default.conf
COPY --from=ui /app/admin-web/dist/ /srv/admin/
