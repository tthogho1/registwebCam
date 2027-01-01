package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	pb "registWebCam/pb"
	"registWebCam/util"
	"registWebCam/webcam"

	"google.golang.org/grpc"
)

func TestExtractWebCamDataRetries(t *testing.T) {
	oldWait := windyRetryWait
	windyRetryWait = time.Millisecond
	defer func() { windyRetryWait = oldWait }()

	tests := []struct {
		name      string
		statuses  []int // the last one repeats
		wantCalls int
		wantErr   bool
	}{
		{"success", []int{200}, 1, false},
		{"recovers from 429 and 503", []int{429, 503, 200}, 3, false},
		{"gives up", []int{500}, windyMaxAttempts, true},
		{"does not retry 400", []int{400}, 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				status := tt.statuses[min(calls, len(tt.statuses)-1)]
				calls++
				w.WriteHeader(status)
				w.Write([]byte("body"))
			}))
			defer srv.Close()

			data, err := extractWebCamData(srv.URL)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && string(data) != "body" {
				t.Errorf("data = %q", data)
			}
			if calls != tt.wantCalls {
				t.Errorf("calls = %d, want %d", calls, tt.wantCalls)
			}
		})
	}
}

type fakeEmbedding struct{ err error }

func (f fakeEmbedding) GetEmbedding(context.Context, *pb.ImageRequest, ...grpc.CallOption) (*pb.EmbeddingResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &pb.EmbeddingResponse{Success: true, Embeddings: make([]float32, util.EmbeddingDimensions)}, nil
}

func TestBuildWebCamDocument(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ok.jpg" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte("image"))
	}))
	defer srv.Close()
	defer func() { uploadS3 = util.UploadS3 }()

	failure := errors.New("failed")
	tests := []struct {
		name               string
		url                string
		embedErr, uploadEr error
		wantUpload, wantOK bool
	}{
		{"all steps succeed", srv.URL + "/ok.jpg", nil, nil, true, true},
		{"no thumbnail", "", nil, nil, false, false},
		{"download fails", srv.URL + "/missing.jpg", nil, nil, false, false},
		{"embedding fails", srv.URL + "/ok.jpg", failure, nil, false, false},
		{"upload fails", srv.URL + "/ok.jpg", nil, failure, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uploaded := ""
			uploadS3 = func(_ []byte, filename string) error {
				uploaded = filename
				return tt.uploadEr
			}
			cam := webcam.Webcam{WebcamID: 42}
			cam.Images.Daylight.Thumbnail = tt.url

			doc, err := buildWebCamDocument(cam, fakeEmbedding{tt.embedErr})
			if (err == nil) != tt.wantOK || (doc != nil) != tt.wantOK {
				t.Fatalf("doc = %v, err = %v, wantOK %v", doc != nil, err, tt.wantOK)
			}
			if (uploaded == "42.jpg") != tt.wantUpload {
				t.Errorf("uploaded = %q, wantUpload %v", uploaded, tt.wantUpload)
			}
			if tt.wantOK && (doc.WebcamID != 42 || len(doc.Embedding) != util.EmbeddingDimensions) {
				t.Errorf("unexpected document: id %d, %d dimensions", doc.WebcamID, len(doc.Embedding))
			}
		})
	}
}

func TestConnectMongoReturnsErrorAfterRetries(t *testing.T) {
	oldWait := mongoRetryWait
	mongoRetryWait = time.Millisecond
	defer func() { mongoRetryWait = oldWait }()

	// Nothing listens on port 1, so every attempt fails.
	uri := "mongodb://127.0.0.1:1/?serverSelectionTimeoutMS=50"
	if _, err := connectMongo(context.Background(), uri); err == nil {
		t.Fatal("expected an error")
	}
}
