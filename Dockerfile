FROM golang:1.27.4-alpine AS api
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY pkg pkg
COPY ezbookkeeping.go ./
COPY release/finance/backend.sh .
RUN sh backend.sh /finance

FROM node:24-alpine AS web
WORKDIR /build
COPY package.json package-lock.json ./
RUN npm ci
COPY src src
COPY public public
COPY tsconfig.json vite.config.ts postcss.config.js contributors.json third-party-dependencies.json LICENSE ./
COPY release/finance/frontend.sh .
RUN sh frontend.sh /build/dist

FROM scratch
COPY --from=api /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
WORKDIR /app
COPY --from=api /finance /app/finance
COPY --from=web /build/dist /app/public
COPY templates /app/templates
COPY LICENSE /app/LICENSE
COPY release/finance/finance.ini /app/finance.ini
EXPOSE 8080
LABEL org.opencontainers.image.title="Family Finance" org.opencontainers.image.version="1.3"
ENTRYPOINT ["/app/finance","server","run","--conf-path=/app/finance.ini"]
