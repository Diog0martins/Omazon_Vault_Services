package storage

import (
	"context"
	"errors"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var MinioClient *minio.Client

func InitMinIO(endpoint string, id string, key string, ssl bool) error {
	var err error

	// Initialize minio client object.
	MinioClient, err = minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(id, key, ""),
		Secure: ssl,
	})
	if err != nil {
		return err
	}

	//log.Printf("%#v\n", minioClient)
	return nil
}

func HealthCheck() error {

	// Verify if connection is Up
	if MinioClient == nil {
		return errors.New("the connection to minIO was not established")
	}

	// Context for timeout
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Ping minIO for health check
	_, err := MinioClient.ListBuckets(ctx)
	if err != nil {
		return err
	}

	return nil
}
