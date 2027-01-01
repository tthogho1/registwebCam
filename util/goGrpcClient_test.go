package util

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	pb "registWebCam/pb"

	"google.golang.org/grpc"
)

type fakeClient struct {
	resp *pb.EmbeddingResponse
	err  error
}

func (f fakeClient) GetEmbedding(context.Context, *pb.ImageRequest, ...grpc.CallOption) (*pb.EmbeddingResponse, error) {
	return f.resp, f.err
}

func TestGetEmbedding(t *testing.T) {
	full := make([]float32, EmbeddingDimensions)
	tests := []struct {
		name    string
		client  fakeClient
		wantErr bool
	}{
		{"success", fakeClient{resp: &pb.EmbeddingResponse{Success: true, Embeddings: full}}, false},
		{"server unreachable", fakeClient{err: errors.New("unavailable")}, true},
		{"server reports failure", fakeClient{resp: &pb.EmbeddingResponse{Error: "bad image"}}, true},
		{"wrong size", fakeClient{resp: &pb.EmbeddingResponse{Success: true, Embeddings: full[:3]}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := GetEmbedding(tt.client, []byte("image"), "1.jpg")
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && len(got) != EmbeddingDimensions {
				t.Errorf("got %d dimensions", len(got))
			}
		})
	}
}

func TestCreateClient(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := lis.Addr().String()
	srv := grpc.NewServer()
	go srv.Serve(lis)

	_, conn, err := createClient(addr, 5*time.Second)
	if err != nil {
		t.Fatalf("running server: %v", err)
	}
	conn.Close()
	srv.Stop()

	if _, _, err := createClient(addr, 300*time.Millisecond); err == nil {
		t.Error("stopped server: expected an error")
	}
}
