package storage

import (
	"context"
	"errors"
	"io"
	"log"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var minioClient *minio.Client
var bucketName string

func InitMinIO(endpoint string, id string, key string, ssl bool, bucket string) error {
	var err error

	bucketName = bucket

	// Initialize minio client object.
	minioClient, err = minio.New(endpoint, &minio.Options{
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
	if minioClient == nil {
		return errors.New("the connection to minIO was not established")
	}

	// Context for timeout
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Ping minIO for health check
	_, err := minioClient.ListBuckets(ctx)
	if err != nil {
		return err
	}

	return nil
}

// --- MinIO Storage Logic
/*
Since MinIO is a flat storage, file separation is made by name. File name is:
'owner_id/file_id/chunk_id'
*/

func CreateBucket() {

	err := minioClient.MakeBucket(context.Background(), bucketName, minio.MakeBucketOptions{Region: "us-east-1", ObjectLocking: true})

	if err != nil {
		exists, errBucketExists := minioClient.BucketExists(context.Background(), bucketName)

		if errBucketExists == nil && exists {
			log.Println("	Bucket already exists")
		} else {
			log.Fatal(err)
		}
	}
	log.Println("	Successfully created bucket.")
}

func StoreObject(fileStream io.Reader, file_id string, file_size int64) error {

	uploadInfo, err := minioClient.PutObject(
		context.Background(),
		bucketName,
		file_id,
		fileStream,
		file_size,
		minio.PutObjectOptions{
			ContentType: "application/octet-stream",
		},
	)

	if err != nil {
		log.Printf("Error in MinIO: %v", err)
		return err
	}

	log.Println("Successfully uploaded bytes: ", uploadInfo)
	return nil
}

func GetObject(file_id string) ([]byte, error) {

	object, err := minioClient.GetObject(
		context.Background(),
		bucketName,
		file_id,
		minio.GetObjectOptions{},
	)

	if err != nil {
		log.Printf("Error in MinIO: %v", err)
		return nil, err
	}
	defer object.Close()

	_, err = object.Stat()
	if err != nil {
		log.Printf("File not found or access error: %v", err)
		return nil, err
	}

	fileBytes, err := io.ReadAll(object)
	if err != nil {
		log.Printf("Error reading stream bytes: %v", err)
		return nil, err
	}

	return fileBytes, nil
}

func DeleteObject(file_id string) error {
	err := minioClient.RemoveObject(
		context.Background(),
		bucketName,
		file_id,
		minio.RemoveObjectOptions{},
	)

	if err != nil {
		log.Printf("Error deleting from MinIO: %v", err)
		return err
	}

	return nil
}

func GetObjectSize(ownerID string, fileID string) (int64, error) {

	prefixPath := ownerID + "/" + fileID + "/"

	var totalSize int64 = 0

	ctx := context.Background()
	objectCh := minioClient.ListObjects(ctx, bucketName, minio.ListObjectsOptions{
		Prefix:    prefixPath,
		Recursive: true,
	})

	for object := range objectCh {
		if object.Err != nil {
			log.Printf("Error reading one chunk of file %s: %v", fileID, object.Err)
			return 0, object.Err
		}
		totalSize += object.Size
	}

	if totalSize == 0 {
		return 0, errors.New("Chunk not found")
	}

	return totalSize, nil
}

func DeleteUserFolder(prefixPath string) error {
	ctx := context.Background()

	if !strings.HasSuffix(prefixPath, "/") {
		prefixPath += "/"
	}

	objectsCh := minioClient.ListObjects(ctx, bucketName, minio.ListObjectsOptions{
		Prefix:    prefixPath,
		Recursive: true,
	})

	for object := range objectsCh {
		if object.Err != nil {
			log.Printf("MinIO: Erro ao ler objeto no caminho %s: %v", prefixPath, object.Err)
			continue
		}

		err := minioClient.RemoveObject(ctx, bucketName, object.Key, minio.RemoveObjectOptions{})
		if err != nil {
			log.Printf("MinIO: Erro a apagar %s: %v", object.Key, err)
		}
	}

	log.Printf("MinIO: Pasta '%s' erradicada com sucesso.", prefixPath)
	return nil
}
