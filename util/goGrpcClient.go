package util

import (
	"context"
	"fmt"
	"time"

	pb "registWebCam/pb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
)

// EmbeddingDimensions must match the CLIP model in server/ and the Atlas vector index.
const EmbeddingDimensions = 512

const embeddingServerAddr = "localhost:50051"

// CreateClient connects to the embedding server and waits until it is ready.
// The caller closes the connection.
func CreateClient(timeout time.Duration) (pb.EmbeddingServiceClient, *grpc.ClientConn, error) {
	return createClient(embeddingServerAddr, timeout)
}

func createClient(addr string, timeout time.Duration) (pb.EmbeddingServiceClient, *grpc.ClientConn, error) {

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	conn.Connect()
	for state := conn.GetState(); state != connectivity.Ready; state = conn.GetState() {
		if state == connectivity.Idle {
			conn.Connect()
		}
		if !conn.WaitForStateChange(ctx, state) {
			conn.Close()
			return nil, nil, fmt.Errorf("no connection to %s within %v", addr, timeout)
		}
	}

	return pb.NewEmbeddingServiceClient(conn), conn, nil
}

func GetEmbedding(client pb.EmbeddingServiceClient, imageData []byte, filename string) ([]float32, error) {

	// コンテキストを作成
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*30)
	defer cancel()

	// リクエストを作成して送信
	req := &pb.ImageRequest{
		ImageData: imageData,
		Filename:  filename,
	}

	// 開始時間を取得
	startTime := time.Now()
	resp, err := client.GetEmbedding(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get embedding: %w", err)
	}

	endTime := time.Now()
	fmt.Printf("Elapsed time: %v\n", endTime.Sub(startTime))

	if !resp.Success {
		return nil, fmt.Errorf("embedding server error: %s", resp.Error)
	}
	if len(resp.Embeddings) != EmbeddingDimensions {
		return nil, fmt.Errorf("embedding has %d dimensions, expected %d", len(resp.Embeddings), EmbeddingDimensions)
	}

	fmt.Printf("Successfully got embeddings of length: %d\n", len(resp.Embeddings))
	if len(resp.Embeddings) >= 5 {
		fmt.Println("First 5 embedding values:", resp.Embeddings[:5])
	}

	return resp.Embeddings, nil
}
