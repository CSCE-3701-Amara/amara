# Amara backend image: one codebase builds the API and worker binaries
# (separate execution roles of the modular monolith, see docs/sdd/03).
FROM golang:1.26.11-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker

# Optional backend runtime with local supporting-document extraction.
FROM debian:12-slim AS api-with-ocr
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates poppler-utils tesseract-ocr tesseract-ocr-eng \
 && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/api /api
COPY --from=build /out/worker /worker
USER 65532:65532
CMD ["/api"]

FROM gcr.io/distroless/static-debian12:nonroot AS runtime
COPY --from=build /out/api /api
COPY --from=build /out/worker /worker
# The distroless :nonroot base already defaults to UID 65532; stating it keeps
# the image non-root even if the base tag changes.
USER nonroot:nonroot
CMD ["/api"]
