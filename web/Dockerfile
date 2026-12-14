# syntax=docker/dockerfile:1
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

# unprivileged nginx: runs as a non-root user and listens on 8080
FROM nginxinc/nginx-unprivileged:1.31-alpine
COPY nginx-main.conf /etc/nginx/nginx.conf
# The server config is a template: the entrypoint of the nginx image substitutes ${API_UPSTREAM} (only variables
# matching the filter) and writes /tmp/default.conf, which nginx-main.conf includes.
ENV API_UPSTREAM=api:8080 \
    NGINX_ENVSUBST_FILTER=^API_ \
    NGINX_ENVSUBST_OUTPUT_DIR=/tmp
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 8080
