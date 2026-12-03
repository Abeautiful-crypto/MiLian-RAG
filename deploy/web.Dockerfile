# 三端静态站点构建：管理端 / 客服 H5 / 员工手册 H5
FROM node:20-alpine AS web

WORKDIR /src
COPY web-admin/package.json web-admin/package-lock.json* ./web-admin/
COPY web-h5/package.json web-h5/package-lock.json* ./web-h5/

RUN cd web-admin && (npm ci || npm install) --no-audit --no-fund
RUN cd web-h5 && (npm ci || npm install) --no-audit --no-fund

COPY web-admin ./web-admin
COPY web-h5 ./web-h5

# 管理端挂在 /admin/，H5 客户/员工分别挂在 / 与 /staff/
RUN cd web-admin && npm run build -- --base=/admin/
RUN cd web-h5 && npm run build
RUN cd web-h5 && VITE_APP_TYPE=staff npm run build -- --outDir dist-staff --base=/staff/

FROM nginx:1.25-alpine

COPY deploy/nginx.conf /etc/nginx/nginx.conf
COPY --from=web /src/web-admin/dist /usr/share/nginx/html/admin
COPY --from=web /src/web-h5/dist /usr/share/nginx/html/customer
COPY --from=web /src/web-h5/dist-staff /usr/share/nginx/html/staff

EXPOSE 80
