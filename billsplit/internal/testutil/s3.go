package testutil

import (
	"context"
	"fmt"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// S3Instance holds the connection details for a running S3 server (VersityGW).
type S3Instance struct {
	Endpoint  string
	AccessKey string
	SecretKey string
}

// S3Option changes the container request of StartS3.
type S3Option func(*testcontainers.ContainerRequest)

// WithNetwork attaches the S3 container to nw with the given alias.
func WithNetwork(nw *testcontainers.DockerNetwork, alias string) S3Option {
	return func(req *testcontainers.ContainerRequest) {
		req.Networks = append(req.Networks, nw.Name)
		if req.NetworkAliases == nil {
			req.NetworkAliases = map[string][]string{}
		}
		req.NetworkAliases[nw.Name] = append(req.NetworkAliases[nw.Name], alias)
	}
}

// StartS3 starts an S3 server (VersityGW) container and registers cleanup with t.
// The server listens on port 7070 in the container.
func StartS3(t *testing.T, opts ...S3Option) S3Instance {
	t.Helper()
	ctx := context.Background()

	req := testcontainers.ContainerRequest{
		Image:        "versity/versitygw:v1.11.0",
		ExposedPorts: []string{"7070/tcp"},
		Env: map[string]string{
			"ROOT_ACCESS_KEY": "testaccesskey",
			"ROOT_SECRET_KEY": "testsecretkey",
		},
		Cmd:        []string{"posix", "/tmp"},
		WaitingFor: wait.ForListeningPort("7070/tcp"),
	}
	for _, opt := range opts {
		opt(&req)
	}

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		t.Fatalf("start s3 server: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(ctx) })

	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("s3 server host: %v", err)
	}
	port, err := container.MappedPort(ctx, "7070")
	if err != nil {
		t.Fatalf("s3 server port: %v", err)
	}

	return S3Instance{
		Endpoint:  fmt.Sprintf("http://%s:%s", host, port.Port()),
		AccessKey: "testaccesskey",
		SecretKey: "testsecretkey",
	}
}
