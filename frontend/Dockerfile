# Web image: build the app, then serve it with nginx (nginx.conf).
FROM node:24-alpine AS build
WORKDIR /src
# packages first, so editing code doesn't reinstall them
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

# nginx without root, so it listens on 8080 instead of 80
FROM nginxinc/nginx-unprivileged:1.30-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html
EXPOSE 8080
