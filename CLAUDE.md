# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Overview

A batch job that crawls webcam metadata from the Windy Webcams API (v3), uploads each thumbnail to S3, computes a CLIP embedding of it, and stores metadata + embedding in MongoDB Atlas for vector search. The Go program is the crawler; a separate Python gRPC server produces the embeddings.

## Commands

```sh
# 1. Start the embedding server first (needs grpcio, protobuf, torch, transformers, pillow; no requirements file exists)
cd server && python pythonGrpcServer.py      # listens on :50051

# 2. Run the crawler from the repo root (it loads ./.env and panics if the file is missing)
go run .

go build ./... && go vet ./...

# Offline unit tests (fake Windy, image and embedding servers)
go test . && go test ./util -run 'TestGetEmbedding|TestCreateClient'

# Not a unit test: needs ../.env and really uploads test.png to the S3 bucket. `go test ./...` runs it too
go test ./util -run TestUploadS3 -v
```

After changing `server/embedding.proto`, regenerate both sides: Go stubs in `pb/` (`go_package` is `./pb`, so output is relative to the repo root) and Python stubs in `server/`:

```sh
protoc -I server --go_out=. --go-grpc_out=. server/embedding.proto
cd server && python -m grpc_tools.protoc -I. --python_out=. --grpc_python_out=. embedding.proto
```

## Configuration (`.env` in the repo root)

- Go: `MONGODB_URI`, `WINDY_API_KEY`, `WEBCAM_DB`, `WEBCAM_COLLECTION`, `S3_BUCKET_NAME`, `S3_BUCKET_REGION`, `PROFILE` (AWS shared-config profile)
- Python scripts in `test/`: `MONGODB_URI`, `FILE_SERVER` (base URL for images), `HASURA_ADMINE_SECRET` (spelled this way in the code)

`.env` is ignored by git; `.env.example` is the committed template.

The crawler exits at startup if a required setting is missing. Never hardcode secrets: the GitHub repo is public. The log path is hardcoded, to a Windows path (`c:\temp\logrus.log`).

## Architecture

Flow in `main.go`: fetch all region codes → process regions concurrently (`maxThreads = 8` semaphore) over one shared Mongo client → page through webcams 50 at a time until a short page or a request that still fails after retries (network errors, 429 and 5xx are retried) → for each webcam, skip if its ID is already in the collection, otherwise download the thumbnail, get its embedding over gRPC (`util/goGrpcClient.go` → `server/pythonGrpcServer.py`), upload it to S3 as `<webcamId>.jpg`, and insert. Reruns therefore only add new webcams; existing documents are never updated.

Things that span files:

- **Mongo document shape**: `webcam.WebcamWithEmbedding` embeds `Webcam` without an inline tag, and `Webcam` has only `json` tags. Documents are therefore nested under `webcam` with lowercased Go field names (`webcam.webcamid`, `webcam.location.countrycode`), plus a top-level `embedding`. Renaming Go fields changes the stored schema and breaks the dedupe query, the views, and the vector search scripts.
- **Embedding model**: `openai/clip-vit-base-patch32`, 512 dimensions. The model in the server, the one in `test/vector.py` (text queries) and `numDimensions` in `test/vector-index.py` (Atlas index `imgembindex`, cosine) must stay in sync.
- **API key timing**: `util.WINDY_API_KEY` in `util/getImage.go` is a package-level variable initialized before `main` loads `.env`, so it is empty unless the variable is already exported in the shell. `main.go` has its own copy, set after loading.
- **Failures**: a webcam is inserted only if the download, embedding (exactly 512 values) and S3 upload all succeed; otherwise it is logged and left for the next run. The crawler exits at startup if the embedding server is not reachable within 30 seconds.

## Other directories

- `test/` is not a test suite. It holds standalone Python scripts run directly against the live database (`webcamNew`), S3 or Hasura: creating views and the vector index, sample queries, and maintenance. Some write data (`getWebCamupdate.py`, `S3.py`, `create*.py`, `vector-index.py`). `createCountryView.py` targets the older `webcam` database, whose documents are flat (`location.country`, not `webcam.location.country`).
- `*.go_bk` are disabled earlier versions of the downloader and are not compiled.
