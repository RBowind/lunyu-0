FROM golang:1.27.4-alpine AS build

WORKDIR /src
COPY services/api/go.mod services/api/go.sum ./
RUN go mod download
COPY services/api/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/lunyu-api ./cmd/lunyu-api

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/lunyu-api /lunyu-api
ENV LUNYU_HTTP_ADDR=0.0.0.0:8080
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/lunyu-api"]
