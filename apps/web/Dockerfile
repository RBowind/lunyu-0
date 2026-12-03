FROM node:26.14.0-alpine AS build

WORKDIR /repo
RUN npm install --global pnpm@12.25.1
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json apps/web/package.json
COPY apps/admin/package.json apps/admin/package.json
RUN pnpm install --frozen-lockfile --filter @lunyu/web...
COPY apps/web/ apps/web/
COPY design/source/ design/source/
RUN pnpm --filter @lunyu/web build

FROM nginx:1.29.8-alpine

ENV LUNYU_API_UPSTREAM=http://api:8080
ENV NGINX_ENVSUBST_FILTER=LUNYU_API_UPSTREAM
COPY apps/web/nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /repo/apps/web/dist /usr/share/nginx/html
EXPOSE 80
